package decl

import "fmt"

// --- ComponentDecl Definition ---

// Keeps track of a component ref for lazy resolution after file has been loaded
// For example, components in a file can be declared in any order and can use other
// components declared in a file.

// ComponentDecl represents `component Name { ... }`
type ComponentDecl struct {
	NodeInfo
	Name *IdentifierExpr         // ComponentDecl type name
	Body []ComponentDeclBodyItem // ParamDecl, UsesDecl, MethodDecl

	// Marks whether a component is native or not
	// Native components should still be declared if not defined.
	// Method bodies of native components will be ignored (if you need to override we
	// can introduce inheritance or mixins later on)
	IsNative bool

	// IsInterface marks `interface Name { method ... }`: method signatures
	// that type a reference field, which any component with those methods
	// satisfies (#188). It is never instantiated.
	IsInterface bool

	// Resolved values so we can work with processed/loaded values instead of resolving
	// Identify expressions etc
	resolved bool

	// Parameters and Dependencies are in the order in which they appear.  This is important unlike
	// methods parameters can only reer to other parameters if they have been defined first.
	paramList []*ParamDecl
	usesList  []*UsesDecl

	params  map[string]*ParamDecl  // Processed parameters map[name]*ParamDecl
	uses    map[string]*UsesDecl   // Processed dependencies map[local_name]*UsesDecl
	methods map[string]*MethodDecl // Processed methods map[method_name]*MethodDef

	// File declaration this Component is declared in
	ParentFileDecl *FileDecl
}

func (d *ComponentDecl) Equals(another *ComponentDecl) bool {
	if d.IsNative != another.IsNative || d.IsInterface != another.IsInterface ||
		!d.Name.Equals(another.Name) ||
		d.ParentFileDecl != another.ParentFileDecl ||
		len(d.uses) != len(another.uses) ||
		len(d.methods) != len(another.methods) ||
		len(d.params) != len(another.params) {
		return false
	}
	if d.uses != nil {
		for k, v := range d.uses {
			if !v.Equals(another.uses[k]) {
				return false
			}
		}
	}
	if d.params != nil {
		for k, v := range d.params {
			if !v.Equals(another.params[k]) {
				return false
			}
		}
	}
	if d.methods != nil {
		for k, v := range d.methods {
			if !v.Equals(another.methods[k]) {
				return false
			}
		}
	}
	return true
}

func (d *ComponentDecl) Params() (out []*ParamDecl, err error) {
	err = d.Resolve()
	out = d.paramList
	return
}

func (d *ComponentDecl) GetParam(name string) (out *ParamDecl, err error) {
	err = d.Resolve()
	if err == nil {
		out = d.params[name]
	}
	return
}

func (d *ComponentDecl) Methods() (out map[string]*MethodDecl, err error) {
	err = d.Resolve()
	out = d.methods
	return
}

func (d *ComponentDecl) GetMethod(name string) (out *MethodDecl, err error) {
	methods, err := d.Methods()
	if err == nil {
		out = methods[name]
	}
	return
}

func (d *ComponentDecl) Dependencies() (out []*UsesDecl, err error) {
	err = d.Resolve()
	out = d.usesList
	return
}

func (d *ComponentDecl) GetDependency(name string) (out *UsesDecl, err error) {
	err = d.Resolve()
	if err == nil {
		out = d.uses[name]
	}
	return
}

