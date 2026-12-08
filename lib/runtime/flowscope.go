package runtime

import (
	"strings"

	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// FlowScope manages the runtime context for flow evaluation
type FlowScope struct {
	Outer            *FlowScope
	SysEnv           *Env[Value]
	CurrentComponent *ComponentInstance
	CurrentMethod    *ir.Method
	ArrivalRates     RateMap
	SuccessRates     RateMap
	CallStack        []*ComponentInstance
	FlowEdges        *FlowEdgeMap

	// VariableOutcomes holds each local's expectation: a Bool's chance of
	// being true, or a number's mean. Conditions and loop counts read it.
	VariableOutcomes map[string]expectation

	// Sampled holds, for each local set by `sample` or bound by `for x in
	// xs`, the values it may hold and their chances (flowdist.go). It stays
	// nil until a method samples something, so a push costs no map.
	Sampled map[string]sampled
}

// NewFlowScope creates a new root flow scope
func NewFlowScope(sysEnv *Env[Value]) *FlowScope {
	if sysEnv == nil {
		// Create a mock environment
		sysEnv = value.NewEnv[Value](nil)
	}
	return &FlowScope{
		Outer:            nil,
		SysEnv:           sysEnv,
		ArrivalRates:     NewRateMap(),
		SuccessRates:     NewRateMap(),
		CallStack:        make([]*ComponentInstance, 0),
		FlowEdges:        NewFlowEdgeMap(),
		VariableOutcomes: make(map[string]expectation),
	}
}

// Push creates a new nested scope for entering a component method
func (fs *FlowScope) Push(component *ComponentInstance, method *ir.Method) *FlowScope {
	return &FlowScope{
		Outer:            fs,
		SysEnv:           fs.SysEnv.Push(), // Push new env scope
		CurrentComponent: component,
		CurrentMethod:    method,
		ArrivalRates:     fs.ArrivalRates, // Share rate maps with parent
		SuccessRates:     fs.SuccessRates,
		FlowEdges:        fs.FlowEdges, // Share flow edges with parent
		CallStack:        append(fs.CallStack, component),
		VariableOutcomes: make(map[string]expectation), // Fresh variable tracking per method
	}
}

// Pop returns the parent scope
func (fs *FlowScope) Pop() *FlowScope {
	if fs.Outer != nil {
		return fs.Outer
	}
	return fs
}

// IsInCallStack checks if a component is already in the call stack (cycle detection)
func (fs *FlowScope) IsInCallStack(component *ComponentInstance) bool {
	for _, comp := range fs.CallStack {
		if comp == component {
			return true
		}
	}
	return false
}

// ResolveTarget resolves a target string like "db.Query" to component instance and method
// This will use the current environment to look up component instances
func (fs *FlowScope) ResolveTarget(target string) (*ComponentInstance, string) {
	// Split target into component and method parts
	parts := strings.Split(target, ".")
	if len(parts) < 2 {
		return nil, ""
	}

	// Last part is the method
	method := parts[len(parts)-1]

	// Everything before is the component path
	componentPath := strings.Join(parts[:len(parts)-1], ".")

	// Try to find the component in the environment
	if value, exists := fs.SysEnv.Get(componentPath); exists {
		if value.Value != nil {
			if comp, ok := instanceOK(value); ok {
				return comp, method
			}
		}
	}

	// If not found directly, try just the first part (common case)
	if len(parts) > 2 {
		if value, exists := fs.SysEnv.Get(parts[0]); exists {
			if value.Value != nil {
				if comp, ok := instanceOK(value); ok {
					// For now, return the component with the full remaining path as method
					// This is a simplification - in a real system we'd traverse nested components
					return comp, strings.Join(parts[1:], ".")
				}
			}
		}
	}

	return nil, ""
}

// GetVariable retrieves a variable from the current or outer scopes
func (fs *FlowScope) GetVariable(name string) (Value, bool) {
	return fs.SysEnv.Get(name)
}

// SetVariable sets a variable in the current scope
func (fs *FlowScope) SetVariable(name string, value Value) {
	fs.SysEnv.Set(name, value)
}

// TrackVariableOutcome records the chance a Bool variable is true, such as
// the success rate of the call it holds.
func (fs *FlowScope) TrackVariableOutcome(varName string, successRate float64) {
	fs.VariableOutcomes[varName] = expectation{Mean: successRate, Bool: true}
}

// ApplyToComponents applies the calculated arrival rates to the actual components
// by calling SetArrivalRate on each component instance
func (fs *FlowScope) ApplyToComponents() error {
	for comp, methods := range fs.ArrivalRates {
		for method, rate := range methods {
			if err := comp.SetArrivalRate(method, rate); err != nil {
				return err
			}
		}
	}
	return nil
}
