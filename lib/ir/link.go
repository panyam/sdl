package ir

import (
	"errors"
	"fmt"

	"github.com/panyam/sdl/lib/value"
)

// Program is the linked code for a set of entry systems: the declarations
// they reach, across modules, with every Ref resolved. Enums, Components,
// Methods and Aggregators list the reachable declarations, and a
// declaration's program-wide id is its index there. Methods holds component
// methods and file-level functions together.
//
// A reachable component keeps all its methods, even ones no system targets,
// because the dashboard can start a generator on, or trace, any method of a
// component in the system.
type Program struct {
	Modules     []*Module
	Systems     []*LinkedSystem
	Enums       []Ref
	Components  []Ref
	Methods     []Ref
	Aggregators []Ref

	modules     map[string]*Module
	enumIDs     map[Ref]int
	compIDs     map[Ref]int
	methodIDs   map[Ref]int
	aggIDs      map[Ref]int
	enums       map[Ref]*Enum
	comps       map[Ref]*Component
	methods     map[Ref]*Method
	aggregators map[Ref]*Aggregator
}

// LinkedSystem is an entry system and the module that declares it.
type LinkedSystem struct {
	Ref    Ref
	Module *Module
	System *System
}

// Module returns the module at path, or nil.
func (p *Program) Module(path string) *Module { return p.modules[path] }

// Enum resolves ref to a reachable enum and its program id, or nil and -1.
func (p *Program) Enum(ref Ref) (*Enum, int) { return lookup(p.enums, p.enumIDs, ref) }

// Component resolves ref to a reachable component and its program id, or nil
// and -1.
func (p *Program) Component(ref Ref) (*Component, int) { return lookup(p.comps, p.compIDs, ref) }

// Method resolves ref, a "Component.Method" or a function, to a reachable
// method and its program id, or nil and -1.
func (p *Program) Method(ref Ref) (*Method, int) { return lookup(p.methods, p.methodIDs, ref) }

// Aggregator resolves ref to a reachable aggregator and its program id, or
// nil and -1.
func (p *Program) Aggregator(ref Ref) (*Aggregator, int) {
	return lookup(p.aggregators, p.aggIDs, ref)
}

func lookup[T any](decls map[Ref]*T, ids map[Ref]int, ref Ref) (*T, int) {
	d, ok := decls[ref]
	if !ok {
		return nil, -1
	}
	return d, ids[ref]
}

// LinkError is a reference Link couldn't resolve, or one that doesn't match
// what the referenced module declares. Module and Span locate the reference.
type LinkError struct {
	Module string
	Span   Span
	Msg    string
}

func (e *LinkError) Error() string {
	return fmt.Sprintf("link: %s:%d:%d: %s", e.Module, e.Span.Start.Line, e.Span.Start.Col, e.Msg)
}

// Link joins modules into the Program that entries, a set of systems, reach.
// modules must include every module a reachable declaration lives in, and
// their order sets the order of program ids, so pass them in dependency
// order for stable ids. Link checks each reference against the declaration
// it resolves to, and reports every reference it can't resolve or that
// doesn't match, as LinkErrors joined into one error.
func Link(modules []*Module, entries []Ref) (*Program, error) {
	lk := &linker{
		p: &Program{
			modules:     map[string]*Module{},
			enumIDs:     map[Ref]int{},
			compIDs:     map[Ref]int{},
			methodIDs:   map[Ref]int{},
			aggIDs:      map[Ref]int{},
			enums:       map[Ref]*Enum{},
			comps:       map[Ref]*Component{},
			methods:     map[Ref]*Method{},
			aggregators: map[Ref]*Aggregator{},
		},
		reached: map[Ref]bool{},
	}
	for _, m := range modules {
		if _, dup := lk.p.modules[m.Path]; dup {
			return nil, fmt.Errorf("link: module %s given twice", m.Path)
		}
		lk.p.modules[m.Path] = m
	}
	for _, e := range entries {
		m := lk.p.modules[e.Module]
		var sys *System
		if m != nil {
			for _, s := range m.Systems {
				if s.Name == e.Name {
					sys = s
				}
			}
		}
		if sys == nil {
			return nil, fmt.Errorf("link: no system %s", e)
		}
		lk.p.Systems = append(lk.p.Systems, &LinkedSystem{Ref: e, Module: m, System: sys})
		lk.system(m, sys)
	}
	for len(lk.queue) > 0 {
		item := lk.queue[0]
		lk.queue = lk.queue[1:]
		item()
	}
	lk.assignIDs(modules)
	if len(lk.errs) > 0 {
		return nil, errors.Join(lk.errs...)
	}
	return lk.p, nil
}

