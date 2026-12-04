package ir

import (
	"fmt"
	"sort"
	"strings"

	"github.com/panyam/sdl/lib/value"
)

// Dump prints p as indented text, one node per line, with slots, types and
// spans. The format is stable, so tests compare it with checked-in snapshots.
func Dump(p *Program) string {
	d := &dumper{}
	for _, f := range p.Files {
		d.line(0, "file %d %s", f.ID, f.Path)
	}
	for _, e := range p.Enums {
		d.line(0, "enum %s {%s} %s", e.Name, strings.Join(e.Variants, ", "), spanString(e.Span))
	}
	for _, a := range p.Aggregators {
		d.line(0, "aggregator %s(%s) %s %s", a.Name, localsString(a.Params), TypeName(a.Return), spanString(a.Span))
	}
	for _, m := range p.Funcs {
		d.method(0, "func", m)
	}
	for _, c := range p.Components {
		kind := "component"
		if c.Native {
			kind = "native component"
		}
		d.line(0, "%s %s %s", kind, c.Name, spanString(c.Span))
		for _, f := range c.Fields {
			d.field(1, f)
		}
		for _, m := range c.Methods {
			d.method(1, "method", m)
		}
	}
	for _, s := range p.Systems {
		d.line(0, "system %s %s", s.Name, spanString(s.Span))
		for _, sp := range s.Params {
			d.line(1, "param %d %s %s %s", sp.Slot, sp.Name, sp.Component.Name, spanString(sp.Span))
		}
		for _, g := range s.Generators {
			d.line(1, "generator %q %s rate=%g/%gs duration=%gs %s", g.Name, targetString(g.Target), g.Rate, g.RateInterval, g.Duration, spanString(g.Span))
		}
		for _, m := range s.Metrics {
			d.line(1, "metric %q %s %s %s window=%gs %s", m.Name, targetString(m.Target), m.MetricType, m.Aggregation, m.Window, spanString(m.Span))
		}
	}
	return d.b.String()
}

// TypeName prints a type briefly: enums and components by name, and `?` for a
// missing type.
func TypeName(t *value.Type) string {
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
		if e, ok := t.Info.(*Enum); ok {
			return "enum " + e.Name
		}
	case value.TypeTagComponent:
		if c, ok := t.Info.(*Component); ok {
			return c.Name
		}
	case value.TypeTagMethod:
		if m, ok := t.Info.(*MethodTypeInfo); ok {
			switch {
			case m.Method != nil:
				return "method " + methodName(m.Method)
			case m.Aggregator != nil:
				return "aggregator " + m.Aggregator.Name
			}
		}
		return "method"
	case value.TypeTagRef:
		if r, ok := t.Info.(*RefTypeInfo); ok && r.Component != nil {
			return fmt.Sprintf("ref %s.%s", r.Component.Name, TypeName(r.ParamType))
		}
	case value.TypeTagTuple, value.TypeTagUnion:
		sep := ", "
		if t.Tag == value.TypeTagUnion {
			sep = " | "
		}
		var parts []string
		for _, el := range t.Info.([]*value.Type) {
			parts = append(parts, TypeName(el))
		}
		return "(" + strings.Join(parts, sep) + ")"
	case value.TypeTagList:
		return "List[" + TypeName(t.Info.(*value.Type)) + "]"
	case value.TypeTagOutcomes:
		return "Outcomes[" + TypeName(t.Info.(*value.Type)) + "]"
	case value.TypeTagExpr:
		return "Expr[" + TypeName(t.Info.(*value.Type)) + "]"
	case value.TypeTagFuture:
		info := t.Info.(*value.FutureTypeInfo)
		if info.IsBatch {
			return "Future[" + TypeName(info.ResultType) + " x " + TypeName(info.LoopType) + "]"
		}
		return "Future[" + TypeName(info.ResultType) + "]"
	}
	return t.String()
}

type dumper struct {
	b strings.Builder
}

func (d *dumper) line(indent int, format string, args ...any) {
	d.b.WriteString(strings.Repeat("  ", indent))
	fmt.Fprintf(&d.b, format, args...)
	d.b.WriteString("\n")
}

func spanString(s Span) string {
	return fmt.Sprintf("@%d:%d:%d-%d:%d", s.File, s.Start.Line, s.Start.Col, s.End.Line, s.End.Col)
}

func methodName(m *Method) string {
	if m.Component != nil {
		return m.Component.Name + "." + m.Name
	}
	return m.Name
}

func localsString(ls []*Local) string {
	var parts []string
	for _, l := range ls {
		parts = append(parts, fmt.Sprintf("%d %s %s", l.Slot, l.Name, TypeName(l.Type)))
	}
	return strings.Join(parts, ", ")
}

func targetString(t *Target) string {
	parts := []string{fmt.Sprintf("param %d %s", t.Param.Slot, t.Param.Name)}
	for _, f := range t.Path {
		parts = append(parts, fmt.Sprintf("field %d %s", f.Slot, f.Name))
	}
	if t.Method != nil {
		parts = append(parts, "method "+methodName(t.Method))
	}
	return strings.Join(parts, " / ")
}

func (d *dumper) field(indent int, f *Field) {
	if f.Kind == FieldParam {
		d.line(indent, "field %d %s param %s %s", f.Slot, f.Name, TypeName(f.Type), spanString(f.Span))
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
	d.line(indent, "field %d %s uses %s %s %s", f.Slot, f.Name, f.Component.Name, how, spanString(f.Span))
	for _, o := range f.Overrides {
		if o.Field != nil {
			d.line(indent+1, "override field %d %s %s", o.Field.Slot, o.Field.Name, spanString(o.Span))
		} else {
			d.line(indent+1, "override undeclared %s %s", o.Name, spanString(o.Span))
		}
		d.expr(indent+2, o.Value)
	}
}

func (d *dumper) method(indent int, kind string, m *Method) {
	native := ""
	if m.Native {
		native = "native "
	}
	d.line(indent, "%s%s %s(%s) %s %s", native, kind, m.Name, localsString(m.Params()), TypeName(m.Return), spanString(m.Span))
	for _, l := range m.Locals[m.NumParams:] {
		d.line(indent+1, "local %d %s %s %s", l.Slot, l.Name, TypeName(l.Type), spanString(l.Span))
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
		d.line(indent, "for %s", sp)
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
	tail := fmt.Sprintf(": %s %s", TypeName(e.Type()), spanString(e.Pos()))
	switch n := e.(type) {
	case *Const:
		d.line(indent, "const %s %s", n.Value.String(), tail)
	case *EnumConst:
		d.line(indent, "enum %s.%s (%d) %s", n.Enum.Name, n.Enum.Variants[n.Index], n.Index, tail)
	case *LocalRef:
		d.line(indent, "local %d %s %s", n.Local.Slot, n.Local.Name, tail)
	case *SelfRef:
		implicit := ""
		if n.Implicit {
			implicit = " (implicit)"
		}
		d.line(indent, "self%s %s", implicit, tail)
	case *FieldRef:
		d.line(indent, "field %d %s %s", n.Field.Slot, n.Field.Name, tail)
		d.expr(indent+1, n.Recv)
	case *Call:
		d.line(indent, "call %s %s", methodName(n.Method), tail)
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
	case *Go:
		d.line(indent, "go %s", tail)
		if n.Loop != nil {
			d.line(indent+1, "loop")
			d.expr(indent+2, n.Loop)
		}
		d.node(indent+1, n.Body)
	case *Wait:
		agg := "default"
		if n.Aggregator != nil {
			agg = n.Aggregator.Name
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
