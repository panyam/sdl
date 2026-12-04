package decl

import (
	"strconv"
)

var ZL = Location{}

// ParseLiteralValue converts a LiteralExpr value string to a basic Go type.
func NewNodeInfo(start, end Location) NodeInfo {
	return NodeInfo{StartPos: start, StopPos: end}
}

// Helper to create simple AST nodes for testing
func NewIntLit(val int) *LiteralExpr {
	return &LiteralExpr{Kind: IntLiteral, Text: strconv.Itoa(val)}
}

func NewBoolLit(val bool) *LiteralExpr {
	return &LiteralExpr{Kind: BoolLiteral, Text: strconv.FormatBool(val)}
}

func NewStringLit(val string) *LiteralExpr {
	return &LiteralExpr{Kind: StringLiteral, Text: val}
}

func NewIdent(name string) *IdentifierExpr {
	return NewIdentExpr(name, ZL, ZL)
}

func NewIdentExpr(name string, start, end Location) *IdentifierExpr {
	return &IdentifierExpr{
		ExprBase: ExprBase{NodeInfo: NewNodeInfo(start, end)},
		Value:    name,
	}
}

func NewLetStmt(varName string, value Expr) *LetStmt {
	return &LetStmt{Variables: []*IdentifierExpr{NewIdent(varName)}, Value: value}
}

func NewNewExpr(compDecl *ComponentDecl) *NewExpr {
	return &NewExpr{ComponentDecl: compDecl}
}

func NewBinExpr(left Expr, op string, right Expr) *BinaryExpr {
	return &BinaryExpr{Left: left, Operator: op, Right: right}
}

func NewUnaryExpr(op string, right Expr) *UnaryExpr {
	return &UnaryExpr{Operator: op, Right: right}
}

func NewExprStmt(expr Expr) *ExprStmt {
	return &ExprStmt{Expression: expr}
}

func NewReturnStmt(returnValue Expr) *ReturnStmt {
	// NodeInfo is cleaned
	return &ReturnStmt{ReturnValue: returnValue}
}

func NewBlockStmt(stmts ...Stmt) *BlockStmt {
	return &BlockStmt{Statements: stmts}
}

func NewIfStmt(cond Expr, then *BlockStmt, elseStmt Stmt) *IfStmt { // elseStmt can be nil
	return &IfStmt{Condition: cond, Then: then, Else: elseStmt}
}

func NewSysDecl(name string, body ...SystemDeclBodyItem) *SystemDecl {
	return &SystemDecl{Name: NewIdent(name), Body: body}
}

func NewInstDecl(name, compType string, overrides ...*AssignmentStmt) *InstanceDecl {
	return &InstanceDecl{Name: NewIdent(name), ComponentName: NewIdent(compType), Overrides: overrides}
}

func NewAssignmentStmt(varName string, value Expr) *AssignmentStmt {
	return &AssignmentStmt{Var: NewIdent(varName), Value: value}
}

func NewAssignStmt(varName string, value Expr) *AssignmentStmt {
	return &AssignmentStmt{Var: NewIdent(varName), Value: value}
}

// Helper for ComponentDecl AST
func NewCompDecl(name string, isNative bool, body ...ComponentDeclBodyItem) *ComponentDecl {
	return &ComponentDecl{Name: NewIdent(name), IsNative: isNative, Body: body}
}

// Helper for UsesDecl AST
func NewUsesDecl(varName, compType string) *UsesDecl {
	// Note: AST doesn't have overrides here, matches current struct
	return &UsesDecl{Name: NewIdent(varName), ComponentName: NewIdent(compType)}
}

// Helper function to create a MethodDecl AST node for testing
func NewMethodDecl(name string, params []*ParamDecl, returnType *TypeDecl, body *BlockStmt) *MethodDecl {
	if params == nil {
		params = []*ParamDecl{}
	}
	return &MethodDecl{
		Name:       NewIdent(name),
		Parameters: params,
		ReturnType: returnType, // Can be nil
		Body:       body,
	}
}

func NewTypeDecl(name string, args []*TypeDecl) *TypeDecl {
	// NodeInfo is cleaned
	return &TypeDecl{Name: name, Args: args}
}

// Helper for ParamDecl AST
func NewParamDecl(name string, typeName *TypeDecl, defaultValue Expr) *ParamDecl {
	// NodeInfo is cleaned
	return &ParamDecl{Name: NewIdent(name), TypeDecl: typeName, DefaultValue: defaultValue}
}

func NewMemberAccessExpr(receiver Expr, memberName string) *MemberAccessExpr {
	return &MemberAccessExpr{
		Receiver: receiver,
		Member:   NewIdent(memberName),
	}
}

func NewCallExpr(fn Expr, args ...Expr) *CallExpr {
	// NodeInfo is cleaned by cleanNodeInfo
	return &CallExpr{Function: fn, ArgList: args}
}

func NewNamedCallExpr(fn Expr, args map[string]Expr) *CallExpr {
	// NodeInfo is cleaned by cleanNodeInfo
	return &CallExpr{Function: fn, IsNamed: true, ArgMap: args}
}

func NewDistributeExpr(total Expr, defaultCase Expr, cases ...*CaseExpr) *DistributeExpr {
	return &DistributeExpr{TotalProb: total, Cases: cases, Default: defaultCase}
}

func NewGoExpr(stmt Stmt, expr Expr) *GoExpr {
	return &GoExpr{Stmt: stmt, Expr: expr}
}

func NewDelayStmt(duration Expr) *DelayStmt {
	return &DelayStmt{Duration: duration}
}

func NewWaitExpr(idents ...*IdentifierExpr) *WaitExpr {
	return &WaitExpr{FutureNames: idents}
}
