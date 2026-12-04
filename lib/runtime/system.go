package runtime

import (
	"strings"

	"github.com/panyam/sdl/lib/decl"
)

type SystemInstance struct {
	// Where the system is defined
	File   *FileInstance
	System *SystemDecl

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
func NewSystemInstance(file *FileInstance, system *SystemDecl) *SystemInstance {
	sysinst := &SystemInstance{File: file, System: system}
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

// Initializer compiles the system into initialization statements.
//
// For parameterized systems (system Name(p1 Type1, p2 Type2) { ... }), each
// parameter creates a component instance of the declared type. These are the
// top-level entry points for the simulation.
//
// For legacy systems (system Name { ... }) with no parameters, the body may
// contain LetStmt declarations. InstanceDecl ('use') is no longer supported.
func (s *SystemInstance) Initializer() (blockStmt *BlockStmt, err error) {
	var stmts []Stmt

	// Create component instances for each system parameter
	for _, param := range s.System.Parameters {
		compDecl, err := s.File.GetComponentDecl(param.TypeDecl.Name)
		ensureNoErr(err)
		stmts = append(stmts, &decl.SetStmt{
			TargetExpr: param.Name,
			Value:      NewNewExpr(compDecl),
		})
	}

	// Process body items — ExprStmt (generator/metric calls) are handled by Canvas,
	// not by the eval engine. Skip them here.
	for _, item := range s.System.Body {
		switch item.(type) {
		case *ExprStmt:
			// generator(...), metric(...) calls — processed by Canvas.Use(), not here
			continue
		default:
			Error("Invalid system body item type: %T", item)
		}
	}

	return &BlockStmt{Statements: stmts}, nil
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
		compDecl := i.CompInst.ComponentDecl
		deps, _ := compDecl.Dependencies()
		for _, dep := range deps {
			depInst, ok := i.CompInst.Get(dep.Name.Value)
			if !ok || depInst.IsNil() {
				items = append(items, &InitStmt{
					From:   i,
					Pos:    compDecl.Pos(),
					Attrib: dep.Name.Value,
				})
			} else {
				visit(&InitStmt{
					From:     i,
					Pos:      compDecl.Pos(),
					Attrib:   dep.Name.Value,
					CompInst: depInst.Value.(*ComponentInstance),
				})
			}
		}
	}

	// Walk system parameters instead of Body InstanceDecls
	for _, param := range s.System.Parameters {
		compValue, ok := env.Get(param.Name.Value)
		if !ok {
			items = append(items, &InitStmt{
				Pos:    param.Pos(),
				Attrib: param.Name.Value,
			})
			continue
		}

		compInst := compValue.Value.(*ComponentInstance)
		visit(&InitStmt{
			Pos:      param.Pos(),
			Attrib:   param.Name.Value,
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
