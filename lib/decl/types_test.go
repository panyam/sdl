package decl

import "testing"

func TestUntypedParamEqualsItself(t *testing.T) {
	p := &ParamDecl{Name: &IdentifierExpr{Value: "RoutingTime"}}
	if !p.Equals(p) {
		t.Fatal("an untyped param should equal itself")
	}
	typed := &ParamDecl{Name: &IdentifierExpr{Value: "RoutingTime"}, TypeDecl: &TypeDecl{Name: "Duration"}}
	if p.Equals(typed) || typed.Equals(p) {
		t.Fatal("an untyped param should not equal a typed one")
	}
}
