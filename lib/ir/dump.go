package ir

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/panyam/sdl/lib/value"
)

// DumpModule prints m as indented text, one node per line, with slots,
// types and spans. rel shortens module paths, and may be nil. A ref to m's
// own declarations prints as its bare name, and a ref into another module as
// path:Name. The format is stable, so tests compare it with checked-in
// snapshots.
func DumpModule(m *Module, rel func(string) string) string {
	d := &dumper{mod: m.Path, rel: rel}
	d.line(0, "module %s", d.path(m.Path))
	for _, imp := range m.Imports {
		d.line(1, "import %s", d.path(imp))
	}
	for _, e := range m.Enums {
		d.line(0, "enum %s {%s} %s", e.Name, strings.Join(e.Variants, ", "), spanString(e.Span))
	}
	for _, a := range m.Aggregators {
		d.line(0, "aggregator %s(%s) %s %s", a.Name, d.locals(a.Params), d.typ(a.Return), spanString(a.Span))
	}
	for _, f := range m.Funcs {
		d.method(0, "func", f)
	}
	for _, c := range m.Components {
		kind := "component"
		if c.Native {
			kind = "native component"
		} else if c.Interface {
			kind = "interface"
		}
		d.line(0, "%s %s %s", kind, c.Name, spanString(c.Span))
		for _, f := range c.Fields {
			d.field(1, f)
		}
		for _, meth := range c.Methods {
			d.method(1, "method", meth)
		}
	}
	for _, s := range m.Systems {
		d.line(0, "system %s %s", s.Name, spanString(s.Span))
		for _, sp := range s.Params {
			d.line(1, "param %d %s %s %s", sp.Slot, sp.Name, d.ref(sp.Component), spanString(sp.Span))
		}
		for _, g := range s.Generators {
			d.line(1, "generator %q %s rate=%g/%gs duration=%gs %s", g.Name, d.target(s, g.Target), g.Rate, g.RateInterval, g.Duration, spanString(g.Span))
		}
		for _, mt := range s.Metrics {
			d.line(1, "metric %q %s %s %s window=%gs %s", mt.Name, d.target(s, mt.Target), mt.MetricType, mt.Aggregation, mt.Window, spanString(mt.Span))
		}
	}
	return d.b.String()
}

// DumpInterface prints i, one declaration per line.
func DumpInterface(i *Interface, rel func(string) string) string {
	d := &dumper{mod: i.Path, rel: rel}
	d.line(0, "interface %s", d.path(i.Path))
	for _, e := range i.Enums {
		d.line(1, "enum %s {%s}", e.Name, strings.Join(e.Variants, ", "))
	}
	for _, a := range i.Aggregators {
		d.line(1, "aggregator %s", d.sig(a))
	}
	for _, f := range i.Funcs {
		d.line(1, "func %s", d.sig(f))
	}
	for _, c := range i.Components {
		kind := "component"
		if c.Native {
			kind = "native component"
		} else if c.Interface {
			kind = "interface"
		}
		d.line(1, "%s %s", kind, c.Name)
		for _, f := range c.Fields {
			if f.Kind == FieldUses {
				d.line(2, "field %d %s uses %s", f.Slot, f.Name, d.ref(f.Component))
			} else {
				d.line(2, "field %d %s param %s", f.Slot, f.Name, d.typ(f.Type))
			}
		}
		for _, m := range c.Methods {
			d.line(2, "method %s", d.sig(m))
		}
	}
	return d.b.String()
}

// HashInterface returns a hash of everything DumpInterface prints for i.
// The dump has no source positions, so a change inside a method body, even
// one that moves later declarations, keeps the hash.
func HashInterface(i *Interface) string {
	sum := sha256.Sum256([]byte(DumpInterface(i, nil)))
	return hex.EncodeToString(sum[:])
}

// DumpProgram prints the linked program: its modules, its entry systems and
// each reachable declaration with its program id. Bodies are in the modules'
// dumps.
func DumpProgram(p *Program, rel func(string) string) string {
	d := &dumper{rel: rel}
	for i, m := range p.Modules {
		d.line(0, "module %d %s", i, d.path(m.Path))
	}
	for _, s := range p.Systems {
		d.line(0, "system %s", d.ref(s.Ref))
	}
	for i, r := range p.Enums {
		d.line(0, "enum %d %s", i, d.ref(r))
	}
	for i, r := range p.Components {
		d.line(0, "component %d %s", i, d.ref(r))
	}
	for i, r := range p.Methods {
		d.line(0, "method %d %s", i, d.ref(r))
	}
	for i, r := range p.Aggregators {
		d.line(0, "aggregator %d %s", i, d.ref(r))
	}
	return d.b.String()
}

