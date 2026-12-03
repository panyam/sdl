package loader

import (
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

type Env[T any] = value.Env[T]
type NodeInfo = decl.NodeInfo
type LiteralExpr = decl.LiteralExpr
type IdentifierExpr = decl.IdentifierExpr
type Location = decl.Location
type Expr = decl.Expr
type ExprBase = decl.ExprBase
type Stmt = decl.Stmt
type LetStmt = decl.LetStmt
type SetStmt = decl.SetStmt
type ForStmt = decl.ForStmt
type ReturnStmt = decl.ReturnStmt
type ExprStmt = decl.ExprStmt
type DelayStmt = decl.DelayStmt
type TypeDecl = decl.TypeDecl
type ParamDecl = decl.ParamDecl
type ComponentDecl = decl.ComponentDecl
type AggregatorDecl = decl.AggregatorDecl
type SystemDecl = decl.SystemDecl
type EnumDecl = decl.EnumDecl
type Value = value.Value

type Node = decl.Node
type FileDecl = decl.FileDecl

type Type = value.Type
type UsesDecl = decl.UsesDecl
type MethodDecl = decl.MethodDecl
type InstanceDecl = decl.InstanceDecl
type AnalyzeDecl = decl.AnalyzeDecl
type ExpectationsDecl = decl.ExpectationsDecl
type ExpectStmt = decl.ExpectStmt
type BlockStmt = decl.BlockStmt
type IfStmt = decl.IfStmt
type DistributeExpr = decl.DistributeExpr
type CaseExpr = decl.CaseExpr
type CaseStmt = decl.CaseStmt
type SwitchStmt = decl.SwitchStmt
type GoExpr = decl.GoExpr
type WaitExpr = decl.WaitExpr
type AssignmentStmt = decl.AssignmentStmt
type OptionsDecl = decl.OptionsDecl
type ImportDecl = decl.ImportDecl
type GeneratorSpec = decl.GeneratorSpec
type MetricSpec = decl.MetricSpec

var SplitMemberAccessTarget = decl.SplitMemberAccessTarget

// Slices for lists
type ComponentDeclBodyItem = decl.ComponentDeclBodyItem
type SystemDeclBodyItem = decl.SystemDeclBodyItem

type BinaryExpr = decl.BinaryExpr
type UnaryExpr = decl.UnaryExpr
type MemberAccessExpr = decl.MemberAccessExpr
type CallExpr = decl.CallExpr
type TupleExpr = decl.TupleExpr
type SampleExpr = decl.SampleExpr
type IndexExpr = decl.IndexExpr

var BoolType = value.BoolType
var StrType = value.StrType
var EnumType = decl.EnumType
var IntType = value.IntType
var NilType = value.NilType
var FloatType = value.FloatType
var ListType = value.ListType
var TupleType = value.TupleType
var OutcomesType = value.OutcomesType
var ComponentType = decl.ComponentType
var AggregatorType = decl.AggregatorType
var MethodType = decl.MethodType
var RefType = decl.RefType
var UnionType = value.UnionType
var FutureType = value.FutureType

var BoolValue = value.BoolValue
var StringValue = value.StringValue
var IntValue = value.IntValue
var FloatValue = value.FloatValue
