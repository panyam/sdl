package decl

import (
	"fmt"
	"strings"

	gfn "github.com/panyam/goutils/fn"
	"github.com/panyam/sdl/lib/value"
)

// Helper to create a Type instance for an Enum declaration
func EnumType(decl *EnumDecl) *value.Type {
	if decl == nil || decl.Name == nil {
		panic("EnumDecl and its NameNode cannot be nil when creating EnumType")
	}
	return &value.Type{Tag: value.TypeTagEnum /*, Name: decl.Name.Value*/, Info: decl}
}

// Helper to create a Type instance for a Component declaration (representing the type)
func ComponentType(decl *ComponentDecl) *value.Type {
	if decl == nil || decl.Name == nil {
		panic("ComponentDecl and its NameNode cannot be nil when creating ComponentTypeInstance")
	}
	// This represents the "type" of a component, e.g. "MyComponentType"
	// Distinguish from `ComponentType` singleton which means "any component".
	return &value.Type{Tag: value.TypeTagComponent /*Name: decl.Name.Value,*/, Info: decl}
}

type MethodTypeInfo struct {
	Method     *MethodDecl
	Aggregator *AggregatorDecl
}

func (r *MethodTypeInfo) Equals(another *MethodTypeInfo) bool {
	return r.Method.Equals(another.Method)
}

func AggregatorType(aggregatorDecl *AggregatorDecl) *value.Type {
	if aggregatorDecl == nil {
		panic("Aggregator decl cannot be nil")
	}
	return &value.Type{
		Tag:  value.TypeTagMethod,
		Info: &MethodTypeInfo{Aggregator: aggregatorDecl},
	}
}

func MethodType(methodDecl *MethodDecl) *value.Type {
	if methodDecl == nil {
		panic("Method Decls cannot be nil")
	}
	return &value.Type{
		Tag:  value.TypeTagMethod,
		Info: &MethodTypeInfo{Method: methodDecl},
	}
}

type RefTypeInfo struct {
	Component *ComponentDecl
	ParamType *value.Type
}

func (r *RefTypeInfo) Equals(another *RefTypeInfo) bool {
	return r.Component.Equals(another.Component) && r.ParamType.Equals(another.ParamType)
}

func RefType(componentDecl *ComponentDecl, paramType *value.Type) *value.Type {
	if componentDecl == nil || paramType == nil {
		panic("Component and Param Type cannot be nil")
	}
	return &value.Type{
		Tag:  value.TypeTagRef,
		Info: &RefTypeInfo{componentDecl, paramType},
	}
}

// The front end's declarations are the Info of named value types until #116.
var (
	_ value.NamedTypeInfo = (*EnumDecl)(nil)
	_ value.NamedTypeInfo = (*ComponentDecl)(nil)
	_ value.NamedTypeInfo = (*MethodTypeInfo)(nil)
	_ value.NamedTypeInfo = (*RefTypeInfo)(nil)
)

// TypeString prints an enum type as its declaration.
func (e *EnumDecl) TypeString() string { return e.String() }

// TypeEquals matches enum types by name.
func (e *EnumDecl) TypeEquals(other value.NamedTypeInfo) bool {
	return e.Name.Value == other.(*EnumDecl).Name.Value
}

// TypeString prints a component type as Component(<name>).
func (c *ComponentDecl) TypeString() string {
	return fmt.Sprintf("Component(%s)", c.Name.Value)
}

// TypeEquals matches component types by declaration.
func (c *ComponentDecl) TypeEquals(other value.NamedTypeInfo) bool {
	return c.Equals(other.(*ComponentDecl))
}

// TypeString is "Unknown Type", which Type.String has always printed for methods.
func (r *MethodTypeInfo) TypeString() string { return "Unknown Type" }

// TypeEquals matches method types by declaration.
func (r *MethodTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return r.Equals(other.(*MethodTypeInfo))
}

// TypeString prints a ref type as Ref(Component(<name>).Param(<type>)).
func (r *RefTypeInfo) TypeString() string {
	return fmt.Sprintf("Ref(Component(%s).Param(%s))", r.Component.Name, r.ParamType)
}

// TypeEquals matches ref types by component and parameter type.
func (r *RefTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return r.Equals(other.(*RefTypeInfo))
}

// TypeDecl represents primitive types or registered enum identifiers.

type TypeDecl struct {
	NodeInfo
	Name         string      // e.g., "MyEnum", "List", "Int"
	Args         []*TypeDecl // For generic-like types, e.g., List[Int] -> Args has TypeDecl for "Int"
	resolvedType *value.Type // Cache the resolved *Type
}

func (t *TypeDecl) Equals(another *TypeDecl) bool {
	if t.Name != another.Name || len(t.Args) != len(another.Args) || !t.resolvedType.Equals(another.resolvedType) {
		return false
	}
	for i, a := range t.Args {
		if !a.Equals(another.Args[i]) {
			return false
		}
	}
	return true
}
func (t *TypeDecl) String() string {
	if len(t.Args) == 0 {
		return fmt.Sprintf("Type { %s }", t.Name)
	} else {
		return fmt.Sprintf("Type { %s[%s] } ", t.Name, strings.Join(gfn.Map(t.Args, func(t *TypeDecl) string { return t.String() }), ", "))
	}
}

func (t *TypeDecl) PrettyPrint(cp CodePrinter) {
	cp.Print(t.String())
}

func (td *TypeDecl) SetResolvedType(t *value.Type) {
	td.resolvedType = t
}

func (td *TypeDecl) ResolvedType() *value.Type {
	return td.resolvedType
}

/*
func (t *TypeDecl) Type() *Type {
	return &Type{
		Name:       t.Name,
		Info: gfn.Map(t.Args, func(t *TypeDecl) *Type { return t.Type() }),
	}
}
*/

// Type() was the original method, let's make it an alias to TypeUsingScope with a nil scope
// for backward compatibility or simple cases, though using TypeUsingScope is safer.
func (td *TypeDecl) Type() *value.Type {
	if td.resolvedType != nil {
		return td.resolvedType
	}
	// Fallback for simple types if no scope is needed or for basic resolution.
	// This might be too simple and could be removed if TypeUsingScope is always used.
	// For now, let's imagine it tries to resolve basic built-ins.
	switch td.Name {
	case "Int":
		return value.IntType
	case "Float":
		return value.FloatType
	case "String":
		return value.StrType
	case "Bool":
		return value.BoolType
	case "Nil":
		return value.NilType
		// Note: "List", "Tuple", "Outcomes" require args and are better handled by TypeUsingScope.
	}
	// Cannot resolve without a scope if it's a custom name.
	return nil
}

// In decl/ast.go (add this method to TypeDecl)