// typ prints a type briefly: enums and components by ref, and `?` for a
// missing type.
func (d *dumper) typ(t *value.Type) string {
	if t == nil {
		return "?"
	}
	switch t.Tag {
	case value.TypeTagSimple:
		return t.Info.(string)
	case value.TypeTagVoid:
		return "void"
	case value.TypeTagNil:
		return "nil"
	case value.TypeTagEnum:
		if e, ok := t.Info.(*EnumTypeInfo); ok {
			return "enum " + d.ref(e.Enum)
		}
	case value.TypeTagComponent:
		if c, ok := t.Info.(*ComponentTypeInfo); ok {
			return d.ref(c.Component)
		}
	case value.TypeTagMethod:
		if m, ok := t.Info.(*MethodTypeInfo); ok {
			if m.Aggregator {
				return "aggregator " + d.ref(m.Method)
			}
			return "method " + d.ref(m.Method)
		}
		return "method"
	case value.TypeTagRef:
		if r, ok := t.Info.(*RefTypeInfo); ok {
			return fmt.Sprintf("ref %s.%s", d.ref(r.Component), d.typ(r.ParamType))
		}
	case value.TypeTagTuple, value.TypeTagUnion:
		sep := ", "
		if t.Tag == value.TypeTagUnion {
			sep = " | "
		}
		var parts []string
		for _, el := range t.Info.([]*value.Type) {
			parts = append(parts, d.typ(el))
		}
		return "(" + strings.Join(parts, sep) + ")"
	case value.TypeTagList:
		return "List[" + d.typ(t.Info.(*value.Type)) + "]"
	case value.TypeTagOutcomes:
		return "Outcomes[" + d.typ(t.Info.(*value.Type)) + "]"
	case value.TypeTagRange:
		return "Range[" + d.typ(t.Info.(*value.Type)) + "]"
	case value.TypeTagExpr:
		return "Expr[" + d.typ(t.Info.(*value.Type)) + "]"
	case value.TypeTagFuture:
		info := t.Info.(*value.FutureTypeInfo)
		if info.IsBatch {
			return "Future[" + d.typ(info.ResultType) + " x " + d.typ(info.LoopType) + "]"
		}
		return "Future[" + d.typ(info.ResultType) + "]"
	}
	return t.String()
}

type dumper struct {
	b   strings.Builder
	mod string
	rel func(string) string
}

func (d *dumper) path(p string) string {
	if d.rel != nil {
		return d.rel(p)
	}
	return p
}

// ref prints r as a bare name inside its own module, else as path:Name.
func (d *dumper) ref(r Ref) string {
	if r.Module == d.mod {
		return r.Name
	}
	return d.path(r.Module) + ":" + r.Name
}

func (d *dumper) sig(m *MethodSig) string {
	var parts []string
	for _, p := range m.Params {
		parts = append(parts, p.Name+" "+d.typ(p.Type))
	}
	return fmt.Sprintf("%s(%s) %s", m.Name, strings.Join(parts, ", "), d.typ(m.Return))
}

func (d *dumper) line(indent int, format string, args ...any) {
	d.b.WriteString(strings.Repeat("  ", indent))
	fmt.Fprintf(&d.b, format, args...)
	d.b.WriteString("\n")
}

func spanString(s Span) string {
	return fmt.Sprintf("@%d:%d-%d:%d", s.Start.Line, s.Start.Col, s.End.Line, s.End.Col)
}

func (d *dumper) locals(ls []*Local) string {
	var parts []string
	for _, l := range ls {
		parts = append(parts, fmt.Sprintf("%d %s %s", l.Slot, l.Name, d.typ(l.Type)))
	}
	return strings.Join(parts, ", ")
}

