package runtime

import (
	"fmt"
	"log"
	"maps"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// The runtime instance of a component. This could be Native or a UserDefined component
type ComponentInstance struct {
	ObjectInstance

	// Component is what the engine runs, and Ref names it in the program.
	Component *ir.Component
	Ref       ir.Ref

	// fields holds an SDL instance's field values, indexed by ir.Field.Slot.
	// A native instance keeps its fields in its Go object instead.
	fields []Value

	// self is the component value that holds this instance.
	self Value

	// outcomes holds what a native instance's methods without arguments
	// returned, built at generation outcomesGen of nativeGeneration.
	outcomesMu  sync.Mutex
	outcomes    map[string]Value
	outcomesGen uint64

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
			NativeInstance: nativeValue,
		},
		Component: irComp,
		Ref:       ref,
		id:        id,
	}
	compValue, err := NewValue(irComp.Type, compInst)
	ensureNoErr(err)
	compInst.self = compValue

	if !compInst.IsNative {
		compInst.fields = make([]Value, len(irComp.Fields))
		compInst.arrivalRates = make(map[string]float64)
	}
	return compInst, compValue, nil
}

// initialize sets an SDL instance's fields. Its owner has already applied
// its overrides, and set names them; those fields keep the owner's values.
// Then, in declaration order, every other param with a default gets it, so a
// default sees the owner's values and the params above it (#149). Then every
// other uses field that constructs its component gets a new instance. All of
// them are made before any is initialized, so an override can name a sibling
// declared after it, as in `uses cdn = CDN(origin = origin)`. Then, in
// declaration order, each new instance gets this instance's overrides and is
// initialized itself. Defaults and override values are evaluated in the
// instance's scope, a frame with no locals. A uses field without Construct
// stays unset for the owner to wire.
func (ci *ComponentInstance) initialize(s *SimpleEval, set map[string]bool, currTime *core.Duration) {
	scope := &frame{self: ci.self}
	for _, f := range ci.Component.Fields {
		if f.Kind == ir.FieldParam && f.Default != nil && !set[f.Name] {
			v, _ := s.Exec(f.Default, scope, currTime)
			ci.fields[f.Slot] = fitField(f, v)
		}
	}
	var constructed []*ir.Field
	for _, f := range ci.Component.Fields {
		if f.Kind == ir.FieldUses && f.Construct && !set[f.Name] {
			constructed = append(constructed, f)
			ci.fields[f.Slot] = s.allocInstance(f.Component)
		}
	}
	for _, f := range constructed {
		child := componentOf(ci.fields[f.Slot])
		childSet := map[string]bool{}
		for _, o := range f.Overrides {
			v, _ := s.Exec(o.Value, scope, currTime)
			child.Set(o.Name, v)
			childSet[o.Name] = true
		}
		if !child.IsNative {
			child.initialize(s, childSet, currTime)
		}
	}
}

// Set sets the field named name. A native instance sets its Go field; an SDL
// instance sets the field's slot, and a name it doesn't declare is an error.
func (ci *ComponentInstance) Set(name string, v Value) error {
	if ci.IsNative {
		nativeGeneration.Add(1)
		return ci.NativeInstance.Set(name, v)
	}
	f := ci.Component.Field(name)
	if f == nil {
		return fmt.Errorf("component %s has no field %s", ci.Component.Name, name)
	}
	ci.fields[f.Slot] = fitField(f, v)
	return nil
}

// fitField gives the value a field stores for v. On a Range param, a plain
// value becomes the range `v .. v`, and an int range set on a float param
// draws floats, as inference allows (#201).
func fitField(f *ir.Field, v Value) Value {
	if f.Type == nil || f.Type.Tag != value.TypeTagRange || v.Type == nil {
		return v
	}
	if v.Type.Tag != value.TypeTagRange {
		return pointRange(v, f.Type)
	}
	if r, err := v.GetRange(); err == nil && !f.Type.Equals(v.Type) {
		asFloat := *r
		asFloat.Integer = false
		out, err := NewValue(f.Type, &asFloat)
		ensureNoErr(err, "unexpected error converting a range")
		return out
	}
	return v
}

// Get returns the field named name, and false when the instance doesn't
// declare it or it was never set.
func (ci *ComponentInstance) Get(name string) (Value, bool) {
	if ci.IsNative {
		return ci.NativeInstance.Get(name)
	}
	f := ci.Component.Field(name)
	if f == nil {
		return Value{}, false
	}
	v := ci.fields[f.Slot]
	return v, v.Type != nil
}

// Fields returns an SDL instance's set fields by name, and nothing for a
// native instance.
func (ci *ComponentInstance) Fields() map[string]Value {
	out := map[string]Value{}
	if ci.IsNative {
		return out
	}
	for _, f := range ci.Component.Fields {
		if v := ci.fields[f.Slot]; v.Type != nil {
			out[f.Name] = v
		}
	}
	return out
}

// nativeGeneration counts the param and arrival-rate changes made to any
// native instance. A native's outcomes can depend on its params and its
// arrival rates, so a change anywhere rebuilds every native's outcomes.
var nativeGeneration atomic.Uint64

// invokeNative calls the native method name and samples its result. A method
// without arguments returns the same outcomes until a param or an arrival
// rate changes, so the instance builds them once per nativeGeneration.
func (ci *ComponentInstance) invokeNative(name string, args []Value, currTime *core.Duration, rnd *rand.Rand) (Value, error) {
	if len(args) > 0 {
		return InvokeMethod(ci.NativeInstance, name, args, currTime, rnd, true)
	}
	val, err := ci.nativeOutcomes(name)
	if err != nil {
		return val, err
	}
	return sampleNative(ci.NativeInstance, name, val, currTime, rnd)
}

