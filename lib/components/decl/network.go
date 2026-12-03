package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type NetworkLink struct {
	NWBase[*components.NetworkLink]
}

func NewNetworkLink(name string) *NetworkLink {
	return &NetworkLink{NWBase: NewNWBase(name, components.NewNetworkLink())}
}

// Insert builds for NetworkLink Insert.
func (b *NetworkLink) Transfer() value.Value {
	return OutcomesToValue(b.Wrapped.Transfer())
}
