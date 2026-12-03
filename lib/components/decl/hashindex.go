package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type HashIndex struct {
	NWBase[*components.HashIndex]
}

func NewHashIndex(name string) *HashIndex {
	return &HashIndex{NWBase: NewNWBase(name, components.NewHashIndex())}
}

func (h *HashIndex) Find() (v value.Value) {
	return OutcomesToValue(h.Wrapped.Find())
}

func (h *HashIndex) Insert() (v value.Value) {
	return OutcomesToValue(h.Wrapped.Insert())
}

func (h *HashIndex) Delete() (v value.Value) {
	return OutcomesToValue(h.Wrapped.Delete())
}
