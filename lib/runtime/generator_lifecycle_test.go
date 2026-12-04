package runtime

import (
	"sync/atomic"
	"testing"
	"time"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
)

func TestGeneratorStopsAfterRapidRestarts(t *testing.T) {
	defer QuietTest(t)()
	var calls atomic.Int64
	g := &Generator{Generator: &protos.Generator{Name: "g", Rate: 500}}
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
