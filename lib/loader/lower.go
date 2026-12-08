package loader

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// LowerModule lowers fs, a validated file, into an ir.Module. imports holds
// the interfaces of the modules fs may refer to, keyed by canonical path: the
// modules it imports, and theirs in turn. LowerModule reads only fs's own AST
// and those interfaces, so its result stays the same while they do.
//
// Lowering reads the types inference left on the AST, so fs must have passed
// Validate. An error from LowerModule is an internal error: it means the
// validator let through something lowering can't represent, or an interface
// is missing, and it names the node's position.
func LowerModule(fs *FileStatus, imports map[string]*ir.Interface) (mod *ir.Module, err error) {
	if fs == nil || fs.FileDecl == nil {
		return nil, fmt.Errorf("lower: no parsed file")
	}
	if fs.HasErrors() || fs.LastValidated.IsZero() {
		return nil, fmt.Errorf("lower: %s has not passed validation", fs.FullPath)
	}
	f := fs.FileDecl
	lw := &lowerer{
		fs:      fs,
		facts:   fs.Facts,
		file:    f,
		path:    f.FullPath,
		imports: imports,
		mod:     &ir.Module{Path: f.FullPath},
		iface:   &ir.Interface{Path: f.FullPath},
		enums:   map[*decl.EnumDecl]*ir.Enum{},
		comps:   map[*decl.ComponentDecl]*ir.Component{},
		methods: map[*decl.MethodDecl]*ir.Method{},
		aggs:    map[*decl.AggregatorDecl]*ir.Aggregator{},
		types:   map[*value.Type]*value.Type{},
	}
	defer func() {
		if r := recover(); r != nil {
			lerr, ok := r.(*lowerError)
			if !ok {
				panic(r)
			}
			mod, err = nil, lerr
		}
	}()
	lw.declare()
	lw.layout()
	lw.mod.Interface = lw.iface
	lw.lowerBodies()
	lw.lowerSystems()
	return lw.mod, nil
}

