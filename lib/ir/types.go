package ir

import (
	"fmt"
	"strings"

	"github.com/panyam/sdl/lib/value"
)

// The named types in a Program carry ir nodes, not AST nodes, in their
// value.Type Info. Their TypeString matches what the AST-based types print
// (lib/decl/types.go), so values built from ir types print the same in
// traces and goldens.

var (
	_ value.NamedTypeInfo = (*Enum)(nil)
	_ value.NamedTypeInfo = (*Component)(nil)
	_ value.NamedTypeInfo = (*MethodTypeInfo)(nil)
	_ value.NamedTypeInfo = (*RefTypeInfo)(nil)
)

// NewEnumType returns the value.Type for values of e.
func NewEnumType(e *Enum) *value.Type {
	return &value.Type{Tag: value.TypeTagEnum, Info: e}
}

// NewComponentType returns the value.Type for instances of c.
func NewComponentType(c *Component) *value.Type {
	return &value.Type{Tag: value.TypeTagComponent, Info: c}
}

// TypeString prints the enum the way decl.EnumDecl does.
func (e *Enum) TypeString() string {
	return fmt.Sprintf("enum %s { %s };", e.Name, strings.Join(e.Variants, ", "))
}

// TypeEquals reports whether other is the same enum declaration.
func (e *Enum) TypeEquals(other value.NamedTypeInfo) bool { return e == other.(*Enum) }

// TypeString prints the component type the way decl.ComponentDecl does.
func (c *Component) TypeString() string { return fmt.Sprintf("Component(%s)", c.Name) }

// TypeEquals reports whether other is the same component declaration.
func (c *Component) TypeEquals(other value.NamedTypeInfo) bool { return c == other.(*Component) }

// MethodTypeInfo is the Info of a method or aggregator type. One of Method and
// Aggregator is set.
type MethodTypeInfo struct {
	Method     *Method
	Aggregator *Aggregator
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
	Component *Component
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
