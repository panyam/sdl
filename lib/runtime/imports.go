package runtime

import (
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/loader"
	"github.com/panyam/sdl/lib/value"
)

type Duration = float64
type NodeInfo = decl.NodeInfo
type LiteralExpr = decl.LiteralExpr
type IdentifierExpr = decl.IdentifierExpr
type Location = decl.Location
type Expr = decl.Expr
type Env[T any] = value.Env[T]
type ExprBase = decl.ExprBase
type Stmt = decl.Stmt
type LetStmt = decl.LetStmt
type SetStmt = decl.SetStmt
type ForStmt = decl.ForStmt
type ReturnStmt = decl.ReturnStmt
type ExprStmt = decl.ExprStmt
type TypeDecl = decl.TypeDecl
type ParamDecl = decl.ParamDecl
type ComponentDecl = decl.ComponentDecl
type SystemDecl = decl.SystemDecl
type EnumDecl = decl.EnumDecl
type Value = value.Value
type FutureValue = value.FutureValue
type ThunkValue = value.ThunkValue
type MethodValue = value.MethodValue
type RefValue = value.RefValue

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

// Slices for lists
type ComponentDeclBodyItem = decl.ComponentDeclBodyItem
type SystemDeclBodyItem = decl.SystemDeclBodyItem

type BinaryExpr = decl.BinaryExpr
type UnaryExpr = decl.UnaryExpr
type MemberAccessExpr = decl.MemberAccessExpr
type CallExpr = decl.CallExpr
type TupleExpr = decl.TupleExpr
type SampleExpr = decl.SampleExpr

var NewValue = value.NewValue
var BoolType = value.BoolType
var StrType = value.StrType
var IntType = value.IntType
var FloatType = value.FloatType

var BoolValue = value.BoolValue
var StringValue = value.StringValue
var IntValue = value.IntValue
var FloatValue = value.FloatValue
var TupleValue = value.TupleValue
var Nil = value.Nil

type ErrorCollector = loader.ErrorCollector

var NewNewExpr = decl.NewNewExpr

var TypeTagFuture = value.TypeTagFuture
