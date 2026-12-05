package value

import (
	"fmt"

	gfn "github.com/panyam/goutils/fn"
)

type TypeTag int

const (
	TypeTagVoid TypeTag = iota
	TypeTagNil
	TypeTagSimple
	TypeTagTuple
	TypeTagList
	TypeTagEnum
	TypeTagComponent
	TypeTagMethod
	TypeTagRef
	TypeTagOutcomes
	TypeTagExpr
	TypeTagFuture
	TypeTagResolvedFuture
	TypeTagUnion
	TypeTagRange
)

// Type is a value's type. Info depends on Tag: the name of a simple type, the
// element types of a tuple, list, outcomes, range or union, a *FutureTypeInfo, or a
// NamedTypeInfo for enum, component, method and ref types.
type Type struct {
	Tag  TypeTag
	Info any
}

// NamedTypeInfo is the Info of an enum, component, method or ref type. The
// front end builds these types around its declarations (decl.EnumType,
// decl.ComponentType and so on), so today it holds an AST node. #116 swaps it
// for an ir node.
type NamedTypeInfo interface {
	// TypeString is the type's name as Type.String prints it.
	TypeString() string
	// TypeEquals reports whether other names the same type. other has the
	// same Tag, so implementations may assert it to their own type.
	TypeEquals(other NamedTypeInfo) bool
}

// --- ValueType Factory Functions ---

var (
	// Use singletons for basic types for efficiency
	VoidType  = &Type{Tag: TypeTagVoid}
	NilType   = SimpleType("nil")
	BoolType  = SimpleType("bool")
	IntType   = SimpleType("int")
	FloatType = SimpleType("float")
	StrType   = SimpleType("string")
)

func SimpleType(name string) *Type {
	return &Type{Tag: TypeTagSimple, Info: name} // Changed from {} to have a name for clarity
}

func UnionType(elementTypes ...*Type) *Type {
	if len(elementTypes) == 0 {
		panic("Union element type cannot be nil or 0 length")
	}
	return &Type{
		Tag:  TypeTagUnion,
		Info: elementTypes,
	}
}

func TupleType(elementTypes ...*Type) *Type {
	if len(elementTypes) == 0 {
		panic("Tuple element type cannot be nil or 0 length")
	}
	return &Type{
		Tag:  TypeTagTuple,
		Info: elementTypes,
	}
}

func ExprType(elementType *Type) *Type {
	return &Type{
		Tag:  TypeTagExpr,
		Info: elementType,
	}
}

func ListType(elementType *Type) *Type {
	if elementType == nil {
		panic("ListType element type cannot be nil")
	}
	return &Type{
		Tag:  TypeTagList,
		Info: elementType,
	}
}

func OutcomesType(elementType *Type) *Type {
	if elementType == nil {
		panic("Outcomes element type cannot be nil")
	}
	return &Type{
		Tag:  TypeTagOutcomes,
		Info: elementType,
	}
}

// RangeType is the type of `low .. high`: Range[int] or Range[float]
// (#201). Sampling it gives elementType.
func RangeType(elementType *Type) *Type {
	if elementType == nil {
		panic("Range element type cannot be nil")
	}
	return &Type{
		Tag:  TypeTagRange,
		Info: elementType,
	}
}

// String representation of the type
func (t *Type) Union(another *Type) *Type {
	if t == nil {
		return another
	}
	if another == nil {
		return t
	}
	if t.Tag != TypeTagUnion {
		t = UnionType(t)
	}

	variantTypes := t.Info.([]*Type)
	otherTypes := []*Type{another}
	if another.Tag == TypeTagUnion {
		otherTypes = another.Info.([]*Type)
	}

	typesToAdd := []*Type{}
	for _, otherType := range otherTypes {
		found := false
		for _, variantType := range variantTypes {
			if variantType.Equals(another) {
				found = true
				break
			}
		}
		if !found {
			typesToAdd = append(typesToAdd, otherType)
		}
	}

	return UnionType(append(variantTypes, typesToAdd...)...)
}

func (t *Type) String() string {
	if t == nil {
		return "<nil_type>"
	} else if t.Tag == TypeTagSimple {
		return t.Info.(string)
	} else if t.Tag == TypeTagTuple {
		return fmt.Sprintf("Tuple(%s)", gfn.Map(t.Info.([]*Type), func(t *Type) string { return t.String() }))
	} else if t.Tag == TypeTagList {
		return fmt.Sprintf("List[%s]", t.Info.(*Type).String())
	} else if t.Tag == TypeTagEnum || t.Tag == TypeTagComponent || t.Tag == TypeTagRef {
		return t.Info.(NamedTypeInfo).TypeString()
	} else if t.Tag == TypeTagMethod {
	} else if t.Tag == TypeTagOutcomes {
		return fmt.Sprintf("Outcomes[%s]", t.Info.(*Type).String())
	} else if t.Tag == TypeTagRange {
		return fmt.Sprintf("Range[%s]", t.Info.(*Type).String())
	}
	return "Unknown Type"
}

