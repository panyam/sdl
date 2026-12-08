package decl

import (
	"fmt"
	"strings"

	gfn "github.com/panyam/goutils/fn"
)

// TypeDecl represents primitive types or registered enum identifiers.

type TypeDecl struct {
	NodeInfo
	Name string      // e.g., "MyEnum", "List", "Int"
	Args []*TypeDecl // For generic-like types, e.g., List[Int] -> Args has TypeDecl for "Int"
}

func (t *TypeDecl) Equals(another *TypeDecl) bool {
	if t == nil || another == nil {
		return t == another
	}
	if t.Name != another.Name || len(t.Args) != len(another.Args) {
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

// Source spells t the way SDL writes it, as in List[Disk], for messages.
func (t *TypeDecl) Source() string {
	if len(t.Args) == 0 {
		return t.Name
	}
	args := gfn.Map(t.Args, func(a *TypeDecl) string { return a.Source() })
	if t.Name == "Tuple" {
		return "(" + strings.Join(args, ", ") + ")"
	}
	return t.Name + "[" + strings.Join(args, ", ") + "]"
}

func (t *TypeDecl) PrettyPrint(cp CodePrinter) {
	cp.Print(t.String())
}

// In decl/ast.go (add this method to TypeDecl)
