package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type Cache struct {
	NWBase[*components.Cache]
}

func NewCache(name string) *Cache {
	return &Cache{NWBase: NewNWBase(name, components.NewCache())}
}

func (h *Cache) Read() (v value.Value) {
	return OutcomesToValue(h.Wrapped.Read())
}

func (h *Cache) Write() (v value.Value) {
	return OutcomesToValue(h.Wrapped.Write())
}
