// Package ir holds a resolved SDL program: what the engine needs to run a
// design, with no syntax left in it (#113, #115).
//
// The loader lowers a validated AST into a Program (lib/loader/lower.go).
// Every name is resolved to the node it refers to, fields and locals have
// numbered slots, calls are bound to their target method, and every
// expression carries its type. Each node keeps the Span of the source it came
// from, so traces and errors can still point at the .sdl text.
//
// Names are kept next to the slots, because traces and the golden tests print
// component and method names.
//
// ir imports only lib/value, lib/core and the standard library, so an engine
// that runs on it never imports the parser or the AST.
package ir

import "github.com/panyam/sdl/lib/value"

// Pos is a point in a source file: a byte offset, plus the 1-based line and
// column the lexer reported for it.
type Pos struct {
	Offset, Line, Col int
}

// Span is the source range a node came from. File indexes Program.Files.
// Start is the node's first byte. End is where the parser ended the node,
// which may be the end of its last token or the start of the next one.
type Span struct {
	File       int
	Start, End Pos
}

// File is one source file the program was lowered from. ID is its index in
// Program.Files, and Path is the loader's canonical path for it.
type File struct {
	ID   int
	Path string
}

// Program is a lowered design: every declaration the root file reaches,
// imports included, in the order the loader met them. The root file is
// Files[0], and its imports follow in import order.
type Program struct {
	Files       []*File
	Enums       []*Enum
	Components  []*Component
	Funcs       []*Method
	Aggregators []*Aggregator
	Systems     []*System
}

// Enum is an enum declaration. An enum value is an int index into Variants.
// Type is the value.Type every value of this enum carries.
type Enum struct {
	ID       int
	Name     string
	Variants []string
	Type     *value.Type
	Span     Span
}

// Component is a component declaration. A native component has no field
// initializers or method bodies, since Go code implements it. Type is the
// value.Type of an instance of this component.
type Component struct {
	ID      int
	Name    string
	Native  bool
	Fields  []*Field
	Methods []*Method
	Type    *value.Type
	Span    Span
}

// Field returns the field named name, or nil.
func (c *Component) Field(name string) *Field {
	for _, f := range c.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Method returns the method named name, or nil.
func (c *Component) Method(name string) *Method {
	for _, m := range c.Methods {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// FieldKind says whether a field is a param or a dependency.
type FieldKind int

const (
	// FieldParam is a `param` field. It holds a value, and Default, if set,
	// gives its initial value.
	FieldParam FieldKind = iota
	// FieldUses is a `uses` field. It holds an instance of Component.
	FieldUses
)

// Field is a param or a `uses` dependency of a component. Slot is its index in
// Component.Fields, numbered in declaration order.
//
// A param's Default is evaluated in the component's own scope when an
// instance is created, in field order.
//
// A uses field with Construct set (`uses db Database()` or with overrides)
// gets a new instance of Component when its owner is created, and then each
// Override sets a field on that new instance. Override values are evaluated
// in the owner's scope. A uses field without Construct (`uses db Database`)
// must be wired by whoever creates the owner.
type Field struct {
	Slot      int
	Name      string
	Kind      FieldKind
	Type      *value.Type
	Default   Expr
	Component *Component
	Construct bool
	Overrides []*Override
	Span      Span
}

// Override sets a field of the dependency's component to Value. Name is the
// field's name, and Field is that field. Field is nil when the component
// doesn't declare Name. The runtime then sets it by name
// (runtime.ObjectInstance.Set): a native object may take it, and an SDL
// component stores it where nothing reads it.
type Override struct {
	Name  string
	Field *Field
	Value Expr
	Span  Span
}

// Method is a component method, or a file-level function when Component is
// nil (such as the native `delay` and `log`). Locals holds every local slot:
// the parameters first (NumParams of them), then one slot per variable a
// `let` binds, in the order they appear. A native method has no Body.
type Method struct {
	Name      string
	Component *Component
	Native    bool
	NumParams int
	Locals    []*Local
	Return    *value.Type
	Body      *Block
	Span      Span
}

// Params returns the method's parameter slots.
func (m *Method) Params() []*Local { return m.Locals[:m.NumParams] }

// Local is a method's parameter or let-bound variable. Slot is its index in
// Method.Locals. A let inside a block gets its own slot even when it shadows
// an outer name.
type Local struct {
	Slot int
	Name string
	Type *value.Type
	Span Span
}

// Aggregator is a native aggregator declaration, used by `wait ... using`.
type Aggregator struct {
	ID     int
	Name   string
	Params []*Local
	Return *value.Type
	Span   Span
}

// System is a system declaration: its component parameters, and the traffic
// generators and metrics it declares on them.
type System struct {
	Name       string
	Params     []*SystemParam
	Generators []*Generator
	Metrics    []*Metric
	Span       Span
}

// SystemParam is a system's typed component parameter. Slot is its index in
// System.Params.
type SystemParam struct {
	Slot      int
	Name      string
	Component *Component
	Span      Span
}

// Target names a method inside a system: a system parameter, then a path of
// uses fields from it, then a method on the component the path ends at.
// Method is nil for a utilization metric that names a component.
type Target struct {
	Param  *SystemParam
	Path   []*Field
	Method *Method
}

// Component returns the component the target's path ends at.
func (t *Target) Component() *Component {
	if len(t.Path) == 0 {
		return t.Param.Component
	}
	return t.Path[len(t.Path)-1].Component
}

// Generator is a `generator(...)` declaration: Rate calls every RateInterval
// seconds to Target, for Duration seconds (0 means until stopped).
type Generator struct {
	Name         string
	Target       *Target
	Rate         float64
	RateInterval float64
	Duration     float64
	Span         Span
}

// Metric is a `metric(...)` declaration on Target.
type Metric struct {
	Name        string
	Target      *Target
	MetricType  string
	Aggregation string
	Window      float64
	Span        Span
}
