package runtime

import (
	"fmt"

	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// ComponentList is the value of a List of components. Its Count items are
// identical, so the runtime keeps one, Item, and every item's calls run on
// it. Flow analysis charges Item for one item's share of the calls on the
// list: 1/Count for a call through `sample`, and all of it for a call inside
// `for ... in` (#224).
type ComponentList struct {
	Item  *ComponentInstance
	Count int64
}

// listValue wraps item in a value of type t, a List of item's component.
func listValue(t *value.Type, item *ComponentInstance, count int64) Value {
	return Value{Type: t, Value: &ComponentList{Item: item, Count: count}}
}

// componentListOf returns the list v holds, or nil when v holds no List of
// components.
func componentListOf(v Value) *ComponentList {
	if v.Type == nil || v.Type.Tag != value.TypeTagList {
		return nil
	}
	l, _ := v.Value.(*ComponentList)
	return l
}

// instanceOK returns the component instance v holds. For a List of
// components it returns the one stored item, so a path through a list, such
// as arch.farm.boxes.cpu, reaches every item's cpu.
func instanceOK(v Value) (*ComponentInstance, bool) {
	if l := componentListOf(v); l != nil {
		return l.Item, l.Item != nil
	}
	c, ok := v.Value.(*ComponentInstance)
	return c, ok
}

// instanceIn is instanceOK without the flag.
func instanceIn(v Value) *ComponentInstance {
	c, _ := instanceOK(v)
	return c
}

// listCount reads a list's count from v, at least 0.
func listCount(v Value) int64 {
	n, err := v.GetInt()
	if err != nil {
		panic(fmt.Errorf("a List's count must be an Int: %w", err))
	}
	if n < 0 {
		return 0
	}
	return n
}

// replicas is how many copies of ci run: the product of the counts of every
// List that ci, or an instance that owns it, is the item of. A call from A to
// B stands for replicas(A) calls from the copies of A, spread over
// replicas(B) copies of B, so flow analysis scales its rate by
// replicas(A)/replicas(B). A pick with `sample` goes from 1 copy to Count, so
// one item gets 1/Count of the calls. Every item calling a shared reference
// goes from Count copies to 1, so the reference gets all of them.
func (ci *ComponentInstance) replicas() float64 {
	n := 1.0
	for c := ci; c != nil; c = c.owner {
		if c.list != nil {
			n *= float64(c.list.Count)
		}
	}
	return n
}

// callScale is the factor a call from caller to target scales its rate by.
func callScale(caller, target *ComponentInstance) float64 {
	from, to := 1.0, 1.0
	if caller != nil {
		from = caller.replicas()
	}
	if target != nil {
		to = target.replicas()
	}
	if to == 0 {
		return 0
	}
	return from / to
}

// TypeLabel names ci's component for a diagram. The stored item of a List
// reads "Box ×4", and the rates drawn on it are one item's.
func (ci *ComponentInstance) TypeLabel() string {
	if ci.list != nil {
		return fmt.Sprintf("%s ×%d", ci.Component.Name, ci.list.Count)
	}
	return ci.Component.Name
}

// listAt returns the List of components that xs reads from ci, such as
// self.disks, or nil when it reads something else.
func (ci *ComponentInstance) listAt(xs ir.Expr) *ComponentList {
	if _, ok := xs.(*ir.FieldRef); !ok {
		return nil
	}
	path := receiverFields(xs)
	if len(path) == 0 {
		return nil
	}
	cur := ci
	for i, name := range path {
		v, ok := cur.Get(name)
		if !ok {
			return nil
		}
		if i == len(path)-1 {
			return componentListOf(v)
		}
		if cur = instanceIn(v); cur == nil {
			return nil
		}
	}
	return nil
}

// ComponentIn returns the component instance a value holds, the way a path
// reaches it: for a List of components, the one stored item.
func ComponentIn(v Value) (*ComponentInstance, bool) {
	return instanceOK(v)
}
