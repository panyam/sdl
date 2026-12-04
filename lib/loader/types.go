package loader

import (
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// Types holds the types inference gave a file's nodes, so the AST itself
// carries none (#131). Each FileStatus has one. A lookup that misses falls
// back to the other loaded files' tables, since inference reads the types
// of nodes an imported file declares, such as an imported method's
// parameters.
type Types struct {
	own    map[decl.Node]*value.Type
	others func() []*Types
}

func newTypes(others func() []*Types) *Types {
	return &Types{own: map[decl.Node]*value.Type{}, others: others}
}

// Get returns the type inference gave n, or nil when it gave none.
func (t *Types) Get(n decl.Node) *value.Type {
	if t == nil {
		return nil
	}
	if ty, ok := t.own[n]; ok {
		return ty
	}
	if t.others != nil {
		for _, o := range t.others() {
			if o == t {
				continue
			}
			if ty, ok := o.own[n]; ok {
				return ty
			}
		}
	}
	return nil
}

// Set records the type of n, one of this file's nodes.
func (t *Types) Set(n decl.Node, ty *value.Type) {
	t.own[n] = ty
}
