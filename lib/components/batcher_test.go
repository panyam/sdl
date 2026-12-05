// components/batcher_test.go
package components

import (
	"testing"

	sc "github.com/panyam/sdl/lib/core"
)

// Test Init remains the same...
func TestBatcher_Init(t *testing.T) {
	// Use standardized pattern: configure struct, then call Init()
	bSize := &Batcher{
		Name:        "SizeB",
		Policy:      SizeBased,
		BatchSize:   10,
		ArrivalRate: 50.0,
	}
	bSize.Init()
	expWaitSize := 0.09
	expNSize := 10.0
	if !approxEqualTest(bSize.avgWaitTime, expWaitSize, 1e-9) {
		t.Errorf("SizeBased AvgWait mismatch: exp %.4f, got %.4f", expWaitSize, bSize.avgWaitTime)
	}
	if !approxEqualTest(bSize.avgBatchSize, expNSize, 1e-9) {
		t.Errorf("SizeBased AvgN mismatch: exp %.1f, got %.2f", expNSize, bSize.avgBatchSize)
	}
	bTime := &Batcher{
		Name:        "TimeB",
		Policy:      TimeBased,
		Timeout:     sc.Millis(200),
		ArrivalRate: 60.0,
	}
	bTime.Init()
	expWaitTime := sc.Millis(200) / 2.0
	expNTime := 60.0 * sc.Millis(200)
	if !approxEqualTest(bTime.avgWaitTime, expWaitTime, 1e-9) {
		t.Errorf("TimeBased AvgWait mismatch: exp %.4f, got %.4f", expWaitTime, bTime.avgWaitTime)
	}
	if !approxEqualTest(bTime.avgBatchSize, expNTime, 1e-9) {
		t.Errorf("TimeBased AvgN mismatch: exp %.1f, got %.2f", expNTime, bTime.avgBatchSize)
	}
	bTimeLow := &Batcher{
		Name:        "TimeBLow",
		Policy:      TimeBased,
		Timeout:     sc.Millis(200),
		ArrivalRate: 2.0,
	}
	bTimeLow.Init()
	expNTimeLow := 1.0
	if !approxEqualTest(bTimeLow.avgBatchSize, expNTimeLow, 1e-9) {
		t.Errorf("TimeBased LowLambda AvgN mismatch: exp %.1f, got %.2f", expNTimeLow, bTimeLow.avgBatchSize)
	}
}

func TestBatcher_Combined(t *testing.T) {
	cases := []struct {
		name               string
		lambda             float64
		wantWait, wantSize float64
	}{
		// 1000/s fills 32 in 32ms, before the 50ms timeout.
		{"fills first", 1000, 31.0 / 2000, 32},
		// 100/s gathers 5 in 50ms, so the timeout closes the batch.
		{"timeout first", 100, sc.Millis(50) / 2, 5},
		// Under one item per timeout, a batch is a single item.
		{"trickle", 1, sc.Millis(50) / 2, 1},
	}
	for _, c := range cases {
		b := &Batcher{BatchSize: 32, Timeout: sc.Millis(50), ArrivalRate: c.lambda}
		b.Init()
		if !approxEqualTest(b.avgWaitTime, c.wantWait, 1e-9) {
			t.Errorf("%s: wait %.6f, want %.6f", c.name, b.avgWaitTime, c.wantWait)
		}
		if !approxEqualTest(b.AvgBatchSize(), c.wantSize, 1e-9) {
			t.Errorf("%s: batch %.2f, want %.2f", c.name, b.AvgBatchSize(), c.wantSize)
		}
		if got := b.RateScale("Wait", c.lambda); !approxEqualTest(got, 1/c.wantSize, 1e-9) {
			t.Errorf("%s: rate scale %.4f, want %.4f", c.name, got, 1/c.wantSize)
		}
	}
}

func TestBatcher_BatchOfOneNeverWaits(t *testing.T) {
	for _, lambda := range []float64{0, 1, 1000} {
		b := &Batcher{BatchSize: 1, Timeout: sc.Millis(50), ArrivalRate: lambda}
		b.Init()
		if b.avgWaitTime != 0 || b.AvgBatchSize() != 1 {
			t.Errorf("lambda %.0f: wait %.6f and batch %.2f, want 0 and 1", lambda, b.avgWaitTime, b.AvgBatchSize())
		}
	}
}

func TestBatcher_WaitUsesFieldsSetAfterInit(t *testing.T) {
	b := NewBatcher("b")
	b.BatchSize = 32
	b.Timeout = sc.Millis(50)
	b.SetArrivalRate("Wait", 100)

	wait := b.Wait()
	if got := sc.Availability(wait); got != 1 {
		t.Errorf("wait availability %.2f, want 1", got)
	}
	want := sc.Millis(25)
	if got := sc.MeanLatency(wait); !approxEqualTest(got, want, want*0.2) {
		t.Errorf("mean wait %.6fs, want near %.6fs", got, want)
	}
	if got := b.RateScale("Other", 100); got != 1 {
		t.Errorf("rate scale for another method %.2f, want 1", got)
	}
}
