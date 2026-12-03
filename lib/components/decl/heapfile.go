package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type HeapFile struct {
	NWBase[*components.HeapFile]
}

func NewHeapFile(name string) *HeapFile {
	return &HeapFile{NWBase: NewNWBase(name, components.NewHeapFile())}
}

func (b *HeapFile) Scan() value.Value {
	return OutcomesToValue(b.Wrapped.Scan())
}

// Find builds for HeapFile Find.
func (b *HeapFile) Find() value.Value {
	return OutcomesToValue(b.Wrapped.Find())
}

// Insert builds for HeapFile Insert.
func (b *HeapFile) Insert() value.Value {
	return OutcomesToValue(b.Wrapped.Insert())
}

// Delete builds  for HeapFile Delete.
func (b *HeapFile) Delete() value.Value {
	return OutcomesToValue(b.Wrapped.Delete())
}
