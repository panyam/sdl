package runtime

import (
	"strings"

	"github.com/panyam/sdl/lib/ir"
)

type SystemInstance struct {
	// Where the system is defined
	File   *FileInstance
	System *SystemDecl

	// IR is the system the engine initializes. System stays for its
	// generator and metric specs until #116 moves them to IR.
	IR *ir.System

	// Holds the component instances and parameters
	Env *Env[Value]

	// Generators created from GeneratorSpec declarations during system init.
	// Canvas.Use() reads these to wire up execution machinery.
	Generators []*Generator

	// Metrics created from MetricSpec declarations during system init.
	// Canvas.Use() reads these to wire up collection machinery.
	Metrics []*Metric
}

// Initializes a new runtime System instance and its root environment
func NewSystemInstance(file *FileInstance, system *SystemDecl, sysIR *ir.System) *SystemInstance {
	sysinst := &SystemInstance{File: file, System: system, IR: sysIR}
	return sysinst
}

// ResolveGenerators creates runtime Generator instances from compiled GeneratorSpecs
// and resolves their component/method targets against the initialized environment.
func (s *SystemInstance) ResolveGenerators() {
	if s.System == nil {
		return
	}
	for _, spec := range s.System.Generators {
		gen := NewGeneratorFromSpec(spec)
		gen.ResolvedComponent = s.FindComponent(gen.Component)
		if gen.ResolvedComponent != nil {
			gen.ResolvedMethod, _ = gen.ResolvedComponent.ComponentDecl.GetMethod(gen.Method)
		}
		s.Generators = append(s.Generators, gen)
	}
}

// ResolveMetrics creates runtime Metric instances from compiled MetricSpecs
// and resolves their component/method targets against the initialized environment.
func (s *SystemInstance) ResolveMetrics() {
	if s.System == nil {
		return
	}
	for _, spec := range s.System.Metrics {
		m := NewMetricFromSpec(spec)
		m.ResolvedComponent = s.FindComponent(m.Component)
		if m.ResolvedComponent != nil && len(m.Methods) > 0 && m.Methods[0] != "" {
			m.ResolvedMethod, _ = m.ResolvedComponent.ComponentDecl.GetMethod(m.Methods[0])
		}
		s.Metrics = append(s.Metrics, m)
	}
}

// GetSystemName returns the name of the system
func (s *SystemInstance) GetSystemName() string {
	if s.System != nil && s.System.Name != nil {
		return s.System.Name.Value
	}
	return ""
}

// FindComponent resolves a dotted path like "a.b.c" to a nested ComponentInstance.
func (s *SystemInstance) FindComponent(fqn string) (out *ComponentInstance) {
	parts := strings.Split(fqn, ".")

	currentEnv := s.Env
	var currentComponent *ComponentInstance

	for i, part := range parts {
		value, ok := currentEnv.Get(part)
		if !ok {
			return nil
		}

		comp, ok := value.Value.(*ComponentInstance)
		if !ok {
			return nil
		}

		currentComponent = comp

		if i < len(parts)-1 {
			currentEnv = comp.Env
		}
	}

	return currentComponent
}

type InitStmt struct {
	From     *InitStmt
	Pos      Location
	Attrib   string
	CompInst *ComponentInstance // this should be From.CompInst.Attrib.  If From == nil then this is a System level component
}

// GetUninitializedComponents walks system parameters and their dependency
// trees to find any uninitialized components. Called after initialization
// to detect missing wiring.
func (s *SystemInstance) GetUninitializedComponents(env *Env[Value]) (items []*InitStmt) {
	var visit func(i *InitStmt)
	visit = func(i *InitStmt) {
		comp := i.CompInst.Component
		pos := spanLocation(comp.Span)
		for _, dep := range comp.Fields {
			if dep.Kind != ir.FieldUses {
				continue
			}
			depInst, ok := i.CompInst.Get(dep.Name)
			if !ok || depInst.IsNil() {
				items = append(items, &InitStmt{
					From:   i,
					Pos:    pos,
					Attrib: dep.Name,
				})
			} else {
				visit(&InitStmt{
					From:     i,
					Pos:      pos,
					Attrib:   dep.Name,
					CompInst: depInst.Value.(*ComponentInstance),
				})
			}
		}
	}

	for _, param := range s.IR.Params {
		pos := spanLocation(param.Span)
		compValue, ok := env.Get(param.Name)
		if !ok {
			items = append(items, &InitStmt{
				Pos:    pos,
				Attrib: param.Name,
			})
			continue
		}

		compInst := compValue.Value.(*ComponentInstance)
		visit(&InitStmt{
			Pos:      pos,
			Attrib:   param.Name,
			CompInst: compInst,
		})
	}
	return
}

// spanLocation gives the line and column a span starts at, as an AST
// Location, for error messages.
func spanLocation(span ir.Span) Location {
	return Location{Pos: span.Start.Offset, Line: span.Start.Line, Col: span.Start.Col}
}

// AllComponents returns all component instances in the system
func (si *SystemInstance) AllComponents() []*ComponentInstance {
	if si.Env == nil {
		return nil
	}

	var components []*ComponentInstance

	// Iterate through the system environment to find all components
	bindings := si.Env.All()
	for _, binding := range bindings {
		if comp, ok := binding.Value.(*ComponentInstance); ok && comp != nil {
			components = append(components, comp)
		}
	}

	return components
}
