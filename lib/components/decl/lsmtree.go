package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type LSMTree struct {
	NWBase[*components.LSMTree]
}

func NewLSMTree(name string) *LSMTree {
	return &LSMTree{NWBase: NewNWBase(name, components.NewLSMTree())}
}

// Insert builds for LSMTree Insert.
func (b *LSMTree) Read() value.Value {
	return OutcomesToValue(b.Wrapped.Read())
}

// Delete builds  for LSMTree Delete.
func (b *LSMTree) Write() value.Value {
	return OutcomesToValue(b.Wrapped.Write())
}
