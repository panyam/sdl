package decl

import (
	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type Disk struct {
	NWBase[*components.Disk]
}

func NewDisk(name string) *Disk {
	return &Disk{NWBase: NewNWBase(name, components.NewDisk())}
}

// Read returns an  expression representing a disk read operation.
// It instructs the VM to look up the read profile based on d.ProfileName.
func (d *Disk) Read() value.Value {
	return OutcomesToValue(d.Wrapped.Read())
}

// Write returns an  expression representing a disk write operation.
func (d *Disk) Write() value.Value {
	return OutcomesToValue(d.Wrapped.Write())
}

// ReadProcessWrite returns an  expression for Read -> Process -> Write.
// processingTime is an Expr yielding Outcomes[Duration].
func (d *Disk) ReadProcessWrite(processingTimeVal value.Value) value.Value {
	processingTime := processingTimeVal.FloatVal()

	// Represents Read -> ProcessingTime -> Write sequentially
	result := d.Wrapped.ReadProcessWrite(processingTime)
	return OutcomesToValue(result)
}
