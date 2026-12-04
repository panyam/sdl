package loader

import (
	"fmt"
	"sort"
	"strings"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// Lower turns root, a validated file, into an ir.Program covering root and
// every file it imports. Lowering reads the types inference left on the AST,
// so root must have passed Validate. An error from Lower is an internal
// error: it means the validator let through something lowering can't
// represent, and it names the node's position.
func (l *Loader) Lower(root *FileStatus) (prog *ir.Program, err error) {
	if root == nil || root.FileDecl == nil {
		return nil, fmt.Errorf("lower: no parsed file")
	}
	if root.HasErrors() || root.LastValidated.IsZero() {
		return nil, fmt.Errorf("lower: %s has not passed validation", root.FullPath)
	}
	lw := &lowerer{
		loader:  l,
		prog:    &ir.Program{},
		fileIDs: map[string]int{},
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
			prog, err = nil, lerr
		}
	}()
	files := lw.collectFiles(root.FileDecl)
	for _, f := range files {
		lw.declare(f)
	}
	for _, f := range files {
		lw.layout(f)
	}
	for _, f := range files {
		lw.lowerBodies(f)
	}
	for _, f := range files {
		lw.lowerSystems(f)
	}
	return lw.prog, nil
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

type lowerer struct {
	loader  *Loader
	prog    *ir.Program
	fileIDs map[string]int
	enums   map[*decl.EnumDecl]*ir.Enum
	comps   map[*decl.ComponentDecl]*ir.Component
	methods map[*decl.MethodDecl]*ir.Method
	aggs    map[*decl.AggregatorDecl]*ir.Aggregator
	types   map[*value.Type]*value.Type

	// The declaration being lowered.
	file   *decl.FileDecl
	comp   *ir.Component
	cdecl  *decl.ComponentDecl
	method *ir.Method
	scopes []map[string]*ir.Local
}

func (lw *lowerer) fail(n positioned, format string, args ...any) {
	var pos decl.Location
	if n != nil {
		pos = n.Pos()
	}
	path := ""
	if lw.file != nil {
		path = lw.file.FullPath
	}
	panic(&lowerError{file: path, pos: pos, msg: fmt.Sprintf(format, args...)})
}

// collectFiles lists root and the files it imports, transitively, in import
// order, and gives each an id.
func (lw *lowerer) collectFiles(root *decl.FileDecl) (out []*decl.FileDecl) {
	var visit func(f *decl.FileDecl)
	visit = func(f *decl.FileDecl) {
		if _, seen := lw.fileIDs[f.FullPath]; seen {
			return
		}
		lw.fileIDs[f.FullPath] = len(lw.prog.Files)
		lw.prog.Files = append(lw.prog.Files, &ir.File{ID: len(lw.prog.Files), Path: f.FullPath})
		out = append(out, f)
		for _, d := range f.Declarations {
			imp, ok := d.(*decl.ImportDecl)
			if !ok {
				continue
			}
			fs := lw.loader.fileStatuses[imp.ResolvedFullPath]
			if fs == nil || fs.FileDecl == nil {
				lw.file = f
				lw.fail(imp, "import %s was not loaded", imp.ImportedAs())
			}
			visit(fs.FileDecl)
		}
	}
	visit(root)
	return
}

func (lw *lowerer) span(n positioned) ir.Span {
	if n == nil {
		return ir.Span{File: lw.fileIDs[lw.file.FullPath]}
	}
	s, e := n.Pos(), n.End()
	return ir.Span{
		File:  lw.fileIDs[lw.file.FullPath],
		Start: ir.Pos{Offset: s.Pos, Line: s.Line, Col: s.Col},
		End:   ir.Pos{Offset: e.Pos, Line: e.Line, Col: e.Col},
	}
}

// declare creates an ir node for each enum, component, method, function and
// aggregator in f, so that later passes can refer to them in any order.
func (lw *lowerer) declare(f *decl.FileDecl) {
	lw.file = f
	for _, d := range f.Declarations {
		switch n := d.(type) {
		case *decl.EnumDecl:
			e := &ir.Enum{ID: len(lw.prog.Enums), Name: n.Name.Value, Variants: n.Variants(), Span: lw.span(n)}
			e.Type = ir.NewEnumType(e)
			lw.enums[n] = e
			lw.prog.Enums = append(lw.prog.Enums, e)
		case *decl.ComponentDecl:
			c := &ir.Component{ID: len(lw.prog.Components), Name: n.Name.Value, Native: n.IsNative, Span: lw.span(n)}
			c.Type = ir.NewComponentType(c)
			lw.comps[n] = c
			lw.prog.Components = append(lw.prog.Components, c)
			for _, item := range n.Body {
				if md, ok := item.(*decl.MethodDecl); ok {
					m := &ir.Method{Name: md.Name.Value, Component: c, Native: n.IsNative || md.IsNative, Span: lw.span(md)}
					lw.methods[md] = m
					c.Methods = append(c.Methods, m)
				}
			}
		case *decl.MethodDecl:
			m := &ir.Method{Name: n.Name.Value, Native: n.IsNative, Span: lw.span(n)}
			lw.methods[n] = m
			lw.prog.Funcs = append(lw.prog.Funcs, m)
		case *decl.AggregatorDecl:
			a := &ir.Aggregator{ID: len(lw.prog.Aggregators), Name: n.Name.Value, Span: lw.span(n)}
			lw.aggs[n] = a
			lw.prog.Aggregators = append(lw.prog.Aggregators, a)
		}
	}
}

// layout numbers each component's fields and each method's parameters, and
// fills in their types.
func (lw *lowerer) layout(f *decl.FileDecl) {
	lw.file = f
	for _, d := range f.Declarations {
		switch n := d.(type) {
		case *decl.ComponentDecl:
			c := lw.comps[n]
			for _, item := range n.Body {
				switch it := item.(type) {
				case *decl.ParamDecl:
					c.Fields = append(c.Fields, &ir.Field{
						Slot: len(c.Fields), Name: it.Name.Value, Kind: ir.FieldParam,
						Type: lw.paramType(it), Span: lw.span(it),
					})
				case *decl.UsesDecl:
					dep := lw.comps[it.ResolvedComponent]
					if dep == nil {
						lw.fail(it, "uses %s: component %s was not lowered", it.Name.Value, it.ComponentName.Value)
					}
					c.Fields = append(c.Fields, &ir.Field{
						Slot: len(c.Fields), Name: it.Name.Value, Kind: ir.FieldUses,
						Type: dep.Type, Component: dep, Construct: it.Overrides != nil, Span: lw.span(it),
					})
				}
			}
			for _, item := range n.Body {
				if md, ok := item.(*decl.MethodDecl); ok {
					lw.layoutMethod(md)
				}
			}
		case *decl.MethodDecl:
			lw.layoutMethod(n)
		case *decl.AggregatorDecl:
			a := lw.aggs[n]
			for i, p := range n.Parameters {
				a.Params = append(a.Params, &ir.Local{Slot: i, Name: p.Name.Value, Type: lw.paramType(p), Span: lw.span(p)})
			}
			if n.ReturnType != nil {
				a.Return = lw.typ(n.ReturnType.ResolvedType())
			}
		}
	}
}

func (lw *lowerer) layoutMethod(md *decl.MethodDecl) {
	m := lw.methods[md]
	for _, p := range md.Parameters {
		m.Locals = append(m.Locals, &ir.Local{Slot: len(m.Locals), Name: p.Name.Value, Type: lw.paramType(p), Span: lw.span(p)})
	}
	m.NumParams = len(m.Locals)
	if md.ReturnType != nil {
		m.Return = lw.typ(md.ReturnType.ResolvedType())
	}
}

// paramType is a param's declared type, or the type inference gave its
// default value when it declares none.
func (lw *lowerer) paramType(p *decl.ParamDecl) *value.Type {
	if p.TypeDecl != nil && p.TypeDecl.ResolvedType() != nil {
		return lw.typ(p.TypeDecl.ResolvedType())
	}
	if p.DefaultValue != nil {
		return lw.typ(p.DefaultValue.InferredType())
	}
	return lw.typ(p.Name.InferredType())
}

// lowerBodies lowers param defaults, dependency overrides and method bodies.
func (lw *lowerer) lowerBodies(f *decl.FileDecl) {
	lw.file = f
	for _, d := range f.Declarations {
		n, ok := d.(*decl.ComponentDecl)
		if !ok || n.IsNative {
			continue
		}
		lw.comp, lw.cdecl = lw.comps[n], n
		for _, item := range n.Body {
			switch it := item.(type) {
			case *decl.ParamDecl:
				if it.DefaultValue != nil {
					lw.comp.Field(it.Name.Value).Default = lw.expr(it.DefaultValue)
				}
			case *decl.UsesDecl:
				field := lw.comp.Field(it.Name.Value)
				for _, o := range it.Overrides {
					target := field.Component.Field(o.Var.Value)
					field.Overrides = append(field.Overrides, &ir.Override{Name: o.Var.Value, Field: target, Value: lw.expr(o.Value), Span: lw.span(o)})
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
		lw.comp, lw.cdecl = nil, nil
	}
}

func (lw *lowerer) lowerSystems(f *decl.FileDecl) {
	lw.file = f
	for _, d := range f.Declarations {
		n, ok := d.(*decl.SystemDecl)
		if !ok {
			continue
		}
		sys := &ir.System{Name: n.Name.Value, Span: lw.span(n)}
		for i, p := range n.Parameters {
			var comp *ir.Component
			if p.TypeDecl != nil {
				if t := p.TypeDecl.ResolvedType(); t != nil && t.Tag == value.TypeTagComponent {
					comp = lw.comps[t.Info.(*decl.ComponentDecl)]
				}
			}
			if comp == nil {
				if node, ok := lw.global(p.TypeDecl.Name); ok {
					comp, _ = lw.lowered(node).(*ir.Component)
				}
			}
			if comp == nil {
				lw.fail(p, "system parameter %s has no component type", p.Name.Value)
			}
			sys.Params = append(sys.Params, &ir.SystemParam{Slot: i, Name: p.Name.Value, Component: comp, Span: lw.span(p)})
		}
		for _, g := range n.Generators {
			sys.Generators = append(sys.Generators, &ir.Generator{
				Name: g.Name, Target: lw.target(sys, g, g.ComponentPath, g.MethodName, false),
				Rate: g.Rate, RateInterval: g.RateInterval, Duration: g.Duration, Span: lw.span(g),
			})
		}
		for _, m := range n.Metrics {
			sys.Metrics = append(sys.Metrics, &ir.Metric{
				Name: m.Name, Target: lw.target(sys, m, m.ComponentPath, m.MethodName, m.MetricType == "utilization"),
				MetricType: m.MetricType, Aggregation: m.Aggregation, Window: m.Window, Span: lw.span(m),
			})
		}
		lw.prog.Systems = append(lw.prog.Systems, sys)
	}
}

func (lw *lowerer) target(sys *ir.System, n positioned, componentPath, methodName string, componentOK bool) *ir.Target {
	parts := strings.Split(componentPath, ".")
	t := &ir.Target{}
	for _, p := range sys.Params {
		if p.Name == parts[0] {
			t.Param = p
		}
	}
	if t.Param == nil {
		lw.fail(n, "target %s.%s: no system parameter %s", componentPath, methodName, parts[0])
	}
	comp := t.Param.Component
	for _, part := range parts[1:] {
		f := comp.Field(part)
		if f == nil || f.Kind != ir.FieldUses {
			lw.fail(n, "target %s.%s: %s has no dependency %s", componentPath, methodName, comp.Name, part)
		}
		t.Path = append(t.Path, f)
		comp = f.Component
	}
	if t.Method = comp.Method(methodName); t.Method != nil {
		return t
	}
	if f := comp.Field(methodName); componentOK && f != nil && f.Kind == ir.FieldUses {
		t.Path = append(t.Path, f)
		return t
	}
	lw.fail(n, "target %s.%s: %s has no method %s", componentPath, methodName, comp.Name, methodName)
	return nil
}

// --- Names ---

// global looks name up among f's own declarations and its imports.
func (lw *lowerer) global(name string) (decl.Node, bool) {
	defs, err := lw.file.AllDefinitions()
	if err != nil {
		return nil, false
	}
	node, ok := defs[name]
	for ok {
		imp, isImport := node.(*decl.ImportDecl)
		if !isImport {
			break
		}
		node, ok = imp.ResolvedItem, imp.ResolvedItem != nil
	}
	return node, ok
}

// lowered returns the ir node for a declaration, or nil.
func (lw *lowerer) lowered(n decl.Node) any {
	switch d := n.(type) {
	case *decl.EnumDecl:
		return lw.enums[d]
	case *decl.ComponentDecl:
		return lw.comps[d]
	case *decl.MethodDecl:
		return lw.methods[d]
	case *decl.AggregatorDecl:
		return lw.aggs[d]
	}
	return nil
}

// resolve finds what name means where it is used, in the order inference
// looks it up: locals, then the component's self, fields and methods, then
// the file's declarations and imports.
func (lw *lowerer) resolve(name string) any {
	for i := len(lw.scopes) - 1; i >= 0; i-- {
		if local, ok := lw.scopes[i][name]; ok {
			return local
		}
	}
	if lw.comp != nil {
		if name == "self" {
			return lw.comp
		}
		if f := lw.comp.Field(name); f != nil {
			return f
		}
		if m := lw.comp.Method(name); m != nil {
			return m
		}
	}
	if node, ok := lw.global(name); ok {
		return lw.lowered(node)
	}
	return nil
}

func (lw *lowerer) self(n positioned, implicit bool) *ir.SelfRef {
	if lw.comp == nil {
		lw.fail(n, "self outside a component")
	}
	return &ir.SelfRef{ExprBase: ir.ExprBase{Span: lw.span(n), T: lw.comp.Type}, Component: lw.comp, Implicit: implicit}
}

// componentOf is the component an expression's value is an instance of.
func (lw *lowerer) componentOf(e ir.Expr) *ir.Component {
	switch x := e.(type) {
	case *ir.SelfRef:
		return x.Component
	case *ir.FieldRef:
		if x.Field.Kind == ir.FieldUses {
			return x.Field.Component
		}
	}
	if t := e.Type(); t != nil {
		switch t.Tag {
		case value.TypeTagComponent:
			return t.Info.(*ir.Component)
		case value.TypeTagRef:
			if info, ok := t.Info.(*ir.RefTypeInfo); ok && info.ParamType != nil && info.ParamType.Tag == value.TypeTagComponent {
				return info.ParamType.Info.(*ir.Component)
			}
		}
	}
	return nil
}

// --- Types ---

// typ maps a type inference built around AST declarations to the same type
// built around ir nodes.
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
		if e := lw.enums[t.Info.(*decl.EnumDecl)]; e != nil {
			out = e.Type
		}
	case value.TypeTagComponent:
		if c := lw.comps[t.Info.(*decl.ComponentDecl)]; c != nil {
			out = c.Type
		}
	case value.TypeTagMethod:
		info := t.Info.(*decl.MethodTypeInfo)
		out = &value.Type{Tag: value.TypeTagMethod, Info: &ir.MethodTypeInfo{Method: lw.methods[info.Method], Aggregator: lw.aggs[info.Aggregator]}}
	case value.TypeTagRef:
		info := t.Info.(*decl.RefTypeInfo)
		out = &value.Type{Tag: value.TypeTagRef, Info: &ir.RefTypeInfo{Component: lw.comps[info.Component], ParamType: lw.typ(info.ParamType)}}
	case value.TypeTagTuple, value.TypeTagUnion:
		elems := t.Info.([]*value.Type)
		mapped := make([]*value.Type, len(elems))
		for i, el := range elems {
			mapped[i] = lw.typ(el)
		}
		out = &value.Type{Tag: t.Tag, Info: mapped}
	case value.TypeTagList, value.TypeTagOutcomes, value.TypeTagExpr:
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
	return ir.ExprBase{Span: lw.span(n), T: lw.typ(n.InferredType())}
}

// --- Statements ---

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
			local := &ir.Local{Slot: len(lw.method.Locals), Name: v.Value, Type: lw.typ(v.InferredType()), Span: lw.span(v)}
			lw.method.Locals = append(lw.method.Locals, local)
			lw.scopes[len(lw.scopes)-1][v.Value] = local
			let.Locals = append(let.Locals, local)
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
		return &ir.For{StmtBase: sb, Cond: lw.expr(n.Condition), Body: lw.stmt(n.Body)}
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
		switch r := lw.resolve(id.Value).(type) {
		case *ir.Local:
			return &ir.LocalRef{ExprBase: ir.ExprBase{Span: lw.span(id), T: r.Type}, Local: r}
		case *ir.Field:
			return &ir.FieldRef{ExprBase: ir.ExprBase{Span: lw.span(id), T: r.Type}, Recv: lw.self(id, true), Field: r}
		}
		lw.fail(id, "cannot assign to %s", id.Value)
	}
	return lw.expr(e)
}

// --- Expressions ---

func (lw *lowerer) expr(e decl.Expr) ir.Expr {
	if e == nil {
		return nil
	}
	switch n := e.(type) {
	case *decl.LiteralExpr:
		b := lw.base(n)
		if b.T == nil {
			b.T = lw.typ(n.Value.Type)
		}
		return &ir.Const{ExprBase: b, Value: n.Value}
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
		out := &ir.Go{ExprBase: lw.base(n), Loop: lw.expr(n.LoopExpr)}
		lw.push()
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
	switch r := lw.resolve(n.Value).(type) {
	case *ir.Local:
		return &ir.LocalRef{ExprBase: lw.base(n), Local: r}
	case *ir.Component:
		if r == lw.comp && n.Value == "self" {
			return lw.self(n, false)
		}
	case *ir.Field:
		b := lw.base(n)
		if b.T == nil {
			b.T = r.Type
		}
		return &ir.FieldRef{ExprBase: b, Recv: lw.self(n, true), Field: r}
	}
	return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "identifier " + n.Value}
}

// member lowers `recv.name`: an enum variant when recv names an enum, else a
// field of the component recv evaluates to.
func (lw *lowerer) member(n *decl.MemberAccessExpr) ir.Expr {
	if id, ok := n.Receiver.(*decl.IdentifierExpr); ok {
		if e, ok := lw.resolve(id.Value).(*ir.Enum); ok {
			idx := -1
			for i, v := range e.Variants {
				if v == n.Member.Value {
					idx = i
				}
			}
			if idx < 0 {
				lw.fail(n, "enum %s has no variant %s", e.Name, n.Member.Value)
			}
			return &ir.EnumConst{ExprBase: ir.ExprBase{Span: lw.span(n), T: e.Type}, Enum: e, Index: idx}
		}
	}
	recv := lw.expr(n.Receiver)
	comp := lw.componentOf(recv)
	if comp == nil {
		return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "member " + n.Member.Value + " of a non-component"}
	}
	f := comp.Field(n.Member.Value)
	if f == nil {
		lw.fail(n, "%s has no field %s", comp.Name, n.Member.Value)
	}
	b := lw.base(n)
	if b.T == nil {
		b.T = f.Type
	}
	return &ir.FieldRef{ExprBase: b, Recv: recv, Field: f}
}

