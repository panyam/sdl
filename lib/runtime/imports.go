package runtime

import (
	"github.com/panyam/sdl/lib/value"
)

type Duration = float64
type Env[T any] = value.Env[T]
type Value = value.Value
type FutureValue = value.FutureValue
type ThunkValue = value.ThunkValue
type MethodValue = value.MethodValue
type RefValue = value.RefValue

type Type = value.Type

// Slices for lists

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

var TypeTagFuture = value.TypeTagFuture