func (ci *ComponentInstance) nativeOutcomes(name string) (Value, error) {
	gen := nativeGeneration.Load()
	ci.outcomesMu.Lock()
	defer ci.outcomesMu.Unlock()
	if ci.outcomes == nil || ci.outcomesGen != gen {
		ci.outcomes = map[string]Value{}
		ci.outcomesGen = gen
	}
	if val, ok := ci.outcomes[name]; ok {
		return val, nil
	}
	val, err := callNative(ci.NativeInstance, name, nil)
	if err == nil {
		ci.outcomes[name] = val
	}
	return val, err
}

// SetArrivalRate sets the arrival rate for a specific method on this component.
// For native components, this delegates to the native implementation if supported.
// For SDL components, stores the rate internally.
// Returns nil on success (even if component doesn't support arrival rates).
func (ci *ComponentInstance) SetArrivalRate(methodName string, rate float64) error {
	if ci.IsNative {
		nativeGeneration.Add(1)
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
		binding := ci.fields[dep.Slot]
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

// NeighborsFromMethod returns the component methods that methodName calls
// through an explicit receiver: `self.Foo()`, `db.Insert()` or
// `self.cache.inner.Get()`. Each receiver field is followed from this
// instance while it holds a component; a call with no receiver, such as
// `delay(...)` or a bare `Foo()`, isn't a neighbor. It looks inside every
// statement and expression, go bodies included.
func (ci *ComponentInstance) NeighborsFromMethod(methodName string) []*NeighborMethod {
	neighbors := map[string]*NeighborMethod{}

	m := ci.Component.Method(methodName)
	if m == nil || m.Body == nil {
		return slices.Collect(maps.Values(neighbors))
	}

	nodes := []ir.Node{m.Body}
	appendNode := func(n ir.Node) {
		if n == nil {
			panic("node cannot be nil")
		}
		nodes = append(nodes, n)
	}
	for i := 0; i < len(nodes); i++ {
		switch n := nodes[i].(type) {
		case *ir.Let:
			appendNode(n.Value)
		case *ir.If:
			appendNode(n.Cond)
			appendNode(n.Then)
			if n.Else != nil {
				appendNode(n.Else)
			}
		case *ir.For:
			appendNode(n.Body)
		case *ir.Return:
			if n.Value != nil {
				appendNode(n.Value)
			}
		case *ir.Unary:
			appendNode(n.X)
		case *ir.Binary:
			appendNode(n.Left)
			appendNode(n.Right)
		case *ir.Block:
			for _, s := range n.Stmts {
				appendNode(s)
			}
		case *ir.ExprStmt:
			appendNode(n.X)
		case *ir.Call:
			for _, arg := range n.Args {
				appendNode(arg)
			}
			if self, ok := n.Recv.(*ir.SelfRef); n.Recv == nil || (ok && self.Implicit) {
				break
			}
			targetComponent := ci
			for _, part := range receiverFields(n.Recv) {
				if next, ok := targetComponent.Get(part); ok && next.Type.Tag == value.TypeTagComponent {
					targetComponent = next.Value.(*ComponentInstance)
				}
			}
			methodName := n.Method.Name[strings.LastIndex(n.Method.Name, ".")+1:]
			neighKey := fmt.Sprintf("%p:%s", targetComponent, methodName)
			if neighbors[neighKey] == nil {
				neighbors[neighKey] = &NeighborMethod{Component: targetComponent, MethodName: methodName}
			}
		case *ir.Range:
			appendNode(n.Low)
			if n.Mode != nil {
				appendNode(n.Mode)
			}
			appendNode(n.High)
			for _, a := range n.Args {
				appendNode(a)
			}
		case *ir.Sample:
			appendNode(n.From)
		case *ir.Dist:
			if n.Total != nil {
				appendNode(n.Total)
			}
			for _, c := range n.Cases {
				appendNode(c.Weight)
				appendNode(c.Body)
			}
			if n.Default != nil {
				appendNode(n.Default)
			}
		case *ir.Tuple:
			for _, el := range n.Elems {
				appendNode(el)
			}
		case *ir.Index:
			appendNode(n.Recv)
			appendNode(n.Key)
		case *ir.Go:
			if n.Loop != nil {
				appendNode(n.Loop)
			}
			appendNode(n.Body)
		case *ir.Wait:
			for _, f := range n.Futures {
				appendNode(f)
			}
			for _, a := range n.Args {
				appendNode(a.Value)
			}
		case *ir.Delay:
			appendNode(n.Duration)
		case *ir.Switch:
			appendNode(n.X)
			for _, c := range n.Cases {
				appendNode(c.Cond)
				appendNode(c.Body)
			}
			if n.Default != nil {
				appendNode(n.Default)
			}
		default:
			// Reads, constants and anything lowering couldn't handle have
			// no calls to follow.
		}
	}

	return slices.Collect(maps.Values(neighbors))
}

// receiverFields names the fields a call's receiver reads, from the
// outermost, leaving out self: `self.cache.inner` gives [cache inner]. A
// local at the root is named too, and a receiver of any other kind panics.
func receiverFields(e ir.Expr) []string {
	switch r := e.(type) {
	case *ir.SelfRef:
		return nil
	case *ir.LocalRef:
		return []string{r.Local.Name}
	case *ir.FieldRef:
		return append(receiverFields(r.Recv), r.Name)
	}
	panic(fmt.Sprintf("Invalid receiver type: %T", e))
}