func (lw *lowerer) call(n *decl.CallExpr) ir.Expr {
	out := &ir.Call{ExprBase: lw.base(n)}
	switch fn := n.Function.(type) {
	case *decl.IdentifierExpr:
		m, ok := lw.resolve(fn.Value).(*ir.Method)
		if !ok {
			return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "call to " + fn.Value}
		}
		out.Method = m
		if m.Component != nil {
			out.Recv = lw.self(fn, true)
		}
	case *decl.MemberAccessExpr:
		recv := lw.expr(fn.Receiver)
		comp := lw.componentOf(recv)
		if comp == nil {
			return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: "call on a non-component"}
		}
		if out.Method = comp.Method(fn.Member.Value); out.Method == nil {
			lw.fail(fn, "%s has no method %s", comp.Name, fn.Member.Value)
		}
		out.Recv = recv
	default:
		return &ir.UnsupportedExpr{ExprBase: lw.base(n), What: fmt.Sprintf("call through %T", n.Function)}
	}
	if !n.IsNamed {
		for _, a := range n.ArgList {
			out.Args = append(out.Args, lw.expr(a))
		}
		return out
	}
	for _, p := range out.Method.Params() {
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
		a, ok := lw.resolve(n.AggregatorName.Value).(*ir.Aggregator)
		if !ok {
			lw.fail(n.AggregatorName, "%s is not an aggregator", n.AggregatorName.Value)
		}
		out.Aggregator = a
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
