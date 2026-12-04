package runtime

import (
	"sync/atomic"
	"testing"
	"time"

)

func TestGeneratorStopsAfterRapidRestarts(t *testing.T) {
	defer QuietTest(t)()
	var calls atomic.Int64
	// Rate 100 keeps the generator on runSimple, which calls GenFunc. Above
	// 100 it runs batched and calls the system, which this generator lacks.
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
