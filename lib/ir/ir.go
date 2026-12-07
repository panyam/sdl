// Package ir holds resolved SDL code: what the engine needs to run a design,
// with no syntax left in it (#113, #115).
//
// The loader lowers each validated .sdl file into a Module
// (lib/loader/lower.go). A module holds its own declarations, with fields
// and locals in numbered slots, calls bound to their target method, a type on
// every expression and a source span on every node. It names declarations,
// its own and other modules', symbolically with a Ref, and its Interface
// lists what other modules may refer to. So a module is lowered from its own
// AST plus the interfaces it imports, and stays the same while those
// interfaces do.
//
// Link joins the modules a set of systems reaches into a Program: it keeps
// only the reachable declarations, resolves every Ref and assigns the
// program-wide ids the engine uses.
//
// Names are kept next to slots, because traces and the golden tests print
// component and method names. ir imports only lib/value, lib/core and the
// standard library, so an engine that runs on it never imports the parser or
// the AST.
package ir

import "github.com/panyam/sdl/lib/value"

// Pos is a point in a source file: a byte offset, plus the 1-based line and
// column the lexer reported for it.
type Pos struct {
	Offset, Line, Col int
}

// Span is the source range a node came from, in the file of the module that
// holds the node. Start is the node's first byte. End is where the parser
// ended the node, which may be the end of its last token or the start of the
// next one.
type Span struct {
	Start, End Pos
}

// Ref names a declaration symbolically: Module is the canonical path of the
// module that declares it, and Name is its name there. A component method is
// named "Component.Method". A module refers to its own declarations with its
// own path, so every reference resolves the same way, in Link.
type Ref struct {
	Module string
	Name   string
}

func (r Ref) String() string { return r.Module + ":" + r.Name }

// MethodRef names method on component comp.
func MethodRef(comp Ref, method string) Ref {
	return Ref{Module: comp.Module, Name: comp.Name + "." + method}
}

// Module is one lowered .sdl file. Path is the loader's canonical path for
// it, and identifies the module. Hash identifies what the module was
// lowered from: the loader sets it from the file's source and the hashes of
// the interfaces it was lowered against, and keys its cache of lowered
// modules with it (#135). Imports lists the canonical paths of the modules
// it imports, in source order.
type Module struct {
	Path        string
	Hash        string
	Imports     []string
	Interface   *Interface
	Enums       []*Enum
	Components  []*Component
	Funcs       []*Method
	Aggregators []*Aggregator
	Systems     []*System
}

// Component returns the component named name, or nil.
func (m *Module) Component(name string) *Component {
	for _, c := range m.Components {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Interface is what other modules may refer to in a module: its enums, its
// components with their fields and method signatures, its functions and its
// aggregators. It has no bodies, so a change inside a method body leaves it,
// and every module lowered against it, unchanged. Hash is HashInterface's
// result for it, set by the loader.
type Interface struct {
	Path        string
	Hash        string
	Enums       []*EnumSig
	Components  []*ComponentSig
	Funcs       []*MethodSig
	Aggregators []*MethodSig
}

// Enum returns the enum named name, or nil.
func (i *Interface) Enum(name string) *EnumSig {
	for _, e := range i.Enums {
		if e.Name == name {
			return e
		}
	}
	return nil
}

// Component returns the component named name, or nil.
func (i *Interface) Component(name string) *ComponentSig {
	for _, c := range i.Components {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Func returns the function named name, or nil.
func (i *Interface) Func(name string) *MethodSig {
	for _, f := range i.Funcs {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Aggregator returns the aggregator named name, or nil.
func (i *Interface) Aggregator(name string) *MethodSig {
	for _, a := range i.Aggregators {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// EnumSig is an exported enum: its name and variants. An enum value is an int
// index into Variants.
type EnumSig struct {
	Name     string
	Variants []string
}

// ComponentSig is an exported component: its fields in slot order, and its
// method signatures. Interface marks an interface, which has methods only.
type ComponentSig struct {
	Name      string
	Native    bool
	Interface bool
	Fields  []*FieldSig
	Methods []*MethodSig
}

// Field returns the field named name, or nil.
func (c *ComponentSig) Field(name string) *FieldSig {
	for _, f := range c.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Method returns the method named name, or nil.
func (c *ComponentSig) Method(name string) *MethodSig {
	for _, m := range c.Methods {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// FieldSig is a field in a component's interface. Slot is its index in the
// component's fields. Component names a uses field's component.
type FieldSig struct {
	Slot      int
	Name      string
	Kind      FieldKind
	Type      *value.Type
	Component Ref
}

// MethodSig is a method, function or aggregator signature.
type MethodSig struct {
	Name   string
	Params []*ParamSig
	Return *value.Type
}

// ParamSig is a parameter in a signature.
type ParamSig struct {
	Name string
	Type *value.Type
}

// Enum is an enum declaration. Type is the value.Type every value of this
// enum carries.
type Enum struct {
	Name     string
	Variants []string
	Type     *value.Type
	Span     Span
}

// Component is a component declaration. A native component has no field
// initializers or method bodies, since Go code implements it. Type is the
// value.Type of an instance of this component. An interface has method
// signatures only and is never instantiated (#188).
type Component struct {
	Name      string
	Native    bool
	Interface bool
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

func (k FieldKind) String() string {
	if k == FieldUses {
		return "uses"
	}
	return "param"
}

// Field is a param or a `uses` dependency of a component. Slot is its index in
// Component.Fields, numbered in declaration order.
//
// A param's Default is evaluated in the component's own scope when an
// instance is created, in field order.
//
// A uses field with Construct set (`uses db = Database()` or with overrides)
// gets a new instance of Component when its owner is created, and then each
// Override sets a field on that new instance. Override values are evaluated
// in the owner's scope. A uses field without Construct (`uses db Database`)
// must be wired by whoever creates the owner, which may be in another module.
type Field struct {
	Slot      int
	Name      string
	Kind      FieldKind
	Type      *value.Type
	Default   Expr
	Component Ref
	Construct bool
	Overrides []*Override
	Span      Span

	// List makes a uses field a List of Component. A constructed list has
	// Count items, each built with Overrides (#224).
	List  bool
	Count Expr
}

// Override sets a field of the dependency's component to Value. Name is the
// field's name, and Slot is its slot in that component's interface. Inference
// rejects an override of a field the component doesn't declare (#117), so
// Slot always names a declared field.
type Override struct {
	Name  string
	Slot  int
	Value Expr
	Span  Span
}

// Method is a component method, or a file-level function when Component is
// empty (such as the native `delay` and `log`). Component is the name of the
// component in this module. Locals holds every local slot: the parameters
// first (NumParams of them), then one slot per variable a `let` binds, in the
// order they appear. A native method has no Body.
type Method struct {
	Name      string
	Component string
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
	Component Ref
	Span      Span
}

// Target names a method inside a system: system parameter Param, then a path
// of uses fields from it, then a method on the component the path ends at.
// Method is nil for a utilization metric that names a component.
type Target struct {
	Param  int
	Path   []*FieldStep
	Method *Ref
}

// FieldStep is one uses field on a target's path: field Slot, named Name, of
// Component. The field holds an instance of Next.
type FieldStep struct {
	Component Ref
	Slot      int
	Name      string
	Next      Ref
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
