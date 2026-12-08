package runtime

import (
	"sync/atomic"
	"testing"
	"time"

)

func TestGeneratorStopsAfterRapidRestarts(t *testing.T) {
	defer QuietTest(t)()
	var calls atomic.Int64
	// GenFunc stands in for calls to the system, which this generator lacks.
	g := &Generator{GeneratorConfig: &GeneratorConfig{Name: "g", Rate: 100}}
	g.GenFunc = func(int) { calls.Add(1) }

	for range 20 {
		if err := g.Start(); err != nil {
			t.Fatal(err)
		}
		_ = g.IsRunning()
		time.Sleep(time.Millisecond)
		if err := g.Stop(false); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := g.Stop(true); err != nil {
		t.Fatal(err)
	}
	if g.IsRunning() {
		t.Fatal("generator still reports running after Stop(true)")
	}

	time.Sleep(20 * time.Millisecond)
	before := calls.Load()
	time.Sleep(50 * time.Millisecond)
	if after := calls.Load(); after != before {
		t.Fatalf("generator kept calling after Stop(true): %d -> %d", before, after)
	}
}

// A browser worker can fire a 10ms ticker far less often than asked. The
// generator still makes Rate calls a second, so simulated time keeps up with
// the wall clock (#234).
func TestGeneratorKeepsRateWithSlowTicks(t *testing.T) {
	defer QuietTest(t)()
	var calls atomic.Int64
	g := &Generator{GeneratorConfig: &GeneratorConfig{Name: "g", Rate: 960}}
	g.newTicker = func(time.Duration) *time.Ticker { return time.NewTicker(100 * time.Millisecond) }
	g.GenFunc = func(int) { calls.Add(1) }
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if err := g.Stop(true); err != nil {
		t.Fatal(err)
	}
	if n := calls.Load(); n < 850 || n > 1000 {
		t.Fatalf("got %d calls in 1s at rate 960", n)
	}
}
