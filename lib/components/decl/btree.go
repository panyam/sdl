package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type BTreeIndex struct {
	NWBase[*components.BTreeIndex]
}

func NewBTreeIndex(name string) *BTreeIndex {
	return &BTreeIndex{NWBase: NewNWBase(name, components.NewBTreeIndex())}
}

// Find builds  for BTreeIndex Find.
func (b *BTreeIndex) Find() value.Value {
	return OutcomesToValue(b.Wrapped.Find())
}

// Range searches builds for BTreeIndex Insert.
func (b *BTreeIndex) Range() value.Value {
	return OutcomesToValue(b.Wrapped.Range())
}

// Insert builds  for BTreeIndex Insert.
func (b *BTreeIndex) Insert() value.Value {
	return OutcomesToValue(b.Wrapped.Insert())
}

// Delete builds  for BTreeIndex Delete.
func (b *BTreeIndex) Delete() value.Value {
	return OutcomesToValue(b.Wrapped.Delete())
}