type linker struct {
	p       *Program
	reached map[Ref]bool
	queue   []func()
	errs    []error
	// The module whose declarations are being walked, for error locations.
	mod *Module
}

func (lk *linker) errorf(span Span, format string, args ...any) {
	lk.errs = append(lk.errs, &LinkError{Module: lk.mod.Path, Span: span, Msg: fmt.Sprintf(format, args...)})
}

func (lk *linker) module(ref Ref, span Span, what string) *Module {
	m := lk.p.modules[ref.Module]
	if m == nil {
		lk.errorf(span, "%s %s: module %s not given to Link", what, ref, ref.Module)
	}
	return m
}

func (lk *linker) component(ref Ref, span Span) *Component {
	m := lk.module(ref, span, "component")
	if m == nil {
		return nil
	}
	c := m.Component(ref.Name)
	if c == nil {
		lk.errorf(span, "component %s: %s declares no %s", ref, ref.Module, ref.Name)
		return nil
	}
	if !lk.reached[ref] {
		lk.reached[ref] = true
		lk.p.comps[ref] = c
		lk.queue = append(lk.queue, func() { lk.walkComponent(m, ref, c) })
	}
	return c
}

func (lk *linker) method(ref Ref, span Span) *Method {
	m := lk.module(ref, span, "method")
	if m == nil {
		return nil
	}
	var meth *Method
	if comp, name, ok := cutMethod(ref.Name); ok {
		c := lk.component(Ref{Module: ref.Module, Name: comp}, span)
		if c == nil {
			return nil
		}
		meth = c.Method(name)
	} else {
		for _, f := range m.Funcs {
			if f.Name == ref.Name {
				meth = f
			}
		}
	}
	if meth == nil {
		lk.errorf(span, "method %s: %s declares no %s", ref, ref.Module, ref.Name)
		return nil
	}
	if !lk.reached[ref] {
		lk.reached[ref] = true
		lk.p.methods[ref] = meth
		lk.queue = append(lk.queue, func() { lk.walkMethod(m, meth) })
	}
	return meth
}

func (lk *linker) enum(ref Ref, span Span) *Enum {
	m := lk.module(ref, span, "enum")
	if m == nil {
		return nil
	}
	for _, e := range m.Enums {
		if e.Name == ref.Name {
			lk.reached[ref] = true
			lk.p.enums[ref] = e
			return e
		}
	}
	lk.errorf(span, "enum %s: %s declares no %s", ref, ref.Module, ref.Name)
	return nil
}

func (lk *linker) aggregator(ref Ref, span Span) *Aggregator {
	m := lk.module(ref, span, "aggregator")
	if m == nil {
		return nil
	}
	for _, a := range m.Aggregators {
		if a.Name == ref.Name {
			lk.reached[ref] = true
			lk.p.aggregators[ref] = a
			return a
		}
	}
	lk.errorf(span, "aggregator %s: %s declares no %s", ref, ref.Module, ref.Name)
	return nil
}

func cutMethod(name string) (comp, method string, ok bool) {
	for i := 0; i < len(name); i++ {
		if name[i] == '.' {
			return name[:i], name[i+1:], true
		}
	}
	return "", name, false
}

