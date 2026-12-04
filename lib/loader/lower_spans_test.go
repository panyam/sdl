package loader

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/ir"
)

// spanChecker checks that each span sits inside its file, that its line and
// column agree with its byte offset, and that the source there starts with
// the token the node came from.
type spanChecker struct {
	t       *testing.T
	example string
	src     []byte
	checked int
}

func (c *spanChecker) check(what string, s ir.Span, lead string) {
	c.t.Helper()
	c.checked++
	src := c.src
	if s.Start.Offset < 0 || s.End.Offset > len(src) || s.End.Offset <= s.Start.Offset {
		c.t.Errorf("%s: %s: bad span %v in a %d-byte file", c.example, what, s, len(src))
		return
	}
	line, col := 1, 1
	for _, b := range src[:s.Start.Offset] {
		if b == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	if line != s.Start.Line || col != s.Start.Col {
		c.t.Errorf("%s: %s: span says %d:%d, offset %d is at %d:%d", c.example, what, s.Start.Line, s.Start.Col, s.Start.Offset, line, col)
	}
	text := string(src[s.Start.Offset:s.End.Offset])
	if lead == "" {
		if text[0] == ' ' || text[0] == '\n' || text[0] == '\t' {
			c.t.Errorf("%s: %s: span starts with whitespace: %q", c.example, what, firstLine(text))
		}
		return
	}
	if !strings.HasPrefix(text, lead) {
		c.t.Errorf("%s: %s: span text %q doesn't start with %q", c.example, what, firstLine(text), lead)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// lead is the source text an expression starts with.
func lead(e ir.Expr) string {
	switch x := e.(type) {
	case *ir.EnumConst:
		return x.Enum.Name
	case *ir.LocalRef:
		return x.Local.Name
	case *ir.SelfRef:
		if x.Implicit {
			return ""
		}
		return "self"
	case *ir.FieldRef:
		if s, ok := x.Recv.(*ir.SelfRef); ok && s.Implicit {
			return x.Name
		}
		return lead(x.Recv)
	case *ir.Call:
		name := x.Method.Name[strings.LastIndexByte(x.Method.Name, '.')+1:]
		if x.Recv == nil {
			return name
		}
		if s, ok := x.Recv.(*ir.SelfRef); ok && s.Implicit {
			return name
		}
		return lead(x.Recv)
	case *ir.Binary:
		return lead(x.Left)
	case *ir.Unary:
		return x.Op
	case *ir.Sample:
		return "sample"
	case *ir.Dist:
		return "dist"
	case *ir.Tuple:
		return "("
	case *ir.Index:
		return lead(x.Recv)
	case *ir.Go:
		return "go"
	case *ir.Wait:
		return "wait"
	}
	return ""
}

func (c *spanChecker) expr(e ir.Expr) {
	if e == nil {
		return
	}
	c.check(fmt.Sprintf("%T", e), e.Pos(), lead(e))
	switch x := e.(type) {
	case *ir.FieldRef:
		c.expr(x.Recv)
	case *ir.Call:
		c.expr(x.Recv)
		for _, a := range x.Args {
			c.expr(a)
		}
	case *ir.Binary:
		c.expr(x.Left)
		c.expr(x.Right)
	case *ir.Unary:
		c.expr(x.X)
	case *ir.Sample:
		c.expr(x.From)
	case *ir.Dist:
		c.expr(x.Total)
		for _, dc := range x.Cases {
			c.check("dist case", dc.Span, lead(dc.Weight))
			c.expr(dc.Weight)
			c.expr(dc.Body)
		}
		c.expr(x.Default)
	case *ir.Tuple:
		for _, el := range x.Elems {
			c.expr(el)
		}
	case *ir.Index:
		c.expr(x.Recv)
		c.expr(x.Key)
	case *ir.Go:
		c.expr(x.Loop)
		switch b := x.Body.(type) {
		case ir.Expr:
			c.expr(b)
		case ir.Stmt:
			c.stmt(b)
		}
	case *ir.Wait:
		for _, f := range x.Futures {
			c.expr(f)
		}
		for _, a := range x.Args {
			c.expr(a.Value)
		}
	}
}

func (c *spanChecker) stmt(s ir.Stmt) {
	if s == nil {
		return
	}
	switch x := s.(type) {
	case *ir.Block:
		c.check("block", x.Span, "{")
		for _, st := range x.Stmts {
			c.stmt(st)
		}
	case *ir.Let:
		c.check("let", x.Span, "let")
		for _, l := range x.Locals {
			c.check("let local", l.Span, l.Name)
		}
		c.expr(x.Value)
	case *ir.Assign:
		c.check("assign", x.Span, "")
		c.expr(x.Target)
		c.expr(x.Value)
	case *ir.ExprStmt:
		c.check("expr stmt", x.Span, lead(x.X))
		c.expr(x.X)
	case *ir.Return:
		c.check("return", x.Span, "return")
		c.expr(x.Value)
	case *ir.If:
		c.check("if", x.Span, "if")
		c.expr(x.Cond)
		c.stmt(x.Then)
		c.stmt(x.Else)
	case *ir.For:
		c.check("for", x.Span, "for")
		c.expr(x.Cond)
		c.stmt(x.Body)
	case *ir.Delay:
		c.check("delay", x.Span, "delay")
		c.expr(x.Duration)
	case *ir.Switch:
		c.check("switch", x.Span, "switch")
		c.expr(x.X)
		for _, sc := range x.Cases {
			c.check("switch case", sc.Span, lead(sc.Cond))
			c.expr(sc.Cond)
			c.stmt(sc.Body)
		}
		c.stmt(x.Default)
	default:
		c.check(fmt.Sprintf("%T", s), s.Pos(), "")
	}
}

func (c *spanChecker) method(m *ir.Method) {
	c.check("method "+m.Name, m.Span, m.Name)
	for _, l := range m.Params() {
		c.check("param "+l.Name, l.Span, l.Name)
	}
	if m.Body != nil {
		c.stmt(m.Body)
	}
}

func (c *spanChecker) module(p *ir.Module) {
	for _, e := range p.Enums {
		c.check("enum "+e.Name, e.Span, "enum")
	}
	for _, a := range p.Aggregators {
		c.check("aggregator "+a.Name, a.Span, "")
	}
	for _, m := range p.Funcs {
		c.method(m)
	}
	for _, comp := range p.Components {
		c.check("component "+comp.Name, comp.Span, "")
		for _, f := range comp.Fields {
			kw := "param"
			if f.Kind == ir.FieldUses {
				kw = "uses"
			}
			c.check("field "+f.Name, f.Span, kw)
			c.expr(f.Default)
			for _, o := range f.Overrides {
				c.check("override "+o.Name, o.Span, o.Name)
				c.expr(o.Value)
			}
		}
		for _, m := range comp.Methods {
			c.method(m)
		}
	}
	for _, s := range p.Systems {
		c.check("system "+s.Name, s.Span, "system")
		for _, sp := range s.Params {
			c.check("system param "+sp.Name, sp.Span, sp.Name)
		}
		for _, g := range s.Generators {
			c.check("generator "+g.Name, g.Span, "generator")
		}
		for _, m := range s.Metrics {
			c.check("metric "+m.Name, m.Span, "metric")
		}
	}
}

// TestLowerSpans checks every node's span against the source of the module
// it came from.
func TestLowerSpans(t *testing.T) {
	seen := map[string]bool{}
	for _, file := range exampleSystems(t) {
		for _, m := range lowerModules(t, file) {
			if seen[m.Path] {
				continue
			}
			seen[m.Path] = true
			src, err := readSource(m.Path)
			if err != nil {
				t.Fatalf("reading %s: %v", m.Path, err)
			}
			c := &spanChecker{t: t, example: relPath(m.Path), src: src}
			c.module(m)
			if c.checked == 0 {
				t.Errorf("%s: no spans checked", relPath(m.Path))
			}
		}
	}
}

// readSource reads a lowered file, including the embedded @stdlib and
// @patterns files.
func readSource(path string) ([]byte, error) {
	if strings.HasPrefix(path, "@stdlib/") {
		return os.ReadFile("../stdlib/" + strings.TrimPrefix(path, "@stdlib/"))
	}
	if strings.HasPrefix(path, "@patterns/") {
		return os.ReadFile("../patterns/" + strings.TrimPrefix(path, "@patterns/"))
	}
	return os.ReadFile(path)
}
