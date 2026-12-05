package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

// Batcher exposes components.Batcher to SDL as a native component.
type Batcher struct {
	NWBase[*components.Batcher]
}

// NewBatcher creates a Batcher with the Combined policy.
func NewBatcher(name string) *Batcher {
	return &Batcher{NWBase: NewNWBase(name, components.NewBatcher(name))}
}

// Wait returns Outcomes[Bool], always true, with the time the item waits for
// its batch to form in each outcome's Time.
func (d *Batcher) Wait() value.Value {
	return OutcomesToValue(d.Wrapped.Wait())
}
