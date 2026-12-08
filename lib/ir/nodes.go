package ir

import "github.com/panyam/sdl/lib/value"

// Node is any expression or statement in a method body or initializer.
type Node interface {
	Pos() Span
}

// Expr is an expression. Type is the type inference gave it. It is nil only
// where inference gave none, which the lowering snapshots show as `?`.
type Expr interface {
	Node
	Type() *value.Type
	exprNode()
}

// Stmt is a statement.
type Stmt interface {
	Node
	stmtNode()
}

// ExprBase carries the span and type every expression has.
type ExprBase struct {
	Span Span
	T    *value.Type
}

func (e *ExprBase) Pos() Span         { return e.Span }
func (e *ExprBase) Type() *value.Type { return e.T }
func (e *ExprBase) exprNode()         {}

// StmtBase carries the span every statement has.
type StmtBase struct {
	Span Span
}

func (s *StmtBase) Pos() Span { return s.Span }
func (s *StmtBase) stmtNode() {}

// --- Expressions ---

// Const is a literal value.
type Const struct {
	ExprBase
	Value value.Value
}

// EnumConst is an enum variant: Index into the enum's variants, named
// Variant.
type EnumConst struct {
	ExprBase
	Enum    Ref
	Index   int
	Variant string
}

// LocalRef reads a method's local slot.
type LocalRef struct {
	ExprBase
	Local *Local
}

// SelfRef is the component instance a method or initializer runs on.
// Implicit marks one the source didn't write: a bare field name or method
// call, which lowers the same as `self.name`.
type SelfRef struct {
	ExprBase
	Component Ref
	Implicit  bool
}

// FieldRef reads field Slot, named Name, of the instance of Component that
// Recv evaluates to. Component may be in another module, and Slot comes from
// its interface. A bare field name in a method lowers to a FieldRef on
// SelfRef, the same as `self.name`.
type FieldRef struct {
	ExprBase
	Recv      Expr
	Component Ref
	Slot      int
	Name      string
}

// Call calls Method: "Component.Method" on the instance Recv evaluates to,
// or a file-level function when Recv is nil. Dispatch is set when Recv's
// type is an interface or a native, which any component with its methods can
// fill: the engine then runs the method of that name on the instance's own
// component, and Method only names the declared one (#188).
type Call struct {
	ExprBase
	Recv     Expr
	Method   Ref
	Args     []Expr
	Dispatch bool
}

// Binary is a binary operator, such as "+", "==" or "and".
type Binary struct {
	ExprBase
	Op          string
	Left, Right Expr
}

// Unary is a unary operator, such as "not" or "-".
type Unary struct {
	ExprBase
	Op string
	X  Expr
}

// Range builds a range value from `Low .. High`, or `Low .. Mode .. High`
// when Mode is set. Int is set when every bound is an Int (#201). Family names
// an entry of core.Families and Args are its arguments, for `Low .. High using
// Family(Args...)` (#202).
type Range struct {
	ExprBase
	Low, Mode, High Expr
	Int             bool
	Family          string
	Args            []Expr
}

// Sample draws one value from the outcomes or range From evaluates to. A
// bucket that holds a range is drawn from too (#201).
type Sample struct {
	ExprBase
	From Expr
}

// Dist builds an outcomes value: each case's Body with its Weight. Total, if
// set, is the total weight, and Default takes whatever weight the cases leave.
type Dist struct {
	ExprBase
	Total   Expr
	Cases   []*DistCase
	Default Expr
}

// DistCase is one weighted case of a Dist.
type DistCase struct {
	Span   Span
	Weight Expr
	Body   Expr
}

// Tuple builds a tuple from Elems.
type Tuple struct {
	ExprBase
	Elems []Expr
}

// Index reads Key from Recv.
type Index struct {
	ExprBase
	Recv, Key Expr
}

// Go starts Body as a future. Loop, if set, makes it a batch of that many
// runs. Body is an Expr or a Stmt.
type Go struct {
	ExprBase
	Loop Expr
	Body Node
	// Var, when set, makes this `gobatch Var in xs`: Loop is Len{xs}, and
	// each call binds Var to an item of xs (#224).
	Var *Local
}

// Len is the number of items in the List X gives.
type Len struct {
	ExprBase
	X Expr
}

// Wait waits on Futures and combines them with Aggregator, or with the default
// when Aggregator is nil. Args are the aggregator's arguments: positional ones
// first, in order and without a Name, then named ones sorted by name.
type Wait struct {
	ExprBase
	Futures    []Expr
	Aggregator *Ref
	Args       []*NamedArg
}

// NamedArg is a named argument.
type NamedArg struct {
	Name  string
	Value Expr
}

// UnsupportedExpr stands for an expression the lowering doesn't handle yet.
// What names the AST node.
type UnsupportedExpr struct {
	ExprBase
	What string
}

// --- Statements ---

// Block runs Stmts in order.
type Block struct {
	StmtBase
	Stmts []Stmt
}

// Let evaluates Value and binds it to Locals. More than one local unpacks a
// tuple.
type Let struct {
	StmtBase
	Locals []*Local
	Value  Expr
}

// Assign evaluates Value and stores it in Target, a LocalRef or a FieldRef.
type Assign struct {
	StmtBase
	Target Expr
	Value  Expr
}

// ExprStmt evaluates X for its effect.
type ExprStmt struct {
	StmtBase
	X Expr
}

// Return returns Value, or nothing when Value is nil.
type Return struct {
	StmtBase
	Value Expr
}

// If runs Then when Cond is true, else Else when it is set. Else is a Block or
// another If.
type If struct {
	StmtBase
	Cond Expr
	Then *Block
	Else Stmt
}

// For runs Body while Cond holds. An int Cond runs Body that many times.
type For struct {
	StmtBase
	Cond Expr
	Body Stmt
	// Var, when set, makes this `for Var in xs`: Cond is Len{xs}, and each
	// pass binds Var to an item of xs (#224).
	Var *Local
}

// Delay advances simulated time by Duration.
type Delay struct {
	StmtBase
	Duration Expr
}

// Switch runs the first case whose Cond matches X, else Default.
type Switch struct {
	StmtBase
	X       Expr
	Cases   []*SwitchCase
	Default Stmt
}

// SwitchCase is one case of a Switch.
type SwitchCase struct {
	Span Span
	Cond Expr
	Body Stmt
}

// UnsupportedStmt stands for a statement the lowering doesn't handle yet.
// What names the AST node.
type UnsupportedStmt struct {
	StmtBase
	What string
}