func (d *ComponentDecl) Resolve() error {
	if d.resolved {
		return nil
	}
	d.params = map[string]*ParamDecl{}
	d.uses = map[string]*UsesDecl{}      // Processed dependencies map[local_name]*UsesDecl
	d.methods = map[string]*MethodDecl{} // Processed dependencies map[local_name]*UsesDecl

	// Process body
	for _, item := range d.Body {
		switch bodyNode := item.(type) {
		case *ParamDecl:
			paramName := bodyNode.Name.Value
			if _, exists := d.params[paramName]; exists {
				return fmt.Errorf("duplicate parameter '%s'", paramName) // Error relative to component name handled by caller
			}
			d.params[paramName] = bodyNode
			d.paramList = append(d.paramList, bodyNode)
		case *UsesDecl:
			usesName := bodyNode.Name.Value
			if _, exists := d.uses[usesName]; exists {
				return fmt.Errorf("duplicate uses declaration '%s'", usesName)
			}
			d.uses[usesName] = bodyNode
			d.usesList = append(d.usesList, bodyNode)
		case *MethodDecl:
			methodName := bodyNode.Name.Value
			if _, exists := d.methods[methodName]; exists {
				return fmt.Errorf("duplicate method definition '%s'", methodName)
			}
			d.methods[methodName] = bodyNode
			bodyNode.BoundComponent = d
			/* Disable recursive components for now
			case *ComponentDecl:
				// Handle nested definitions - recursive processing
				nestedCompDef, err := v.processComponentDecl(bodyNode)
				if err != nil {
					return fmt.Errorf("error processing nested component '%s': %w", bodyNode.Name.Value, err)
				}
				// How to register nested? Maybe prefix name? Or store within outer compDef?
				// For now, let's register globally with potentially full name? Needs design.
				// Let's just process it for validation for now, registration TBD.
				// We could register it here:
				err = v.RegisterComponentDef(nestedCompDef)
				if err != nil {
					return fmt.Errorf("error registering nested component '%s': %w", nestedCompDef.Node.Name.Value, err)
				}
			*/

		default:
			// Ignore other items like comments or potentially misplaced nodes
		}
	}
	d.resolved = true
	return nil
}

func (c *ComponentDecl) String() string {
	body := ""
	for _, item := range c.Body {
		body += item.String() + "\n"
	}
	return fmt.Sprintf("component %s { %s }", c.Name, body)
}
func (c *ComponentDecl) componentBodyItemNode() {}
func (c *ComponentDecl) PrettyPrint(cp CodePrinter) {
	cp.Printf("component %s {", c.Name.Value)
	WithIndent(1, cp, func(cp CodePrinter) {
		for _, item := range c.Body {
			item.PrettyPrint(cp)
			cp.Println("")
		}
	})
	cp.Printf("}")
}

// ComponentDeclBodyItem marker interface for items allowed in ComponentDecl body.
type ComponentDeclBodyItem interface {
	Node
	componentBodyItemNode()
}

// ParamDecl represents `param name: TypeDecl [= defaultExpr];`
type ParamDecl struct {
	NodeInfo
	Name         *IdentifierExpr
	TypeDecl     *TypeDecl
	DefaultValue Expr // Optional
}

func (p *ParamDecl) Equals(another *ParamDecl) bool {
	return p.Name.Equals(another.Name) && p.TypeDecl.Equals(another.TypeDecl)
}
func (p *ParamDecl) componentBodyItemNode() {}
func (p *ParamDecl) String() string {
	s := fmt.Sprintf("param %s (Type = %s)", p.Name, p.TypeDecl)
	if p.DefaultValue != nil {
		s += fmt.Sprintf(" = %s", p.DefaultValue)
	}
	return s + ";"
}

func (p *ParamDecl) PrettyPrint(cp CodePrinter) {
	cp.Printf("param %s ", p.Name.Value)
	if p.TypeDecl != nil {
		p.TypeDecl.PrettyPrint(cp)
	}
	if p.DefaultValue != nil {
		cp.Print(" = ")
		p.DefaultValue.PrettyPrint(cp)
	}
}

// UsesDecl represents `uses varName: ComponentType [{ overrides }];`
type UsesDecl struct {
	NodeInfo
	Name *IdentifierExpr
	// Type is the dependency's type as written: `Disk`, or `List[Disk]`.
	// The parser takes any type here, and inference rejects the ones a
	// dependency can't have.
	Type          *TypeDecl
	ComponentName *IdentifierExpr   // Type name of the dependency
	Overrides     []*AssignmentStmt // When overrides are specified - the component is also instantiated otherwise it must be set in a system or in the enclosing component's uses decl

	// List makes the field a List of ComponentName: `uses xs List[T]` for a
	// reference, `uses xs = List[T](Count, overrides...)` to construct Count
	// items that each get the overrides (#224).
	List  bool
	Count Expr
}

