package loader

import (
	"fmt"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// The value types inference gives AST declarations (#131). They wrap the
// declaration, so lib/decl stays free of lib/value. Lowering replaces each
// with its ir counterpart (lib/ir/types.go), which prints the same.

// EnumTypeInfo is the Info of an enum's type during inference.
type EnumTypeInfo struct{ Decl *decl.EnumDecl }

// ComponentTypeInfo is the Info of a component's type during inference.
type ComponentTypeInfo struct{ Decl *decl.ComponentDecl }

// MethodTypeInfo is the Info of a method or aggregator's type during
// inference. Exactly one of Method and Aggregator is set.
type MethodTypeInfo struct {
	Method     *decl.MethodDecl
	Aggregator *decl.AggregatorDecl
}

// RefTypeInfo is the Info of a reference to a component's param or
// dependency, `self.db` say, of type ParamType.
type RefTypeInfo struct {
	Component *decl.ComponentDecl
	ParamType *value.Type
}

var (
	_ value.NamedTypeInfo = (*EnumTypeInfo)(nil)
	_ value.NamedTypeInfo = (*ComponentTypeInfo)(nil)
	_ value.NamedTypeInfo = (*MethodTypeInfo)(nil)
	_ value.NamedTypeInfo = (*RefTypeInfo)(nil)
)

// EnumType returns the type of values of the enum d.
func EnumType(d *decl.EnumDecl) *value.Type {
	if d == nil || d.Name == nil {
		panic("EnumDecl and its NameNode cannot be nil when creating EnumType")
	}
	return &value.Type{Tag: value.TypeTagEnum, Info: &EnumTypeInfo{d}}
}

// ComponentType returns the type of instances of the component d.
func ComponentType(d *decl.ComponentDecl) *value.Type {
	if d == nil || d.Name == nil {
		panic("ComponentDecl and its NameNode cannot be nil when creating ComponentTypeInstance")
	}
	return &value.Type{Tag: value.TypeTagComponent, Info: &ComponentTypeInfo{d}}
}

// AggregatorType returns the type of the aggregator d.
func AggregatorType(d *decl.AggregatorDecl) *value.Type {
	if d == nil {
		panic("Aggregator decl cannot be nil")
	}
	return &value.Type{Tag: value.TypeTagMethod, Info: &MethodTypeInfo{Aggregator: d}}
}

// MethodType returns the type of the method d.
func MethodType(d *decl.MethodDecl) *value.Type {
	if d == nil {
		panic("Method Decls cannot be nil")
	}
	return &value.Type{Tag: value.TypeTagMethod, Info: &MethodTypeInfo{Method: d}}
}

// RefType returns the type of a reference to a field of component of type
// paramType.
func RefType(component *decl.ComponentDecl, paramType *value.Type) *value.Type {
	if component == nil || paramType == nil {
		panic("Component and Param Type cannot be nil")
	}
	return &value.Type{Tag: value.TypeTagRef, Info: &RefTypeInfo{component, paramType}}
}

// TypeString prints the enum as `enum Name { A, B };`.
func (e *EnumTypeInfo) TypeString() string { return e.Decl.String() }

// TypeEquals matches enum types by name.
func (e *EnumTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return e.Decl.Name.Value == other.(*EnumTypeInfo).Decl.Name.Value
}

// TypeString prints a component type as Component(<name>).
func (c *ComponentTypeInfo) TypeString() string {
	return fmt.Sprintf("Component(%s)", c.Decl.Name.Value)
}

// TypeEquals matches component types by declaration.
func (c *ComponentTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return c.Decl.Equals(other.(*ComponentTypeInfo).Decl)
}

// TypeString is "Unknown Type", which Type.String has always printed for methods.
func (r *MethodTypeInfo) TypeString() string { return "Unknown Type" }

// TypeEquals matches method types by declaration.
func (r *MethodTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return r.Method.Equals(other.(*MethodTypeInfo).Method)
}

// TypeString prints a ref type as Ref(Component(<name>).Param(<type>)).
func (r *RefTypeInfo) TypeString() string {
	return fmt.Sprintf("Ref(Component(%s).Param(%s))", r.Component.Name, r.ParamType)
}

// TypeEquals matches refs to the same component and param type.
func (r *RefTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	o := other.(*RefTypeInfo)
	return r.Component.Equals(o.Component) && r.ParamType.Equals(o.ParamType)
}