// field checks that the component ref declares field slot as name, and
// returns it.
func (lk *linker) field(comp Ref, slot int, name string, span Span) *Field {
	c := lk.component(comp, span)
	if c == nil {
		return nil
	}
	if slot < 0 || slot >= len(c.Fields) || c.Fields[slot].Name != name {
		lk.errorf(span, "field %s of %s: expected it in slot %d, which %s doesn't match", name, comp, slot, comp.Module)
		return nil
	}
	return c.Fields[slot]
}

func (lk *linker) system(m *Module, s *System) {
	lk.mod = m
	for _, p := range s.Params {
		lk.component(p.Component, p.Span)
	}
	for _, g := range s.Generators {
		lk.target(s, g.Target, g.Span)
	}
	for _, mt := range s.Metrics {
		lk.target(s, mt.Target, mt.Span)
	}
}

func (lk *linker) target(s *System, t *Target, span Span) {
	if t.Param < 0 || t.Param >= len(s.Params) {
		lk.errorf(span, "target names system parameter %d of %d", t.Param, len(s.Params))
		return
	}
	for _, step := range t.Path {
		if f := lk.field(step.Component, step.Slot, step.Name, span); f != nil && (f.Kind != FieldUses || f.Component != step.Next) {
			lk.errorf(span, "field %s of %s isn't a dependency on %s", step.Name, step.Component, step.Next)
		}
		lk.component(step.Next, span)
	}
	if t.Method != nil {
		lk.method(*t.Method, span)
	}
}

func (lk *linker) walkComponent(m *Module, ref Ref, c *Component) {
	lk.mod = m
	for _, f := range c.Fields {
		lk.typ(f.Type, f.Span)
		if f.Kind == FieldUses {
			lk.expr(f.Count)
			dep := lk.component(f.Component, f.Span)
			for _, o := range f.Overrides {
				if dep != nil {
					if o.Slot >= len(dep.Fields) || dep.Fields[o.Slot].Name != o.Name {
						lk.errorf(o.Span, "override %s of %s: expected it in slot %d, which %s doesn't match", o.Name, f.Component, o.Slot, f.Component.Module)
					}
				}
				lk.expr(o.Value)
			}
		}
		lk.expr(f.Default)
	}
	for _, meth := range c.Methods {
		lk.method(MethodRef(ref, meth.Name), meth.Span)
	}
}

func (lk *linker) walkMethod(m *Module, meth *Method) {
	lk.mod = m
	lk.typ(meth.Return, meth.Span)
	for _, l := range meth.Locals {
		lk.typ(l.Type, l.Span)
	}
	if meth.Body != nil {
		lk.stmt(meth.Body)
	}
}

// typ reaches the enums a type names, so their values can be printed.
func (lk *linker) typ(t *value.Type, span Span) {
	if t == nil {
		return
	}
	switch info := t.Info.(type) {
	case *EnumTypeInfo:
		if !lk.reached[info.Enum] {
			lk.enum(info.Enum, span)
		}
	case *RefTypeInfo:
		lk.typ(info.ParamType, span)
	case *value.Type:
		lk.typ(info, span)
	case []*value.Type:
		for _, el := range info {
			lk.typ(el, span)
		}
	case *value.FutureTypeInfo:
		lk.typ(info.ResultType, span)
		lk.typ(info.LoopType, span)
	}
}

func (lk *linker) stmt(s Stmt) {
	switch n := s.(type) {
	case nil:
	case *Block:
		for _, c := range n.Stmts {
			lk.stmt(c)
		}
	case *Let:
		lk.expr(n.Value)
	case *Assign:
		lk.expr(n.Target)
		lk.expr(n.Value)
	case *ExprStmt:
		lk.expr(n.X)
	case *Return:
		lk.expr(n.Value)
	case *If:
		lk.expr(n.Cond)
		lk.stmt(n.Then)
		lk.stmt(n.Else)
	case *For:
		lk.expr(n.Cond)
		lk.stmt(n.Body)
	case *Delay:
		lk.expr(n.Duration)
	case *Switch:
		lk.expr(n.X)
		for _, c := range n.Cases {
			lk.expr(c.Cond)
			lk.stmt(c.Body)
		}
		lk.stmt(n.Default)
	}
}

