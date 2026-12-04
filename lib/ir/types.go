package ir

import (
	"fmt"
	"strings"

	"github.com/panyam/sdl/lib/value"
)

// The named types in ir name their declarations with a Ref, never an AST
// node or a pointer into another module, so a module's types don't change
// when another module is relowered. Their TypeString matches the AST-based
// types (lib/decl/types.go), so values built from ir types print the same in
// traces and goldens.

var (
	_ value.NamedTypeInfo = (*EnumTypeInfo)(nil)
	_ value.NamedTypeInfo = (*ComponentTypeInfo)(nil)
	_ value.NamedTypeInfo = (*MethodTypeInfo)(nil)
	_ value.NamedTypeInfo = (*RefTypeInfo)(nil)
)

// EnumTypeInfo is the Info of an enum type. Variants copies the enum's
// variants, so a value prints without looking the enum up.
type EnumTypeInfo struct {
	Enum     Ref
	Variants []string
}

// NewEnumType returns the value.Type for values of the enum ref.
func NewEnumType(ref Ref, variants []string) *value.Type {
	return &value.Type{Tag: value.TypeTagEnum, Info: &EnumTypeInfo{Enum: ref, Variants: variants}}
}

// TypeString prints the enum the way decl.EnumDecl does.
func (e *EnumTypeInfo) TypeString() string {
	return fmt.Sprintf("enum %s { %s };", e.Enum.Name, strings.Join(e.Variants, ", "))
}

// TypeEquals reports whether other names the same enum.
func (e *EnumTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return e.Enum == other.(*EnumTypeInfo).Enum
}

// ComponentTypeInfo is the Info of a component type.
type ComponentTypeInfo struct {
	Component Ref
}

// NewComponentType returns the value.Type for instances of the component ref.
func NewComponentType(ref Ref) *value.Type {
	return &value.Type{Tag: value.TypeTagComponent, Info: &ComponentTypeInfo{Component: ref}}
}

// TypeString prints the component type the way decl.ComponentDecl does.
func (c *ComponentTypeInfo) TypeString() string {
	return fmt.Sprintf("Component(%s)", c.Component.Name)
}

// TypeEquals reports whether other names the same component.
func (c *ComponentTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	return c.Component == other.(*ComponentTypeInfo).Component
}

// MethodTypeInfo is the Info of a method, function or aggregator type.
type MethodTypeInfo struct {
	Method     Ref
	Aggregator bool
}

// TypeString matches decl.MethodTypeInfo, which prints "Unknown Type".
func (m *MethodTypeInfo) TypeString() string { return "Unknown Type" }

// TypeEquals reports whether other names the same method or aggregator.
func (m *MethodTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	o := other.(*MethodTypeInfo)
	return m.Method == o.Method && m.Aggregator == o.Aggregator
}

// RefTypeInfo is the Info of a ref type: a reference to a field of type
// ParamType on an instance of Component.
type RefTypeInfo struct {
	Component Ref
	ParamType *value.Type
}

// TypeString matches decl.RefTypeInfo.
func (r *RefTypeInfo) TypeString() string {
	return fmt.Sprintf("Ref(Component(%s).Param(%s))", r.Component.Name, r.ParamType)
}

// TypeEquals reports whether other refers to the same component and field type.
func (r *RefTypeInfo) TypeEquals(other value.NamedTypeInfo) bool {
	o := other.(*RefTypeInfo)
	return r.Component == o.Component && r.ParamType.Equals(o.ParamType)
}