// NewUsesOf makes the uses declaration for a field of type t. ComponentName
// and List come from t's shape without judging it: `List[Disk]` gives Disk
// and a list, and any other generic gives its first argument, which
// inference then reports.
func NewUsesOf(info NodeInfo, name *IdentifierExpr, t *TypeDecl, count Expr, overrides []*AssignmentStmt) *UsesDecl {
	item := t
	if len(t.Args) > 0 {
		item = t.Args[0]
	}
	return &UsesDecl{
		NodeInfo:      info,
		Name:          name,
		Type:          t,
		ComponentName: &IdentifierExpr{ExprBase: ExprBase{NodeInfo: item.NodeInfo}, Value: item.Name},
		Overrides:     overrides,
		List:          t.Name == "List" && len(t.Args) > 0,
		Count:         count,
	}
}

func (d *UsesDecl) Equals(another *UsesDecl) bool {
	if !d.Name.Equals(another.Name) ||
		!d.ComponentName.Equals(another.ComponentName) {
		return false
	}
	// Do not validate overrides?
	return true
}

func (u *UsesDecl) componentBodyItemNode() {}
func (u *UsesDecl) String() string         { return fmt.Sprintf("uses %s: %s;", u.Name, u.ComponentName) }

func (u *UsesDecl) PrettyPrint(cp CodePrinter) {
	typeName := u.ComponentName.Value
	if u.Type != nil {
		typeName = u.Type.Source()
	}
	if u.Overrides == nil {
		cp.Printf("uses %s %s\n", u.Name.Value, typeName)
		return
	}
	cp.Printf("uses %s = %s(", u.Name.Value, typeName)
	if u.Count != nil {
		cp.Print(u.Count.String())
		if len(u.Overrides) > 0 {
			cp.Print(", ")
		}
	}
	for idx, o := range u.Overrides {
		if idx > 0 {
			cp.Print(", ")
		}
		o.PrettyPrint(cp)
	}
	cp.Print(")\n")
}

// MethodDecl represents `method name(params) [: returnType] { body }`
type MethodDecl struct {
	NodeInfo
	Name       *IdentifierExpr
	Parameters []*ParamDecl // Signature parameters (can be empty)
	ReturnType *TypeDecl    // Optional return type (primitive or enum)
	Body       *BlockStmt
	IsNative   bool

	// The componentDecl this is a method in if it is a component method
	// can be nil if it is a global/top level method
	BoundComponent *ComponentDecl

	// ParentFileDecl is the file that declares a top-level method, set when
	// the file registers it. It is nil for a component method.
	ParentFileDecl *FileDecl
}

func (d *MethodDecl) Equals(another *MethodDecl) bool {
	if d.BoundComponent != another.BoundComponent || !d.Name.Equals(another.Name) || len(d.Parameters) != len(another.Parameters) || !d.ReturnType.Equals(another.ReturnType) {
		return false
	}
	for i, p1 := range d.Parameters {
		if !p1.Equals(another.Parameters[i]) {
			return false
		}
	}
	return true
}
func (o *MethodDecl) componentBodyItemNode() {}
func (o *MethodDecl) String() string {
	retType := ""
	if o.ReturnType != nil {
		retType = fmt.Sprintf(": %s", o.ReturnType)
	}
	return fmt.Sprintf("method %s(...) %s { ... }", o.Name, retType)
}

func (m *MethodDecl) PrettyPrint(cp CodePrinter) {
	paramStr := ""
	for idx, param := range m.Parameters {
		if idx > 0 {
			paramStr += ", "
		}
		paramStr += param.Name.Value
		paramStr += " "
		paramStr += param.TypeDecl.String()
	}
	if m.ReturnType == nil {
		cp.Printf("method %s(%s) {\n", m.Name.Value, paramStr)
	} else {
		cp.Printf("method %s(%s) %s {\n", m.Name.Value, paramStr, m.ReturnType.String())
	}
	cp.Indent(1)
	m.Body.PrettyPrint(cp)
	cp.Unindent(1)
	cp.Printf("}")
}