func (lk *linker) expr(e Expr) {
	if e == nil {
		return
	}
	lk.typ(e.Type(), e.Pos())
	switch n := e.(type) {
	case *EnumConst:
		if en := lk.enum(n.Enum, n.Span); en != nil {
			if n.Index < 0 || n.Index >= len(en.Variants) || en.Variants[n.Index] != n.Variant {
				lk.errorf(n.Span, "enum %s: expected variant %s at %d, which %s doesn't match", n.Enum, n.Variant, n.Index, n.Enum.Module)
			}
		}
	case *SelfRef:
		lk.component(n.Component, n.Span)
	case *FieldRef:
		lk.expr(n.Recv)
		lk.field(n.Component, n.Slot, n.Name, n.Span)
	case *Call:
		lk.expr(n.Recv)
		if m := lk.method(n.Method, n.Span); m != nil && m.NumParams != len(n.Args) {
			lk.errorf(n.Span, "call %s: %d arguments, but %s takes %d", n.Method, len(n.Args), n.Method.Module, m.NumParams)
		}
		for _, a := range n.Args {
			lk.expr(a)
		}
	case *Binary:
		lk.expr(n.Left)
		lk.expr(n.Right)
	case *Unary:
		lk.expr(n.X)
	case *Range:
		lk.expr(n.Low)
		lk.expr(n.Mode)
		lk.expr(n.High)
		for _, a := range n.Args {
			lk.expr(a)
		}
	case *Sample:
		lk.expr(n.From)
	case *Dist:
		lk.expr(n.Total)
		for _, c := range n.Cases {
			lk.expr(c.Weight)
			lk.expr(c.Body)
		}
		lk.expr(n.Default)
	case *Tuple:
		for _, el := range n.Elems {
			lk.expr(el)
		}
	case *Index:
		lk.expr(n.Recv)
		lk.expr(n.Key)
	case *Len:
		lk.expr(n.X)
	case *Go:
		lk.expr(n.Loop)
		switch b := n.Body.(type) {
		case Expr:
			lk.expr(b)
		case Stmt:
			lk.stmt(b)
		}
	case *Wait:
		for _, f := range n.Futures {
			lk.expr(f)
		}
		if n.Aggregator != nil {
			lk.aggregator(*n.Aggregator, n.Span)
		}
		for _, a := range n.Args {
			lk.expr(a.Value)
		}
	}
}

// assignIDs numbers the reachable declarations in module order, then
// declaration order.
func (lk *linker) assignIDs(modules []*Module) {
	p := lk.p
	for _, m := range modules {
		used := false
		for _, e := range m.Enums {
			if ref := (Ref{m.Path, e.Name}); p.enums[ref] != nil {
				p.enumIDs[ref] = len(p.Enums)
				p.Enums = append(p.Enums, ref)
				used = true
			}
		}
		for _, c := range m.Components {
			ref := Ref{m.Path, c.Name}
			if p.comps[ref] == nil {
				continue
			}
			p.compIDs[ref] = len(p.Components)
			p.Components = append(p.Components, ref)
			used = true
			for _, meth := range c.Methods {
				mref := MethodRef(ref, meth.Name)
				p.methodIDs[mref] = len(p.Methods)
				p.Methods = append(p.Methods, mref)
			}
		}
		for _, f := range m.Funcs {
			if ref := (Ref{m.Path, f.Name}); p.methods[ref] != nil {
				p.methodIDs[ref] = len(p.Methods)
				p.Methods = append(p.Methods, ref)
				used = true
			}
		}
		for _, a := range m.Aggregators {
			if ref := (Ref{m.Path, a.Name}); p.aggregators[ref] != nil {
				p.aggIDs[ref] = len(p.Aggregators)
				p.Aggregators = append(p.Aggregators, ref)
				used = true
			}
		}
		for _, s := range p.Systems {
			if s.Module == m {
				used = true
			}
		}
		if used {
			p.Modules = append(p.Modules, m)
		}
	}
}