func (d *dumper) target(s *System, t *Target) string {
	parts := []string{fmt.Sprintf("param %d %s", t.Param, s.Params[t.Param].Name)}
	for _, f := range t.Path {
		parts = append(parts, fmt.Sprintf("field %d %s", f.Slot, f.Name))
	}
	if t.Method != nil {
		parts = append(parts, "method "+d.ref(*t.Method))
	}
	return strings.Join(parts, " / ")
}

func (d *dumper) field(indent int, f *Field) {
	if f.Kind == FieldParam {
		d.line(indent, "field %d %s param %s %s", f.Slot, f.Name, d.typ(f.Type), spanString(f.Span))
		if f.Default != nil {
			d.line(indent+1, "default")
			d.expr(indent+2, f.Default)
		}
		return
	}
	how := "wired by parent"
	if f.Construct {
		how = "constructed"
	}
	if f.List {
		d.line(indent, "field %d %s uses list of %s %s %s", f.Slot, f.Name, d.ref(f.Component), how, spanString(f.Span))
	} else {
		d.line(indent, "field %d %s uses %s %s %s", f.Slot, f.Name, d.ref(f.Component), how, spanString(f.Span))
	}
	if f.Count != nil {
		d.line(indent+1, "count")
		d.expr(indent+2, f.Count)
	}
	for _, o := range f.Overrides {
		d.line(indent+1, "override field %d %s %s", o.Slot, o.Name, spanString(o.Span))
		d.expr(indent+2, o.Value)
	}
}

func (d *dumper) method(indent int, kind string, m *Method) {
	native := ""
	if m.Native {
		native = "native "
	}
	d.line(indent, "%s%s %s(%s) %s %s", native, kind, m.Name, d.locals(m.Params()), d.typ(m.Return), spanString(m.Span))
	for _, l := range m.Locals[m.NumParams:] {
		d.line(indent+1, "local %d %s %s %s", l.Slot, l.Name, d.typ(l.Type), spanString(l.Span))
	}
	if m.Body != nil {
		d.stmt(indent+1, m.Body)
	}
}

func (d *dumper) node(indent int, n Node) {
	switch x := n.(type) {
	case Expr:
		d.expr(indent, x)
	case Stmt:
		d.stmt(indent, x)
	}
}

func (d *dumper) stmt(indent int, s Stmt) {
	if s == nil {
		return
	}
	sp := spanString(s.Pos())
	switch n := s.(type) {
	case *Block:
		d.line(indent, "block %s", sp)
		for _, c := range n.Stmts {
			d.stmt(indent+1, c)
		}
	case *Let:
		var slots []string
		for _, l := range n.Locals {
			slots = append(slots, fmt.Sprintf("%d %s", l.Slot, l.Name))
		}
		d.line(indent, "let %s %s", strings.Join(slots, ", "), sp)
		d.expr(indent+1, n.Value)
	case *Assign:
		d.line(indent, "assign %s", sp)
		d.expr(indent+1, n.Target)
		d.expr(indent+1, n.Value)
	case *ExprStmt:
		d.line(indent, "expr %s", sp)
		d.expr(indent+1, n.X)
	case *Return:
		d.line(indent, "return %s", sp)
		if n.Value != nil {
			d.expr(indent+1, n.Value)
		}
	case *If:
		d.line(indent, "if %s", sp)
		d.expr(indent+1, n.Cond)
		d.stmt(indent+1, n.Then)
		if n.Else != nil {
			d.line(indent, "else")
			d.stmt(indent+1, n.Else)
		}
	case *For:
		if n.Var != nil {
			d.line(indent, "for local %d %s in %s", n.Var.Slot, n.Var.Name, sp)
		} else {
			d.line(indent, "for %s", sp)
		}
		d.expr(indent+1, n.Cond)
		d.stmt(indent+1, n.Body)
	case *Delay:
		d.line(indent, "delay %s", sp)
		d.expr(indent+1, n.Duration)
	case *Switch:
		d.line(indent, "switch %s", sp)
		d.expr(indent+1, n.X)
		for _, c := range n.Cases {
			d.line(indent+1, "case %s", spanString(c.Span))
			d.expr(indent+2, c.Cond)
			d.stmt(indent+2, c.Body)
		}
		if n.Default != nil {
			d.line(indent+1, "default")
			d.stmt(indent+2, n.Default)
		}
	case *UnsupportedStmt:
		d.line(indent, "unsupported %s %s", n.What, sp)
	default:
		d.line(indent, "%T %s", s, sp)
	}
}