// Equals checks if two ValueType definitions are equivalent.
func (v *Type) Equals(other *Type) bool {
	if v == other { // Pointer equality check (useful for singletons)
		return true
	}
	if v == nil || other == nil {
		return false
	}
	// For OriginalDecl, we might not want to compare them for general type equality,
	// as two types can be structurally "MyComponent" even if from different instances of type analysis.
	// However, if Name matches and IsEnum matches, and OriginalDecl *kinds* match (e.g. both are EnumDecl),
	// it implies type equality for named types like enums and components.
	// For now, direct comparison of OriginalDecl is omitted for simplicity in general Equals,
	// but specific checks might need it. The primary check is Name and IsEnum.
	if v.Tag != other.Tag {
		return false
	}

	if v.Tag == TypeTagSimple {
		return v.Info.(string) == other.Info.(string)
	} else if v.Tag == TypeTagUnion {
		t1 := v.Info.([]*Type)
		t2 := other.Info.([]*Type)
		if len(t1) != len(t2) {
			return false
		}
		for _, a := range t1 {
			found := false
			for _, b := range t2 {
				if a.Equals(b) {
					found = true
				}
				break
			}
			if !found {
				return false
			}
		}
		return true
	} else if v.Tag == TypeTagTuple {
		c1 := v.Info.([]*Type)
		c2 := other.Info.([]*Type)
		if len(c1) != len(c2) {
			return false
		}
		for i1, t1 := range c1 {
			t2 := c2[i1]
			if !t1.Equals(t2) {
				return false
			}
		}
		return true
	} else if v.Tag == TypeTagEnum || v.Tag == TypeTagRef || v.Tag == TypeTagComponent || v.Tag == TypeTagMethod {
		return v.Info.(NamedTypeInfo).TypeEquals(other.Info.(NamedTypeInfo))
	} else if v.Tag == TypeTagFuture {
		return v.Info.(*FutureTypeInfo).Equals(other.Info.(*FutureTypeInfo))
	} else if v.Tag == TypeTagResolvedFuture {
		return v.Info.(*ResolvedFutureTypeInfo).Equals(other.Info.(*ResolvedFutureTypeInfo))
	} else if v.Tag == TypeTagList || v.Tag == TypeTagOutcomes || v.Tag == TypeTagRange {
		return v.Info.(*Type).Equals(other.Info.(*Type))
	}
	panic(fmt.Sprintf("Invalid types... %d, %v, %d, %v", v.Tag, v.Info, other.Tag, other.Info))
}

// IsComponentType checks if the type represents a component (based on OriginalDecl).
func (t *Type) IsComponentType() bool {
	if t == nil {
		return false
	}
	return t.Tag == TypeTagComponent
}

type ResolvedFutureTypeInfo struct {
	// The future type that has been resolved
	FutureType    *Type
	ResolvedValue Value
	LoopExprValue Value
}

// Creates a new future type (either for a single value or batch of values)
// resultType is the Type of the future's result (when started with the go expression)
// If a go expression contains a loop expression (eg gobatch <loop_expr> { .... }) then this
// denotes a batch future over multiple items and the loopType denotes the type of the loop expr.
// For now only integers (or outcomes[int]) are supported for the loop expression
func ResolvedFutureType(futureType *Type) *Type {
	if futureType == nil {
		panic("Future type element type cannot be nil")
	}
	return &Type{
		Tag: TypeTagResolvedFuture,
		Info: &ResolvedFutureTypeInfo{
			FutureType: futureType,
		},
	}
}

func (r *ResolvedFutureTypeInfo) Equals(another *ResolvedFutureTypeInfo) bool {
	return r.FutureType.Equals(another.FutureType) &&
		r.LoopExprValue.Equals(&another.LoopExprValue) &&
		r.ResolvedValue.Equals(&another.ResolvedValue)
}

type FutureTypeInfo struct {
	ResultType *Type
	LoopType   *Type
	IsBatch    bool
}

// Creates a new future type (either for a single value or batch of values)
// resultType is the Type of the future's result (when started with the go expression)
// If a go expression contains a loop expression (eg gobatch <loop_expr> { .... }) then this
// denotes a batch future over multiple items and the loopType denotes the type of the loop expr.
// For now only integers (or outcomes[int]) are supported for the loop expression
func FutureType(resultType *Type, loopType *Type) *Type {
	if resultType == nil {
		panic("Future type element type cannot be nil")
	}
	return &Type{
		Tag: TypeTagFuture,
		Info: &FutureTypeInfo{
			ResultType: resultType,
			LoopType:   loopType,
			IsBatch:    loopType != nil,
		},
	}
}

func (r *FutureTypeInfo) Equals(another *FutureTypeInfo) bool {
	return r.IsBatch == another.IsBatch &&
		r.ResultType.Equals(another.ResultType) &&
		r.LoopType.Equals(another.LoopType)
}
