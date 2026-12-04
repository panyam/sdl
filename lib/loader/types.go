package loader

import (
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// Facts is what the loader learns about a file's AST: the types inference
// gives its nodes, which component each `uses` names, what each import
// resolves to, and the generators and metrics each system declares. The AST
// itself carries none of it, so validating a file leaves its AST as parsing
// left it (#131). Each FileStatus has its own Facts, which a re-parse
// replaces.
type Facts struct {
	Types   *Table[decl.Node, *value.Type]
	Uses    *Table[*decl.UsesDecl, *decl.ComponentDecl]
	Imports *Table[*decl.ImportDecl, ResolvedImport]

	// Generators and Metrics hold the specs of the system declarations in
	// this file, in source order.
	Generators map[*decl.SystemDecl][]*decl.GeneratorSpec
	Metrics    map[*decl.SystemDecl][]*decl.MetricSpec
}

// ResolvedImport is what an import names: Item, the declaration, in the
// module at Path.
type ResolvedImport struct {
	Path string
	Item decl.Node
}

func newFacts(others func() []*Facts) *Facts {
	return &Facts{
		Types: newTable(func() []*Table[decl.Node, *value.Type] {
			return collect(others(), func(f *Facts) *Table[decl.Node, *value.Type] { return f.Types })
		}),
		Uses: newTable(func() []*Table[*decl.UsesDecl, *decl.ComponentDecl] {
			return collect(others(), func(f *Facts) *Table[*decl.UsesDecl, *decl.ComponentDecl] { return f.Uses })
		}),
		Imports: newTable(func() []*Table[*decl.ImportDecl, ResolvedImport] {
			return collect(others(), func(f *Facts) *Table[*decl.ImportDecl, ResolvedImport] { return f.Imports })
		}),
		Generators: map[*decl.SystemDecl][]*decl.GeneratorSpec{},
		Metrics:    map[*decl.SystemDecl][]*decl.MetricSpec{},
	}
}

func collect[T any](facts []*Facts, pick func(*Facts) *T) []*T {
	out := make([]*T, 0, len(facts))
	for _, f := range facts {
		out = append(out, pick(f))
	}
	return out
}

// Table maps one file's nodes to a fact about them. A lookup that misses
// falls back to the other loaded files' tables, since inference reads facts
// about nodes another file declares, such as an imported method's parameter
// types or an imported component's dependencies.
type Table[K comparable, V any] struct {
	own    map[K]V
	others func() []*Table[K, V]
}

func newTable[K comparable, V any](others func() []*Table[K, V]) *Table[K, V] {
	return &Table[K, V]{own: map[K]V{}, others: others}
}

// Get returns the fact recorded for k, and false when no loaded file has one.
func (t *Table[K, V]) Get(k K) (V, bool) {
	var zero V
	if t == nil {
		return zero, false
	}
	if v, ok := t.own[k]; ok {
		return v, true
	}
	if t.others != nil {
		for _, o := range t.others() {
			if o == t || o == nil {
				continue
			}
			if v, ok := o.own[k]; ok {
				return v, true
			}
		}
	}
	return zero, false
}

// Of returns the fact recorded for k, or the zero value when there is none.
func (t *Table[K, V]) Of(k K) V {
	v, _ := t.Get(k)
	return v
}

// Set records a fact about k, one of this file's nodes.
func (t *Table[K, V]) Set(k K, v V) {
	t.own[k] = v
}