// LowerModules lowers root and every file it imports, one module at a time,
// imports first, each against the interfaces of the modules it reaches. The
// result is in that dependency order, ending with root, which is the order
// ir.Link wants.
//
// A module's Hash comes from its file's source and the hashes of the
// interfaces it reaches. When a file's last lowered module has the same
// Hash, LowerModules returns that module and doesn't lower the file again
// (#135).
func (l *Loader) LowerModules(root *FileStatus) ([]*ir.Module, error) {
	var order []*FileStatus
	seen := map[string]bool{}
	var visit func(fs *FileStatus) error
	visit = func(fs *FileStatus) error {
		if seen[fs.FullPath] {
			return nil
		}
		seen[fs.FullPath] = true
		for _, path := range importPaths(fs) {
			dep := l.fileStatuses[path]
			if dep == nil || dep.FileDecl == nil {
				return fmt.Errorf("lower: %s imports %s, which was not loaded", fs.FullPath, path)
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		order = append(order, fs)
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}

	ifaces := map[string]*ir.Interface{}
	var mods []*ir.Module
	for _, fs := range order {
		reach := map[string]*ir.Interface{}
		var collect func(path string)
		collect = func(path string) {
			for _, imp := range importPaths(l.fileStatuses[path]) {
				if _, ok := reach[imp]; !ok {
					reach[imp] = ifaces[imp]
					collect(imp)
				}
			}
		}
		collect(fs.FullPath)
		key := moduleHash(fs.SourceHash, reach)
		m := l.lowered[fs.FullPath]
		if m == nil || m.Hash != key {
			l.lowerings++
			var err error
			if m, err = LowerModule(fs, reach); err != nil {
				return nil, err
			}
			m.Hash = key
			m.Interface.Hash = ir.HashInterface(m.Interface)
			l.lowered[fs.FullPath] = m
		}
		ifaces[fs.FullPath] = m.Interface
		mods = append(mods, m)
	}
	return mods, nil
}

// moduleHash hashes a file's source hash with the path and hash of each
// interface it reaches, in path order.
func moduleHash(sourceHash string, reach map[string]*ir.Interface) string {
	h := sha256.New()
	fmt.Fprintln(h, sourceHash)
	paths := slices.Sorted(maps.Keys(reach))
	for _, p := range paths {
		fmt.Fprintln(h, p, reach[p].Hash)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// importPaths lists the canonical paths fs imports, once each, in source order.
func importPaths(fs *FileStatus) (out []string) {
	for _, d := range fs.FileDecl.Declarations {
		if imp, ok := d.(*decl.ImportDecl); ok {
			if path := fs.Facts.Imports.Of(imp).Path; !slices.Contains(out, path) {
				out = append(out, path)
			}
		}
	}
	return
}

type lowerError struct {
	file string
	pos  decl.Location
	msg  string
}

func (e *lowerError) Error() string {
	return fmt.Sprintf("lower: %s:%d:%d: %s", e.file, e.pos.Line, e.pos.Col, e.msg)
}

// positioned is any AST node or spec with a source range.
type positioned interface {
	Pos() decl.Location
	End() decl.Location
}

type declKind int

const (
	kindNone declKind = iota
	kindEnum
	kindComponent
	kindFunc
	kindAggregator
)

// global is what a file-level name refers to.
type global struct {
	kind declKind
	ref  ir.Ref
}

type lowerer struct {
	fs      *FileStatus
	facts   *Facts
	file    *decl.FileDecl
	path    string
	imports map[string]*ir.Interface
	mod     *ir.Module
	iface   *ir.Interface
	enums   map[*decl.EnumDecl]*ir.Enum
	comps   map[*decl.ComponentDecl]*ir.Component
	methods map[*decl.MethodDecl]*ir.Method
	aggs    map[*decl.AggregatorDecl]*ir.Aggregator
	types   map[*value.Type]*value.Type

	// The component and method being lowered.
	comp   *ir.Component
	method *ir.Method
	scopes []map[string]*ir.Local
}

func (lw *lowerer) fail(n positioned, format string, args ...any) {
	var pos decl.Location
	if n != nil {
		pos = n.Pos()
	}
	panic(&lowerError{file: lw.path, pos: pos, msg: fmt.Sprintf(format, args...)})
}

func (lw *lowerer) span(n positioned) ir.Span {
	if n == nil {
		return ir.Span{}
	}
	s, e := n.Pos(), n.End()
	return ir.Span{
		Start: ir.Pos{Offset: s.Pos, Line: s.Line, Col: s.Col},
		End:   ir.Pos{Offset: e.Pos, Line: e.Line, Col: e.Col},
	}
}

func (lw *lowerer) ref(name string) ir.Ref { return ir.Ref{Module: lw.path, Name: name} }

// iface returns the interface of the module at path: this module's own, or
// an imported one.
func (lw *lowerer) ifaceOf(path string, n positioned) *ir.Interface {
	if path == lw.path {
		return lw.iface
	}
	i := lw.imports[path]
	if i == nil {
		lw.fail(n, "no interface for %s, which this module refers to", path)
	}
	return i
}

func (lw *lowerer) compSig(ref ir.Ref, n positioned) *ir.ComponentSig {
	c := lw.ifaceOf(ref.Module, n).Component(ref.Name)
	if c == nil {
		lw.fail(n, "%s declares no component %s", ref.Module, ref.Name)
	}
	return c
}

// declare creates an ir node for each enum, component, method, function and
// aggregator in the file.
func (lw *lowerer) declare() {
	for _, path := range importPaths(lw.fs) {
		lw.mod.Imports = append(lw.mod.Imports, path)
	}
	for _, d := range lw.file.Declarations {
		switch n := d.(type) {
		case *decl.EnumDecl:
			e := &ir.Enum{Name: n.Name.Value, Variants: n.Variants(), Span: lw.span(n)}
			e.Type = ir.NewEnumType(lw.ref(e.Name), e.Variants)
			lw.enums[n] = e
			lw.mod.Enums = append(lw.mod.Enums, e)
			lw.iface.Enums = append(lw.iface.Enums, &ir.EnumSig{Name: e.Name, Variants: e.Variants})
		case *decl.ComponentDecl:
			c := &ir.Component{Name: n.Name.Value, Native: n.IsNative, Interface: n.IsInterface, Span: lw.span(n), Type: ir.NewComponentType(lw.ref(n.Name.Value))}
			lw.comps[n] = c
			lw.mod.Components = append(lw.mod.Components, c)
			for _, item := range n.Body {
				if md, ok := item.(*decl.MethodDecl); ok {
					m := &ir.Method{Name: md.Name.Value, Component: c.Name, Native: n.IsNative || md.IsNative, Span: lw.span(md)}
					lw.methods[md] = m
					c.Methods = append(c.Methods, m)
				}
			}
		case *decl.MethodDecl:
			m := &ir.Method{Name: n.Name.Value, Native: n.IsNative, Span: lw.span(n)}
			lw.methods[n] = m
			lw.mod.Funcs = append(lw.mod.Funcs, m)
		case *decl.AggregatorDecl:
			a := &ir.Aggregator{Name: n.Name.Value, Span: lw.span(n)}
			lw.aggs[n] = a
			lw.mod.Aggregators = append(lw.mod.Aggregators, a)
		}
	}
}

// layout numbers each component's fields and each method's parameters, fills
// in their types and builds the module's interface.
func (lw *lowerer) layout() {
	for _, d := range lw.file.Declarations {
		switch n := d.(type) {
		case *decl.ComponentDecl:
			c := lw.comps[n]
			sig := &ir.ComponentSig{Name: c.Name, Native: c.Native, Interface: c.Interface}
			lw.iface.Components = append(lw.iface.Components, sig)
			for _, item := range n.Body {
				var f *ir.Field
				switch it := item.(type) {
				case *decl.ParamDecl:
					f = &ir.Field{Slot: len(c.Fields), Name: it.Name.Value, Kind: ir.FieldParam, Type: lw.paramType(it), Span: lw.span(it)}
				case *decl.UsesDecl:
					dep := lw.declRef(lw.facts.Uses.Of(it), it)
					f = &ir.Field{
						Slot: len(c.Fields), Name: it.Name.Value, Kind: ir.FieldUses, Component: dep,
						Type: lw.typ(usesFieldType(it, lw.facts.Uses.Of(it))), Construct: it.Overrides != nil, Span: lw.span(it),
						List: it.List,
					}
				default:
					continue
				}
				c.Fields = append(c.Fields, f)
				sig.Fields = append(sig.Fields, &ir.FieldSig{Slot: f.Slot, Name: f.Name, Kind: f.Kind, Type: f.Type, Component: f.Component})
			}
			for _, item := range n.Body {
				if md, ok := item.(*decl.MethodDecl); ok {
					sig.Methods = append(sig.Methods, lw.layoutMethod(md))
				}
			}
		case *decl.MethodDecl:
			lw.iface.Funcs = append(lw.iface.Funcs, lw.layoutMethod(n))
		case *decl.AggregatorDecl:
			a := lw.aggs[n]
			sig := &ir.MethodSig{Name: a.Name}
			for i, p := range n.Parameters {
				a.Params = append(a.Params, &ir.Local{Slot: i, Name: p.Name.Value, Type: lw.paramType(p), Span: lw.span(p)})
				sig.Params = append(sig.Params, &ir.ParamSig{Name: p.Name.Value, Type: a.Params[i].Type})
			}
			if n.ReturnType != nil {
				a.Return = lw.typ(lw.facts.Types.Of(n.ReturnType))
			}
			sig.Return = a.Return
			lw.iface.Aggregators = append(lw.iface.Aggregators, sig)
		}
	}
}

func (lw *lowerer) layoutMethod(md *decl.MethodDecl) *ir.MethodSig {
	m := lw.methods[md]
	sig := &ir.MethodSig{Name: m.Name}
	for _, p := range md.Parameters {
		l := &ir.Local{Slot: len(m.Locals), Name: p.Name.Value, Type: lw.paramType(p), Span: lw.span(p)}
		m.Locals = append(m.Locals, l)
		sig.Params = append(sig.Params, &ir.ParamSig{Name: l.Name, Type: l.Type})
	}
	m.NumParams = len(m.Locals)
	if md.ReturnType != nil {
		m.Return = lw.typ(lw.facts.Types.Of(md.ReturnType))
	}
	sig.Return = m.Return
	return sig
}

// paramType is a param's declared type, or the type inference gave its
// default value when it declares none.
func (lw *lowerer) paramType(p *decl.ParamDecl) *value.Type {
	if p.TypeDecl != nil && lw.facts.Types.Of(p.TypeDecl) != nil {
		return lw.typ(lw.facts.Types.Of(p.TypeDecl))
	}
	if p.DefaultValue != nil {
		return lw.typ(lw.facts.Types.Of(p.DefaultValue))
	}
	return lw.typ(lw.facts.Types.Of(p.Name))
}

// lowerBodies lowers param defaults, dependency overrides and method bodies.
func (lw *lowerer) lowerBodies() {
	for _, d := range lw.file.Declarations {
		n, ok := d.(*decl.ComponentDecl)
		if !ok || n.IsNative || n.IsInterface {
			continue
		}
		lw.comp = lw.comps[n]
		for _, item := range n.Body {
			switch it := item.(type) {
			case *decl.ParamDecl:
				if it.DefaultValue != nil {
					lw.comp.Field(it.Name.Value).Default = lw.expr(it.DefaultValue)
				}
			case *decl.UsesDecl:
				field := lw.comp.Field(it.Name.Value)
				if it.Count != nil {
					field.Count = lw.expr(it.Count)
				}
				dep := lw.compSig(field.Component, it)
				for _, o := range it.Overrides {
					target := dep.Field(o.Var.Value)
					if target == nil {
						lw.fail(o, "override %s: %s declares no field %s", o.Var.Value, field.Component.Name, o.Var.Value)
					}
					field.Overrides = append(field.Overrides, &ir.Override{Name: o.Var.Value, Slot: target.Slot, Value: lw.expr(o.Value), Span: lw.span(o)})
				}
			case *decl.MethodDecl:
				if it.Body == nil || it.IsNative {
					continue
				}
				lw.method = lw.methods[it]
				lw.scopes = []map[string]*ir.Local{{}}
				for _, p := range lw.method.Params() {
					lw.scopes[0][p.Name] = p
				}
				lw.method.Body = lw.block(it.Body)
				lw.method, lw.scopes = nil, nil
			}
		}
		lw.comp = nil
	}
}

func (lw *lowerer) lowerSystems() {
	for _, d := range lw.file.Declarations {
		n, ok := d.(*decl.SystemDecl)
		if !ok {
			continue
		}
		sys := &ir.System{Name: n.Name.Value, Span: lw.span(n)}
		for i, p := range n.Parameters {
			var comp *ir.Ref
			if p.TypeDecl != nil {
				if t := lw.typ(lw.facts.Types.Of(p.TypeDecl)); t != nil {
					if info, ok := t.Info.(*ir.ComponentTypeInfo); ok {
						comp = &info.Component
					}
				}
				if g := lw.global(p.TypeDecl.Name, p); comp == nil && g.kind == kindComponent {
					comp = &g.ref
				}
			}
			if comp == nil {
				lw.fail(p, "system parameter %s has no component type", p.Name.Value)
			}
			sys.Params = append(sys.Params, &ir.SystemParam{Slot: i, Name: p.Name.Value, Component: *comp, Span: lw.span(p)})
		}
		for _, g := range lw.facts.Generators[n] {
			sys.Generators = append(sys.Generators, &ir.Generator{
				Name: g.Name, Target: lw.target(sys, g, g.ComponentPath, g.MethodName, false),
				Rate: g.Rate, RateInterval: g.RateInterval, Duration: g.Duration, Span: lw.span(g),
			})
		}
		for _, m := range lw.facts.Metrics[n] {
			sys.Metrics = append(sys.Metrics, &ir.Metric{
				Name: m.Name, Target: lw.target(sys, m, m.ComponentPath, m.MethodName, m.MetricType == "utilization"),
				MetricType: m.MetricType, Aggregation: m.Aggregation, Window: m.Window, Span: lw.span(m),
			})
		}
		lw.mod.Systems = append(lw.mod.Systems, sys)
	}
}

func (lw *lowerer) target(sys *ir.System, n positioned, componentPath, methodName string, componentOK bool) *ir.Target {
	parts := strings.Split(componentPath, ".")
	t := &ir.Target{Param: -1}
	for _, p := range sys.Params {
		if p.Name == parts[0] {
			t.Param = p.Slot
		}
	}
	if t.Param < 0 {
		lw.fail(n, "target %s.%s: no system parameter %s", componentPath, methodName, parts[0])
	}
	comp := sys.Params[t.Param].Component
	for _, part := range parts[1:] {
		f := lw.compSig(comp, n).Field(part)
		if f == nil || f.Kind != ir.FieldUses {
			lw.fail(n, "target %s.%s: %s has no dependency %s", componentPath, methodName, comp.Name, part)
		}
		t.Path = append(t.Path, &ir.FieldStep{Component: comp, Slot: f.Slot, Name: f.Name, Next: f.Component})
		comp = f.Component
	}
	sig := lw.compSig(comp, n)
	if sig.Method(methodName) != nil {
		ref := ir.MethodRef(comp, methodName)
		t.Method = &ref
		return t
	}
	if f := sig.Field(methodName); componentOK && f != nil && f.Kind == ir.FieldUses {
		t.Path = append(t.Path, &ir.FieldStep{Component: comp, Slot: f.Slot, Name: f.Name, Next: f.Component})
		return t
	}
	lw.fail(n, "target %s.%s: %s has no method %s", componentPath, methodName, comp.Name, methodName)
	return nil
}

// --- Names ---

// global finds what a file-level name refers to: one of the file's own
// declarations, or an import, which names a declaration in the imported
// module's interface.
func (lw *lowerer) global(name string, n positioned) global {
	defs, err := lw.file.AllDefinitions()
	if err != nil {
		return global{}
	}
	switch d := defs[name].(type) {
	case *decl.EnumDecl:
		return global{kindEnum, lw.ref(name)}
	case *decl.ComponentDecl:
		return global{kindComponent, lw.ref(name)}
	case *decl.MethodDecl:
		return global{kindFunc, lw.ref(name)}
	case *decl.AggregatorDecl:
		return global{kindAggregator, lw.ref(name)}
	case *decl.ImportDecl:
		ref := ir.Ref{Module: lw.facts.Imports.Of(d).Path, Name: d.ImportedItem.Value}
		i := lw.ifaceOf(ref.Module, n)
		switch {
		case i.Enum(ref.Name) != nil:
			return global{kindEnum, ref}
		case i.Component(ref.Name) != nil:
			return global{kindComponent, ref}
		case i.Func(ref.Name) != nil:
			return global{kindFunc, ref}
		case i.Aggregator(ref.Name) != nil:
			return global{kindAggregator, ref}
		}
		lw.fail(n, "import %s: %s declares no %s (importing a re-exported name isn't supported)", name, ref.Module, ref.Name)
	}
	return global{}
}

// declRef names a declaration inference handed us, which may be in another
// file: through the file it says it belongs to, or this file's imports.
func (lw *lowerer) declRef(n decl.Node, at positioned) ir.Ref {
	switch d := n.(type) {
	case *decl.ComponentDecl:
		if lw.comps[d] != nil {
			return lw.ref(d.Name.Value)
		}
		if d.ParentFileDecl != nil {
			ref := ir.Ref{Module: d.ParentFileDecl.FullPath, Name: d.Name.Value}
			lw.compSig(ref, at)
			return ref
		}
	case *decl.AggregatorDecl:
		if lw.aggs[d] != nil {
			return lw.ref(d.Name.Value)
		}
		if d.ParentFileDecl != nil {
			return ir.Ref{Module: d.ParentFileDecl.FullPath, Name: d.Name.Value}
		}
	case *decl.EnumDecl:
		if lw.enums[d] != nil {
			return lw.ref(d.Name.Value)
		}
		if d.ParentFileDecl != nil {
			return ir.Ref{Module: d.ParentFileDecl.FullPath, Name: d.Name.Value}
		}
	case *decl.MethodDecl:
		if lw.methods[d] != nil && d.BoundComponent == nil {
			return lw.ref(d.Name.Value)
		}
		if d.BoundComponent != nil {
			return ir.MethodRef(lw.declRef(d.BoundComponent, at), d.Name.Value)
		}
		if d.ParentFileDecl != nil {
			return ir.Ref{Module: d.ParentFileDecl.FullPath, Name: d.Name.Value}
		}
	default:
		lw.fail(at, "can't name a %T", n)
	}
	for _, imp := range lw.file.Declarations {
		if id, ok := imp.(*decl.ImportDecl); ok && lw.facts.Imports.Of(id).Item == n {
			return ir.Ref{Module: lw.facts.Imports.Of(id).Path, Name: id.ImportedItem.Value}
		}
	}
	lw.fail(at, "can't tell which module declares %v", n)
	return ir.Ref{}
}

// resolve finds what name means where it is used, in the order inference
// looks it up: locals, then the component's self, fields and methods, then
// the file's declarations and imports. It returns a *ir.Local, a
// *ir.FieldSig of the current component, a *ir.MethodSig of the current
// component, the current component's Ref for self, or a global.
func (lw *lowerer) resolve(name string, n positioned) any {
	for i := len(lw.scopes) - 1; i >= 0; i-- {
		if local, ok := lw.scopes[i][name]; ok {
			return local
		}
	}
	if lw.comp != nil {
		if name == "self" {
			return lw.ref(lw.comp.Name)
		}
		sig := lw.iface.Component(lw.comp.Name)
		if f := sig.Field(name); f != nil {
			return f
		}
		if m := sig.Method(name); m != nil {
			return m
		}
	}
	if g := lw.global(name, n); g.kind != kindNone {
		return g
	}
	return nil
}

func (lw *lowerer) self(n positioned, implicit bool) *ir.SelfRef {
	if lw.comp == nil {
		lw.fail(n, "self outside a component")
	}
	return &ir.SelfRef{ExprBase: ir.ExprBase{Span: lw.span(n), T: lw.comp.Type}, Component: lw.ref(lw.comp.Name), Implicit: implicit}
}

// componentOf names the component an expression's value is an instance of,
// or returns false.
func (lw *lowerer) componentOf(e ir.Expr, n positioned) (ir.Ref, bool) {
	switch x := e.(type) {
	case *ir.SelfRef:
		return x.Component, true
	case *ir.FieldRef:
		if f := lw.compSig(x.Component, n).Fields[x.Slot]; f.Kind == ir.FieldUses {
			return f.Component, true
		}
	}
	if t := e.Type(); t != nil {
		switch info := t.Info.(type) {
		case *ir.ComponentTypeInfo:
			return info.Component, true
		case *ir.RefTypeInfo:
			if pt := info.ParamType; pt != nil {
				if c, ok := pt.Info.(*ir.ComponentTypeInfo); ok {
					return c.Component, true
				}
			}
		}
	}
	return ir.Ref{}, false
}

// --- Types ---

// typ maps a type inference built around AST declarations to the same type
// built around Refs.
func (lw *lowerer) typ(t *value.Type) *value.Type {
	if t == nil {
		return nil
	}
	if out, ok := lw.types[t]; ok {
		return out
	}
	out := t
	switch t.Tag {
	case value.TypeTagEnum:
		d := t.Info.(*EnumTypeInfo).Decl
		if e := lw.enums[d]; e != nil {
			out = e.Type
		} else {
			ref := lw.declRef(d, d)
			out = ir.NewEnumType(ref, lw.ifaceOf(ref.Module, d).Enum(ref.Name).Variants)
		}
	case value.TypeTagComponent:
		d := t.Info.(*ComponentTypeInfo).Decl
		if c := lw.comps[d]; c != nil {
			out = c.Type
		} else {
			out = ir.NewComponentType(lw.declRef(d, d))
		}
	case value.TypeTagMethod:
		info := t.Info.(*MethodTypeInfo)
		if info.Aggregator != nil {
			out = &value.Type{Tag: value.TypeTagMethod, Info: &ir.MethodTypeInfo{Method: lw.declRef(info.Aggregator, info.Aggregator), Aggregator: true}}
		} else {
			out = &value.Type{Tag: value.TypeTagMethod, Info: &ir.MethodTypeInfo{Method: lw.declRef(info.Method, info.Method)}}
		}
	case value.TypeTagRef:
		info := t.Info.(*RefTypeInfo)
		out = &value.Type{Tag: value.TypeTagRef, Info: &ir.RefTypeInfo{Component: lw.declRef(info.Component, info.Component), ParamType: lw.typ(info.ParamType)}}
	case value.TypeTagTuple, value.TypeTagUnion:
		elems := t.Info.([]*value.Type)
		mapped := make([]*value.Type, len(elems))
		for i, el := range elems {
			mapped[i] = lw.typ(el)
		}
		out = &value.Type{Tag: t.Tag, Info: mapped}
	case value.TypeTagList, value.TypeTagOutcomes, value.TypeTagRange, value.TypeTagExpr:
		out = &value.Type{Tag: t.Tag, Info: lw.typ(t.Info.(*value.Type))}
	case value.TypeTagFuture:
		info := t.Info.(*value.FutureTypeInfo)
		out = &value.Type{Tag: t.Tag, Info: &value.FutureTypeInfo{ResultType: lw.typ(info.ResultType), LoopType: lw.typ(info.LoopType), IsBatch: info.IsBatch}}
	case value.TypeTagResolvedFuture:
		info := t.Info.(*value.ResolvedFutureTypeInfo)
		out = &value.Type{Tag: t.Tag, Info: &value.ResolvedFutureTypeInfo{FutureType: lw.typ(info.FutureType), ResolvedValue: info.ResolvedValue, LoopExprValue: info.LoopExprValue}}
	}
	lw.types[t] = out
	return out
}

func (lw *lowerer) base(n decl.Expr) ir.ExprBase {
	return ir.ExprBase{Span: lw.span(n), T: lw.typ(lw.facts.Types.Of(n))}
}

// --- Statements ---

// local declares v as a new local of the method, in the innermost scope.
func (lw *lowerer) local(v *decl.IdentifierExpr) *ir.Local {
	local := &ir.Local{Slot: len(lw.method.Locals), Name: v.Value, Type: lw.typ(lw.facts.Types.Of(v)), Span: lw.span(v)}
	lw.method.Locals = append(lw.method.Locals, local)
	lw.scopes[len(lw.scopes)-1][v.Value] = local
	return local
}

// lenOf is len(xs), the count a `for d in xs` or `gobatch d in xs` runs.
func (lw *lowerer) lenOf(xs decl.Expr) ir.Expr {
	return &ir.Len{ExprBase: ir.ExprBase{Span: lw.span(xs), T: value.IntType}, X: lw.expr(xs)}
}

func (lw *lowerer) push() { lw.scopes = append(lw.scopes, map[string]*ir.Local{}) }
func (lw *lowerer) pop()  { lw.scopes = lw.scopes[:len(lw.scopes)-1] }

func (lw *lowerer) block(b *decl.BlockStmt) *ir.Block {
	lw.push()
	defer lw.pop()
	out := &ir.Block{StmtBase: ir.StmtBase{Span: lw.span(b)}}
	for _, s := range b.Statements {
		out.Stmts = append(out.Stmts, lw.stmt(s))
	}
	return out
}

func (lw *lowerer) stmt(s decl.Stmt) ir.Stmt {
	if s == nil {
		return nil
	}
	sb := ir.StmtBase{Span: lw.span(s)}
	switch n := s.(type) {
	case *decl.BlockStmt:
		return lw.block(n)
	case *decl.LetStmt:
		val := lw.expr(n.Value)
		let := &ir.Let{StmtBase: sb, Value: val}
		for _, v := range n.Variables {
			let.Locals = append(let.Locals, lw.local(v))
		}
		return let
	case *decl.SetStmt:
		return &ir.Assign{StmtBase: sb, Target: lw.assignTarget(n.TargetExpr), Value: lw.expr(n.Value)}
	case *decl.ExprStmt:
		return &ir.ExprStmt{StmtBase: sb, X: lw.expr(n.Expression)}
	case *decl.ReturnStmt:
		ret := &ir.Return{StmtBase: sb}
		if n.ReturnValue != nil {
			ret.Value = lw.expr(n.ReturnValue)
		}
		return ret
	case *decl.IfStmt:
		out := &ir.If{StmtBase: sb, Cond: lw.expr(n.Condition), Then: lw.block(n.Then)}
		if n.Else != nil {
			out.Else = lw.stmt(n.Else)
		}
		return out
	case *decl.ForStmt:
		if n.Var == nil {
			return &ir.For{StmtBase: sb, Cond: lw.expr(n.Condition), Body: lw.stmt(n.Body)}
		}
		out := &ir.For{StmtBase: sb, Cond: lw.lenOf(n.Condition)}
		lw.push()
		out.Var = lw.local(n.Var)
		out.Body = lw.stmt(n.Body)
		lw.pop()
		return out
	case *decl.DelayStmt:
		return &ir.Delay{StmtBase: sb, Duration: lw.expr(n.Duration)}
	case *decl.SwitchStmt:
		out := &ir.Switch{StmtBase: sb, X: lw.expr(n.Expr)}
		for _, c := range n.Cases {
			out.Cases = append(out.Cases, &ir.SwitchCase{Span: lw.span(c), Cond: lw.expr(c.Condition), Body: lw.stmt(c.Body)})
		}
		if n.Default != nil {
			out.Default = lw.stmt(n.Default)
		}
		return out
	}
	return &ir.UnsupportedStmt{StmtBase: sb, What: fmt.Sprintf("%T", s)}
}

func (lw *lowerer) assignTarget(e decl.Expr) ir.Expr {
	if id, ok := e.(*decl.IdentifierExpr); ok {
		switch r := lw.resolve(id.Value, id).(type) {
		case *ir.Local:
			return &ir.LocalRef{ExprBase: ir.ExprBase{Span: lw.span(id), T: r.Type}, Local: r}
		case *ir.FieldSig:
			return lw.selfField(id, r, nil)
		}
		lw.fail(id, "cannot assign to %s", id.Value)
	}
	return lw.expr(e)
}

// selfField is a field of the current component read through an implicit
// self, as a bare field name lowers.
func (lw *lowerer) selfField(id *decl.IdentifierExpr, f *ir.FieldSig, t *value.Type) *ir.FieldRef {
	if t == nil {
		t = f.Type
	}
	return &ir.FieldRef{ExprBase: ir.ExprBase{Span: lw.span(id), T: t}, Recv: lw.self(id, true), Component: lw.ref(lw.comp.Name), Slot: f.Slot, Name: f.Name}
}

// --- Expressions ---

func (lw *lowerer) expr(e decl.Expr) ir.Expr {
	if e == nil {
		return nil
	}
	switch n := e.(type) {
	case *decl.LiteralExpr:
		b := lw.base(n)
		v := *LiteralValue(n)
		if b.T == nil {
			b.T = lw.typ(v.Type)
		}
		return &ir.Const{ExprBase: b, Value: v}
	case *decl.IdentifierExpr:
		return lw.ident(n)
	case *decl.MemberAccessExpr:
		return lw.member(n)
	case *decl.CallExpr:
		return lw.call(n)
	case *decl.BinaryExpr:
		return &ir.Binary{ExprBase: lw.base(n), Op: n.Operator, Left: lw.expr(n.Left), Right: lw.expr(n.Right)}
	case *decl.UnaryExpr:
		return &ir.Unary{ExprBase: lw.base(n), Op: n.Operator, X: lw.expr(n.Right)}
	case *decl.SampleExpr:
		return &ir.Sample{ExprBase: lw.base(n), From: lw.expr(n.FromExpr)}
	case *decl.RangeExpr:
		out := &ir.Range{ExprBase: lw.base(n), Low: lw.expr(n.Low), High: lw.expr(n.High)}
		if n.Mode != nil {
			out.Mode = lw.expr(n.Mode)
		}
		if n.Family != nil {
			out.Family = n.Family.Function.(*decl.IdentifierExpr).Value
			for _, a := range n.Family.ArgList {
				out.Args = append(out.Args, lw.expr(a))
			}
		}
		if t := lw.facts.Types.Of(n); t != nil && t.Tag == value.TypeTagRange {
			out.Int = t.Info.(*value.Type).Equals(value.IntType)
		}
		return out
	case *decl.DistributeExpr:
		out := &ir.Dist{ExprBase: lw.base(n), Total: lw.expr(n.TotalProb), Default: lw.expr(n.Default)}
		for _, c := range n.Cases {
			out.Cases = append(out.Cases, &ir.DistCase{Span: lw.span(c), Weight: lw.expr(c.Condition), Body: lw.expr(c.Body)})
		}
		return out
	case *decl.TupleExpr:
		out := &ir.Tuple{ExprBase: lw.base(n)}
		for _, c := range n.Children {
			out.Elems = append(out.Elems, lw.expr(c))
		}
		return out
	case *decl.IndexExpr:
		return &ir.Index{ExprBase: lw.base(n), Recv: lw.expr(n.Receiver), Key: lw.expr(n.Key)}
	case *decl.GoExpr:
		out := &ir.Go{ExprBase: lw.base(n)}
		lw.push()
		if n.Var != nil {
			out.Loop = lw.lenOf(n.LoopExpr)
			out.Var = lw.local(n.Var)
		} else if n.LoopExpr != nil {
			out.Loop = lw.expr(n.LoopExpr)
		}
		if n.Expr != nil {
			out.Body = lw.expr(n.Expr)
		} else {
			out.Body = lw.stmt(n.Stmt)
		}
		lw.pop()
		return out
	case *decl.WaitExpr:
		return lw.wait(n)
	}
	return &ir.UnsupportedExpr{ExprBase: lw.base(e), What: fmt.Sprintf("%T", e)}
}

func (lw *lowerer) ident(n *decl.IdentifierExpr) ir.Expr {
	switch r := lw.resolve(n.Value, n).(type) {
	case *ir.Local:
		return &ir.LocalRef{ExprBase: lw.base(n), Local: r}
	case ir.Ref:
		return lw.self(n, false)
	case *ir.FieldSig:
		return lw.selfField(n, r, lw.typ(lw.facts.Types.Of(n)))
	}
	return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "identifier " + n.Value}
}

// member lowers `recv.name`: an enum variant when recv names an enum, else a
// field of the component recv evaluates to.
func (lw *lowerer) member(n *decl.MemberAccessExpr) ir.Expr {
	if id, ok := n.Receiver.(*decl.IdentifierExpr); ok {
		if g, ok := lw.resolve(id.Value, id).(global); ok && g.kind == kindEnum {
			variants := lw.ifaceOf(g.ref.Module, n).Enum(g.ref.Name).Variants
			idx := slices.Index(variants, n.Member.Value)
			if idx < 0 {
				lw.fail(n, "enum %s has no variant %s", g.ref.Name, n.Member.Value)
			}
			return &ir.EnumConst{ExprBase: ir.ExprBase{Span: lw.span(n), T: ir.NewEnumType(g.ref, variants)}, Enum: g.ref, Index: idx, Variant: n.Member.Value}
		}
	}
	recv := lw.expr(n.Receiver)
	comp, ok := lw.componentOf(recv, n)
	if !ok {
		return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "member " + n.Member.Value + " of a non-component"}
	}
	f := lw.compSig(comp, n).Field(n.Member.Value)
	if f == nil {
		lw.fail(n, "%s has no field %s", comp.Name, n.Member.Value)
	}
	b := lw.base(n)
	if b.T == nil {
		b.T = f.Type
	}
	return &ir.FieldRef{ExprBase: b, Recv: recv, Component: comp, Slot: f.Slot, Name: f.Name}
}

func (lw *lowerer) call(n *decl.CallExpr) ir.Expr {
	if fn, ok := n.Function.(*decl.IdentifierExpr); ok && fn.Value == "len" && len(n.ArgList) == 1 && lw.resolve("len", fn) == nil {
		return &ir.Len{ExprBase: lw.base(n), X: lw.expr(n.ArgList[0])}
	}
	out := &ir.Call{ExprBase: lw.base(n)}
	var sig *ir.MethodSig
	switch fn := n.Function.(type) {
	case *decl.IdentifierExpr:
		switch r := lw.resolve(fn.Value, fn).(type) {
		case *ir.MethodSig:
			sig = r
			out.Recv = lw.self(fn, true)
			out.Method = ir.MethodRef(lw.ref(lw.comp.Name), fn.Value)
		case global:
			if r.kind != kindFunc {
				return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "call to " + fn.Value}
			}
			sig = lw.ifaceOf(r.ref.Module, fn).Func(r.ref.Name)
			out.Method = r.ref
		default:
			return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "call to " + fn.Value}
		}
	case *decl.MemberAccessExpr:
		recv := lw.expr(fn.Receiver)
		comp, ok := lw.componentOf(recv, fn)
		if !ok {
			return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "call on a non-component"}
		}
		csig := lw.compSig(comp, fn)
		if sig = csig.Method(fn.Member.Value); sig == nil {
			lw.fail(fn, "%s has no method %s", comp.Name, fn.Member.Value)
		}
		out.Recv = recv
		out.Method = ir.MethodRef(comp, fn.Member.Value)
		out.Dispatch = csig.Interface || csig.Native
	default:
		return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: fmt.Sprintf("call through %T", n.Function)}
	}
	if !n.IsNamed {
		for _, a := range n.ArgList {
			out.Args = append(out.Args, lw.expr(a))
		}
		return out
	}
	for _, p := range sig.Params {
		a, ok := n.ArgMap[p.Name]
		if !ok {
			lw.fail(n, "call to %s: no argument %s", out.Method.Name, p.Name)
		}
		out.Args = append(out.Args, lw.expr(a))
	}
	return out
}

func (lw *lowerer) wait(n *decl.WaitExpr) ir.Expr {
	out := &ir.Wait{ExprBase: lw.base(n)}
	for _, f := range n.FutureNames {
		out.Futures = append(out.Futures, lw.ident(f))
	}
	if n.AggregatorName != nil {
		name := n.AggregatorName.(*decl.IdentifierExpr)
		g, ok := lw.resolve(name.Value, name).(global)
		if !ok || g.kind != kindAggregator {
			lw.fail(name, "%s is not an aggregator", name.Value)
		}
		out.Aggregator = &g.ref
	}
	for _, a := range n.AggregatorArgs {
		out.Args = append(out.Args, &ir.NamedArg{Value: lw.expr(a)})
	}
	names := make([]string, 0, len(n.AggregatorParams))
	for name := range n.AggregatorParams {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out.Args = append(out.Args, &ir.NamedArg{Name: name, Value: lw.expr(n.AggregatorParams[name])})
	}
	return out
}
