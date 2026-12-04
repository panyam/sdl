package runtime

import (
	"fmt"
	"log"
	"maps"
	"slices"

	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// The runtime instance of a component. This could be Native or a UserDefined component
type ComponentInstance struct {
	ObjectInstance

	// Component is what the engine runs, and Ref names it in the program.
	Component *ir.Component
	Ref       ir.Ref

	// ComponentDecl is the same component's AST, for the flow solver, the
	// path traversal and the diagram until #116 moves them to ir.
	ComponentDecl *ComponentDecl

	// Arrival rates for SDL components (native components handle their own)
	arrivalRates map[string]float64

	id string
}

func (c *ComponentInstance) ID() string {
	return c.id
}

// NewComponentInstance creates an instance of the component ref names in
// file's program. Its fields are unset until initialize runs.
func NewComponentInstance(id string, file *FileInstance, ref ir.Ref) (comp *ComponentInstance, result Value, err error) {
	irComp, _ := file.Program.Component(ref)
	if irComp == nil {
		return nil, result, fmt.Errorf("component %s is not in the program", ref)
	}
	var nativeValue NativeObject
	if irComp.Native {
		nativeValue = file.Runtime.CreateNativeComponent(irComp.Name)
	}

	compInst := &ComponentInstance{
		ObjectInstance: ObjectInstance{
			File:           file,
			IsNative:       irComp.Native,
			Env:            value.NewEnv[Value](nil),
			NativeInstance: nativeValue,
		},
		Component:     irComp,
		Ref:           ref,
		ComponentDecl: file.componentDecls[ref],
		id:            id,
	}
	compValue, err := NewValue(irComp.Type, compInst)
	ensureNoErr(err)
	compInst.Env.Set("self", compValue)

	if !compInst.IsNative {
		compInst.params = make(map[string]Value) // Evaluated parameter Values (override or default)
		compInst.arrivalRates = make(map[string]float64)
	}
	return compInst, compValue, nil
}

// initialize sets an SDL instance's fields, in an order that doesn't depend
// on how they're declared: every param with a default, in declaration order;
// then a new instance for every uses field that constructs one, each
// initialized as it's made; then every override on those new instances.
// Defaults and override values are evaluated in the instance's scope. A uses
// field without Construct stays unset for the instance's owner to wire.
func (ci *ComponentInstance) initialize(s *SimpleEval, currTime *core.Duration) {
	for _, f := range ci.Component.Fields {
		if f.Kind == ir.FieldParam && f.Default != nil {
			v, _ := s.Exec(f.Default, ci.Env, currTime)
			ci.Set(f.Name, v)
		}
	}
	var constructed []*ir.Field
	for _, f := range ci.Component.Fields {
		if f.Kind == ir.FieldUses && f.Construct {
			constructed = append(constructed, f)
			ci.Set(f.Name, s.newInstance(f.Component, currTime))
		}
	}
	for _, f := range constructed {
		for _, o := range f.Overrides {
			v, _ := s.Exec(o.Value, ci.Env, currTime)
			dep, ok := ci.Env.Get(f.Name)
			if !ok {
				panic(fmt.Errorf("identifier not found '%s'", f.Name))
			}
			componentOf(dep).Set(o.Name, v)
		}
	}
}

// SetArrivalRate sets the arrival rate for a specific method on this component.
// For native components, this delegates to the native implementation if supported.
// For SDL components, stores the rate internally.
// Returns nil on success (even if component doesn't support arrival rates).
func (ci *ComponentInstance) SetArrivalRate(methodName string, rate float64) error {
	if ci.IsNative {
		// For native components, check if they implement arrival rate setting
		if setter, ok := ci.NativeInstance.(interface{ SetArrivalRate(string, float64) error }); ok {
			return setter.SetArrivalRate(methodName, rate)
		}
		log.Printf("Component %T Does not support SetArrivalRate", ci.NativeInstance)
		// No error if not supported - just means infinite bandwidth
		return nil
	}

	// For SDL components, store the rate
	if ci.arrivalRates == nil {
		ci.arrivalRates = make(map[string]float64)
	}
	ci.arrivalRates[methodName] = rate
	return nil
}

// GetArrivalRate returns the arrival rate for a specific method.
// Returns -1 if the component doesn't support arrival rates (infinite bandwidth).
func (ci *ComponentInstance) GetArrivalRate(methodName string) float64 {
	if ci.IsNative {
		// For native components, check if they implement arrival rate getting
		if getter, ok := ci.NativeInstance.(interface{ GetArrivalRate(string) float64 }); ok {
			return getter.GetArrivalRate(methodName)
		}
		return -1 // Not supported = infinite bandwidth
	}

	// For SDL components, return stored rate
	if ci.arrivalRates != nil {
		if rate, ok := ci.arrivalRates[methodName]; ok {
			return rate
		}
	}
	return 0 // No rate set yet
}

// GetTotalArrivalRate returns the sum of all method arrival rates.
// Returns -1 if the component doesn't support arrival rates.
func (ci *ComponentInstance) GetTotalArrivalRate() float64 {
	if ci.IsNative {
		// First try native implementation of GetTotalArrivalRate
		if getter, ok := ci.NativeInstance.(interface{ GetTotalArrivalRate() float64 }); ok {
			return getter.GetTotalArrivalRate()
		}
		// Otherwise try to sum individual rates
		if _, ok := ci.NativeInstance.(interface{ GetArrivalRate(string) float64 }); ok {
			// We'd need to know all method names - return -1 for now
			return -1
		}
		return -1 // Not supported
	}

	// For SDL components, sum all rates
	if ci.arrivalRates == nil || len(ci.arrivalRates) == 0 {
		return 0
	}

	total := 0.0
	for _, rate := range ci.arrivalRates {
		total += rate
	}
	return total
}

func (c *ComponentInstance) GetFlowPattern(method string, inputRate float64) components.FlowPattern {
	type analyzable interface {
		GetFlowPattern(method string, inputRate float64) components.FlowPattern
	}
	result := c.NativeInstance.(analyzable)
	return result.GetFlowPattern(method, inputRate)
}

// GetUtilizationInfo returns utilization information for this component and its children.
// For SDL components, it aggregates info from all child components that support utilization tracking.
// ComponentPath is relative to this component (e.g. "pool" or "driverTable.disk"); a native
// component reports "". At most one entry, the most utilized, has IsBottleneck set.
func (ci *ComponentInstance) GetUtilizationInfo() []components.UtilizationInfo {
	var owned []ownedUtilization
	ci.collectUtilization("", &owned)
	allInfos := make([]components.UtilizationInfo, len(owned))
	for i, o := range owned {
		allInfos[i] = o.Info
		allInfos[i].IsBottleneck = false
	}
	components.GetBottleneckUtilization(allInfos)
	return allInfos
}

// ownedUtilization pairs a utilization entry with the native instance that
// produced it, so a shared instance reached by two paths can be reported once.
type ownedUtilization struct {
	Owner *ComponentInstance
	Info  components.UtilizationInfo
}

// collectUtilization walks the dependency tree below ci and appends one entry
// per native resource, with ComponentPath set to its dotted location from the
// walk's root (e.g. "database.pool"). Natives only know their type name, so
// the path they report for themselves is replaced by the walk's path.
func (ci *ComponentInstance) collectUtilization(path string, out *[]ownedUtilization) {
	if ci.IsNative {
		if provider, ok := ci.NativeInstance.(components.UtilizationProvider); ok {
			for _, info := range provider.GetUtilizationInfo() {
				info.ComponentPath = path
				*out = append(*out, ownedUtilization{Owner: ci, Info: info})
			}
		}
		return
	}
	for _, dep := range ci.Component.Fields {
		if dep.Kind != ir.FieldUses {
			continue
		}
		binding, ok := ci.Env.Get(dep.Name)
		if !ok {
			continue
		}
		childComp, ok := binding.Value.(*ComponentInstance)
		if !ok || childComp == nil {
			continue
		}
		childPath := dep.Name
		if path != "" {
			childPath = path + "." + childPath
		}
		childComp.collectUtilization(childPath, out)
	}
}

type NeighborMethod struct {
	Component  *ComponentInstance
	MethodName string
}

// Returns all the neighbouring component+method from a given component method
func (ci *ComponentInstance) NeighborsFromMethod(methodName string) []*NeighborMethod {
	neighbors := map[string]*NeighborMethod{}

	methodDecl, _ := ci.ComponentDecl.GetMethod(methodName)
	// analyze the body to see what methods are being called from this method

	if methodDecl == nil || methodDecl.Body == nil {
		return slices.Collect(maps.Values(neighbors))
	}

	nodes := []Node{methodDecl.Body}
	appendNode := func(n Node) {
		if n == nil {
			panic("node cannot be nil")
		}
		nodes = append(nodes, n)
	}
	for i := 0; i < len(nodes); i++ {
		node := nodes[i]
		switch n := node.(type) {
		case *decl.LetStmt:
			appendNode(n.Value)
			break
		case *decl.IfStmt:
			appendNode(n.Condition)
			appendNode(n.Then)
			if n.Else != nil {
				appendNode(n.Else)
			}
		case *decl.ForStmt:
			appendNode(n.Body)
			break
		case *decl.ReturnStmt:
			if n.ReturnValue != nil {
				appendNode(n.ReturnValue)
			}
		case *decl.UnaryExpr:
			appendNode(n.Right)
		case *decl.BinaryExpr:
			appendNode(n.Left)
			appendNode(n.Right)
		case *decl.BlockStmt:
			for _, s := range n.Statements {
				appendNode(s)
			}
		case *decl.ExprStmt:
			appendNode(n.Expression)
		case *decl.CallExpr:
			// See if args themselves call any functions
			for _, arg := range n.ArgList {
				appendNode(arg)
			}
			for _, arg := range n.ArgMap {
				appendNode(arg)
			}

			// May be move this into a helper method in MemberAccessExpr as .FullPath() method
			if mae, ok := n.Function.(*decl.MemberAccessExpr); ok {
				methodName := mae.Member.Value
				var fqn []string
				// var rootComponent *ComponentInstance
				for mae != nil {
					receiver := mae.Receiver
					switch recv := receiver.(type) {
					case *decl.IdentifierExpr:
						if fqn == nil {
							fqn = []string{recv.Value}
						} else {
							fqn = append([]string{recv.Value}, fqn...)
						}
						mae = nil
						break
					case *decl.MemberAccessExpr:
						if fqn == nil {
							fqn = []string{recv.Member.Value}
						} else {
							fqn = append([]string{recv.Member.Value}, fqn...)
						}
						mae = recv
						break
					default:
						panic(fmt.Sprintf("Invalid receiver type: %T", recv))
					}
				}

				// TODO - Move this to a "FindNestedValue" method in ComponentInstance
				targetComponent := ci
				for _, part := range fqn {
					if part == "self" {
						continue
					}
					if next, ok := targetComponent.Get(part); ok && next.Type.Tag == value.TypeTagComponent {
						targetComponent = next.Value.(*ComponentInstance)
					}
				}

				// TODO: Now handle the Function Expr - and only process if it is not a native method call
				if targetComponent != nil {
					// we can add this to our map if not alreay done so
					neighKey := fmt.Sprintf("%p:%s", targetComponent, methodName)
					if neighbors[neighKey] == nil {
						neighbors[neighKey] = &NeighborMethod{Component: targetComponent, MethodName: methodName}
					}
				}
			}
			break
		case *decl.IdentifierExpr:
			// Resolve from the env
			val, ok := ci.Env.Get(n.Value)
			// log.Println("Value: ", n.Value, val, reflect.TypeOf(val.Value))
			if ok && !val.IsNil() {
				// log.Println("Value: ", val, reflect.TypeOf(val.Value))
			}
		case *decl.LiteralExpr:
		case *decl.SampleExpr:
		case *decl.MemberAccessExpr:
			// Ignore these
			break
		default:
			panic(fmt.Sprintf("Invalid node type: %T", n))
		}
	}

	return slices.Collect(maps.Values(neighbors))
}