func (d *dumper) expr(indent int, e Expr) {
	if e == nil {
		return
	}
	tail := fmt.Sprintf(": %s %s", d.typ(e.Type()), spanString(e.Pos()))
	switch n := e.(type) {
	case *Const:
		d.line(indent, "const %s %s", n.Value.String(), tail)
	case *EnumConst:
		d.line(indent, "enum %s.%s (%d) %s", d.ref(n.Enum), n.Variant, n.Index, tail)
	case *LocalRef:
		d.line(indent, "local %d %s %s", n.Local.Slot, n.Local.Name, tail)
	case *SelfRef:
		implicit := ""
		if n.Implicit {
			implicit = " (implicit)"
		}
		d.line(indent, "self%s %s", implicit, tail)
	case *FieldRef:
		d.line(indent, "field %d %s %s", n.Slot, n.Name, tail)
		d.expr(indent+1, n.Recv)
	case *Call:
		call := "call"
		if n.Dispatch {
			call = "dispatch"
		}
		d.line(indent, "%s %s %s", call, d.ref(n.Method), tail)
		if n.Recv != nil {
			d.line(indent+1, "on")
			d.expr(indent+2, n.Recv)
		}
		for _, a := range n.Args {
			d.expr(indent+1, a)
		}
	case *Binary:
		d.line(indent, "binary %s %s", n.Op, tail)
		d.expr(indent+1, n.Left)
		d.expr(indent+1, n.Right)
	case *Unary:
		d.line(indent, "unary %s %s", n.Op, tail)
		d.expr(indent+1, n.X)
	case *Range:
		if n.Family != "" {
			d.line(indent, "range int=%t using %s %s", n.Int, n.Family, tail)
		} else {
			d.line(indent, "range int=%t %s", n.Int, tail)
		}
		d.expr(indent+1, n.Low)
		if n.Mode != nil {
			d.expr(indent+1, n.Mode)
		}
		d.expr(indent+1, n.High)
		for _, a := range n.Args {
			d.expr(indent+1, a)
		}
	case *Sample:
		d.line(indent, "sample %s", tail)
		d.expr(indent+1, n.From)
	case *Dist:
		d.line(indent, "dist %s", tail)
		if n.Total != nil {
			d.line(indent+1, "total")
			d.expr(indent+2, n.Total)
		}
		for _, c := range n.Cases {
			d.line(indent+1, "case %s", spanString(c.Span))
			d.expr(indent+2, c.Weight)
			d.expr(indent+2, c.Body)
		}
		if n.Default != nil {
			d.line(indent+1, "default")
			d.expr(indent+2, n.Default)
		}
	case *Tuple:
		d.line(indent, "tuple %s", tail)
		for _, el := range n.Elems {
			d.expr(indent+1, el)
		}
	case *Index:
		d.line(indent, "index %s", tail)
		d.expr(indent+1, n.Recv)
		d.expr(indent+1, n.Key)
	case *Len:
		d.line(indent, "len %s", tail)
		d.expr(indent+1, n.X)
	case *Go:
		if n.Var != nil {
			d.line(indent, "go local %d %s in %s", n.Var.Slot, n.Var.Name, tail)
		} else {
			d.line(indent, "go %s", tail)
		}
		if n.Loop != nil {
			d.line(indent+1, "loop")
			d.expr(indent+2, n.Loop)
		}
		d.node(indent+1, n.Body)
	case *Wait:
		agg := "default"
		if n.Aggregator != nil {
			agg = d.ref(*n.Aggregator)
		}
		d.line(indent, "wait using %s %s", agg, tail)
		for _, f := range n.Futures {
			d.expr(indent+1, f)
		}
		args := append([]*NamedArg(nil), n.Args...)
		sort.Slice(args, func(i, j int) bool { return args[i].Name < args[j].Name })
		for _, a := range args {
			d.line(indent+1, "arg %s", a.Name)
			d.expr(indent+2, a.Value)
		}
	case *UnsupportedExpr:
		d.line(indent, "unsupported %s %s", n.What, tail)
	default:
		d.line(indent, "%T %s", e, tail)
	}
}
