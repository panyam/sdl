package runtime

import (
	"strings"

	"github.com/panyam/sdl/lib/ir"
)

type SystemInstance struct {
	// Where the system is defined
	File *FileInstance

	// IR is the system's declaration in the program.
	IR *ir.System

	// Holds the component instances and parameters
	Env *Env[Value]

	// Generators created from the system's generator declarations during
	// init. DevEnv.Use reads these to wire up execution machinery.
	Generators []*Generator

	// Metrics created from the system's metric declarations during init.
	// DevEnv.Use reads these to wire up collection machinery.
	Metrics []*Metric
}

// Initializes a new runtime System instance and its root environment
func NewSystemInstance(file *FileInstance, sysIR *ir.System) *SystemInstance {
	return &SystemInstance{File: file, IR: sysIR}
}

// ResolveGenerators creates a Generator for each generator the system
// declares, and resolves its target against the initialized environment.
func (s *SystemInstance) ResolveGenerators() {
	for _, g := range s.IR.Generators {
		component, method := s.targetPath(g.Target)
		gen := &Generator{
			GeneratorConfig: &GeneratorConfig{
				Name:      g.Name,
				Component: component,
				Method:    method,
				Rate:      g.Rate,
				Duration:  g.Duration,
				Enabled:   true,
			},
			RateInterval: g.RateInterval,
		}
		gen.ResolvedComponent = s.FindComponent(gen.Component)
		if gen.ResolvedComponent != nil {
			gen.ResolvedMethod = gen.ResolvedComponent.Component.Method(gen.Method)
		}
		s.Generators = append(s.Generators, gen)
	}
}

// ResolveMetrics creates a Metric for each metric the system declares, and
// resolves its target against the initialized environment.
func (s *SystemInstance) ResolveMetrics() {
	for _, decl := range s.IR.Metrics {
		component, method := s.targetPath(decl.Target)
		methods := []string{}
		if method != "" {
			methods = []string{method}
		}
		m := &Metric{
			MetricConfig: &MetricConfig{
				Name:              decl.Name,
				Component:         component,
				Methods:           methods,
				MetricType:        decl.MetricType,
				Aggregation:       decl.Aggregation,
				AggregationWindow: decl.Window,
				Enabled:           true,
			},
		}
		m.ResolvedComponent = s.FindComponent(m.Component)
		if m.ResolvedComponent != nil && len(m.Methods) > 0 && m.Methods[0] != "" {
			m.ResolvedMethod = m.ResolvedComponent.Component.Method(m.Methods[0])
		}
		s.Metrics = append(s.Metrics, m)
	}
}

// targetPath writes a target the way the source did, as a dotted component
// path and a final name: ("arch.app", "Shorten") for a method. A utilization
// metric's target ends at a component, and its last field is the final
// name: ("arch.db", "pool").
func (s *SystemInstance) targetPath(t *ir.Target) (component, name string) {
	parts := []string{s.IR.Params[t.Param].Name}
	for _, step := range t.Path {
		parts = append(parts, step.Name)
	}
	if t.Method != nil {
		name = t.Method.Name[strings.LastIndex(t.Method.Name, ".")+1:]
		return strings.Join(parts, "."), name
	}
	return strings.Join(parts[:len(parts)-1], "."), parts[len(parts)-1]
}

// GetSystemName returns the name of the system
func (s *SystemInstance) GetSystemName() string {
	if s.IR != nil {
		return s.IR.Name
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
	Pos      ir.Pos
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
		pos := comp.Span.Start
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
		pos := param.Span.Start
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
