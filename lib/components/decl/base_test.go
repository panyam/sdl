package decl

import "testing"

func TestSetArrivalRateWithoutRateModel(t *testing.T) {
	idx := NewHashIndex("idx")
	if err := idx.SetArrivalRate("Find", 10); err != nil {
		t.Fatalf("SetArrivalRate on a component without an arrival-rate model: %v", err)
	}
}
