package decl

import (
	"fmt"
	"strconv"
	"strings"

	gfn "github.com/panyam/goutils/fn"
)

// Expr represents an expression node (evaluates to a value/state).
type Expr interface {
	Stmt
	exprNode() // Marker method for expressions
	PrettyPrint(cp CodePrinter)
}

type ExprBase struct {
	NodeInfo
}

func (me *ExprBase) stmtNode() {}
func (me *ExprBase) exprNode() {}

// LazyExpr is a thunk/holder of another expression that is evaluated when needed.
// It is usually reference and is shared
type LazyExpr struct {
	ExprBase
	TargetExpr Expr
	Evaluated  bool
}

// --- Expressions ---
// TupleExpr represents `left operator right`
type TupleExpr struct {
	ExprBase
	Children []Expr
}

func (b *TupleExpr) String() string {
	// Basic, doesn't handle precedence for parentheses
	return fmt.Sprintf("(%s)", strings.Join(gfn.Map(b.Children, func(e Expr) string { return e.String() }), ", "))
}
func (e *TupleExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// --- Expressions ---
// BinaryExpr represents `left operator right`
type BinaryExpr struct {
	ExprBase
	Left     Expr
	Operator string // "||", "&&", "==", "!=", "<", "<=", ">", ">=", "+", "-", "*", "/", "%"
	Right    Expr
}

func (b *BinaryExpr) String() string {
	leftStr := "nil"
	if b.Left != nil {
		leftStr = b.Left.String()
	}
	rightStr := "nil"
	if b.Right != nil {
		rightStr = b.Right.String()
	}
	return fmt.Sprintf("(%s %s %s)", leftStr, b.Operator, rightStr)
}
func (e *BinaryExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// An expression to create an instance of a component
// InstanceDecls are compiled down to a combination of NewExpr and SetExpr expression types
type NewExpr struct {
	ExprBase
	ComponentDecl *ComponentDecl
}

func (n *NewExpr) String() string { return fmt.Sprintf("(new %s)", n.ComponentDecl.Name.Value) }
func (n *NewExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(n.String())
}

// UnaryExpr represents `operator operand`
type UnaryExpr struct {
	ExprBase
	Operator string // "!", "-"
	Right    Expr
}

func (u *UnaryExpr) String() string { return fmt.Sprintf("(%s %s)", u.Operator, u.Right) }
func (e *UnaryExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// LiteralKind says what kind of literal a LiteralExpr is.
type LiteralKind int

const (
	IntLiteral LiteralKind = iota
	FloatLiteral
	BoolLiteral
	StringLiteral
	DurationLiteral
)

// LiteralExpr is a literal as the source wrote it (#131). Text is the
// digits of a number, "true" or "false", or a string's content without its
// quotes. A duration's Text is its number and Unit its unit, such as "ms".
// The loader turns a literal into a value (loader.LiteralValue).
type LiteralExpr struct {
	ExprBase
	Kind LiteralKind
	Text string
	Unit string
}

func (l *LiteralExpr) Equals(another *LiteralExpr) bool {
	return l.Kind == another.Kind && l.Text == another.Text && l.Unit == another.Unit
}

func (l *LiteralExpr) String() string {
	switch l.Kind {
	case StringLiteral:
		return strconv.Quote(l.Text)
	case DurationLiteral:
		return l.Text + l.Unit
	}
	return l.Text
}
func (l *LiteralExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(l.String())
}

// IdentifierExpr represents variable or function names
type IdentifierExpr struct {
	ExprBase
	Value string
}

func (i *IdentifierExpr) Equals(another *IdentifierExpr) bool {
	return i.Value == another.Value
}

func (i *IdentifierExpr) systemBodyItemNode() {} // Allow bare identifier? Maybe not needed.
func (i *IdentifierExpr) String() string      { return i.Value }
func (e *IdentifierExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// IndexExpr represents `receiver[key]`
type IndexExpr struct {
	ExprBase
	Receiver Expr // The object/instance being accessed
	Key      Expr
}

func (m *IndexExpr) String() string { return fmt.Sprintf("%s[%s]", m.Receiver, m.Key) }
func (e *IndexExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// MemberAccessExpr represents `receiver.member` (accessing parameters/fields)
type MemberAccessExpr struct {
	ExprBase
	Receiver Expr // The object/instance being accessed
	Member   *IdentifierExpr
}

func (m *MemberAccessExpr) String() string { return fmt.Sprintf("%s.%s", m.Receiver, m.Member) }
func (e *MemberAccessExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// CallExpr represents `function(arg1, arg2, ...)` (user funcs, component methods, built-ins)
type CallExpr struct {
	ExprBase
	Function Expr            // Typically IdentifierExpr or MemberAccessExpr
	IsNamed  bool            // whehter it is a named or unnamed call expression
	ArgList  []Expr          // Argument expressions
	ArgMap   map[string]Expr // Argument expressions
}

func (c *CallExpr) NumArgs() int {
	if c.IsNamed {
		return len(c.ArgMap)
	} else {
		return len(c.ArgList)
	}
}

func (c *CallExpr) String() string {
	argsStr := []string{}
	if c.IsNamed {
		for argname, arg := range c.ArgMap {
			argsStr = append(argsStr, fmt.Sprintf("%s=%s", argname, arg))
		}
	} else {
		for _, arg := range c.ArgList {
			argsStr = append(argsStr, arg.String())
		}
	}
	return fmt.Sprintf("%s(%s)", c.Function, strings.Join(argsStr, ", "))
}
func (e *CallExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// DistributeExpr represents the probabilistic choice expression/statement
type DistributeExpr struct {
	ExprBase
	TotalProb Expr // Optional total probability expression
	Cases     []*CaseExpr
	Default   Expr // default can only exist if TotalProb is given
}

func (d *DistributeExpr) stmtNode() {} // Can be statement
func (d *DistributeExpr) String() string {
	out := "dist {"
	for _, cse := range d.Cases {
		out += "\n" + cse.String()
	}
	if d.Default != nil {
		out += "\n" + d.Default.String()
	}
	return out
}
func (e *DistributeExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// SampleExpr represents `delay durationExpr;`
type SampleExpr struct {
	ExprBase
	FromExpr Expr // Must evaluate to Outcome[X]
}

func (d *SampleExpr) stmtNode()      {}
func (d *SampleExpr) String() string { return fmt.Sprintf("sample %s;", d.FromExpr) }
func (e *SampleExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// RangeExpr is `low .. high` or `low .. mode .. high`: a sampled value that
// draws uniformly between the bounds, or from a triangle peaking at Mode when
// Mode is set (#201). `low .. high using name(args)` sets Family, and draws
// from the named family cut off at the bounds (#202). The parser also accepts
// Family on the three-part form so inference can reject it with a clear error.
type RangeExpr struct {
	ExprBase
	Low    Expr
	Mode   Expr // nil for the two-part form
	High   Expr
	Family *CallExpr // nil without `using`
}

func (r *RangeExpr) String() string {
	out := fmt.Sprintf("%s .. %s", r.Low, r.High)
	if r.Mode != nil {
		out = fmt.Sprintf("%s .. %s .. %s", r.Low, r.Mode, r.High)
	}
	if r.Family != nil {
		out += " using " + r.Family.String()
	}
	return out
}
func (r *RangeExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(r.String())
}

// CaseExpr represents a single case within a SwitchStmt
type CaseExpr struct {
	ExprBase
	Condition Expr
	Body      Expr
}

func (c *CaseExpr) String() string { return fmt.Sprintf("case %s => %s", c.Condition, c.Body) }
func (e *CaseExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// GoExpr represents `go { stmt }`
type GoExpr struct {
	ExprBase
	// Can call a async/parallel on a statement or an expression
	LoopExpr Expr // if a loop is proivded then it is a batch async call
	// Var, when set, makes this `gobatch Var in LoopExpr`: one call for each
	// item of the list LoopExpr gives (#224).
	Var  *IdentifierExpr
	Stmt Stmt
	Expr Expr
}

func (p *GoExpr) String() string { return "go { ... }" }
func (e *GoExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(e.String())
}

// WaitExpr represents `delay durationExpr;`
type WaitExpr struct {
	ExprBase
	FutureNames []*IdentifierExpr // Must evaluate to Duration outcome
	// AggregatorName names the aggregator after `using`: an identifier, or
	// a qualified name (a MemberAccessExpr) that inference rejects until
	// SDL has namespaces.
	AggregatorName   Expr
	AggregatorArgs   []Expr          // positional, as in `using WaitAll(HttpStatusCode.Ok)`
	AggregatorParams map[string]Expr // named
}

func (d *WaitExpr) String() string {
	return fmt.Sprintf("wait %s;", strings.Join(gfn.Map(d.FutureNames, func(i *IdentifierExpr) string { return i.Value }), ", "))
}

func (w *WaitExpr) PrettyPrint(cp CodePrinter) {
	cp.Print(w.String())
}
