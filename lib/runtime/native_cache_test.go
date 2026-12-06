package runtime

import (
	"io"
	"log"
	"os"
	"sync"
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const nativeCacheSDL = `
import HttpStatusCode, WaitQuorum, BTreeIndex, ResourcePool from "@stdlib/common.sdl"

component App {
  uses index = BTreeIndex()
  uses pool = ResourcePool(Size = 1, AvgHoldTime = 10ms)
  method Scan() Bool { return self.index.Range() }
  method Take() Bool { return self.pool.Acquire() }
  method FanOut() HttpStatusCode {
    let f = gobatch 1000 {
      if self.index.Range() {
        return HttpStatusCode.Ok
      }
      return HttpStatusCode.InternalError
    }
    return wait f using WaitQuorum(1, HttpStatusCode.Ok)
  }
}

system S(app App) {}
`

// meanLatency calls app.<method> n times on eval and returns the mean latency.
func meanLatency(t testing.TB, sys *SystemInstance, eval *SimpleEval, method string, n int) float64 {
	total := 0.0
	for range n {
		var now core.Duration
		_, err := eval.Call(sys.Env.Push(), "app", method, &now)
		require.NoError(t, err)
		total += float64(now)
	}
	return total / float64(n)
}

func TestNativeCallReusesItsOutcomes(t *testing.T) {
	sys := parseAndLoad(t, nativeCacheSDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	meanLatency(t, sys, eval, "Scan", 1)
	// Building Range's outcomes takes hundreds of allocations. Reusing them
	// leaves the call, the sample and the frame.
	allocs := testing.AllocsPerRun(100, func() { meanLatency(t, sys, eval, "Scan", 1) })
	assert.Less(t, allocs, 30.0)
}

func TestParamChangeReachesTheNextNativeCall(t *testing.T) {
	sys := parseAndLoad(t, nativeCacheSDL)
	pool := sys.FindComponent("app.pool")
	require.NotNil(t, pool)
	require.NoError(t, pool.SetArrivalRate("Acquire", 90))
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)

	busy := meanLatency(t, sys, eval, "Take", 2000)
	require.NoError(t, pool.Set("Size", IntValue(100)))
	idle := meanLatency(t, sys, eval, "Take", 2000)
	assert.Greater(t, busy, 0.01)
	assert.Less(t, idle, 0.001)
}

func TestArrivalRateChangeReachesTheNextNativeCall(t *testing.T) {
	sys := parseAndLoad(t, nativeCacheSDL)
	pool := sys.FindComponent("app.pool")
	require.NotNil(t, pool)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)

	idle := meanLatency(t, sys, eval, "Take", 2000)
	require.NoError(t, pool.SetArrivalRate("Acquire", 90))
	busy := meanLatency(t, sys, eval, "Take", 2000)
	assert.Less(t, idle, 0.001)
	assert.Greater(t, busy, 0.01)
}

func TestConcurrentEvaluatorsShareNativeOutcomes(t *testing.T) {
	sys := parseAndLoad(t, nativeCacheSDL)
	want := meanLatency(t, sys, NewSimpleEvalWithSeed(sys.File, nil, 1), "Scan", 200)
	var wg sync.WaitGroup
	got := make([]float64, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = meanLatency(t, sys, NewSimpleEvalWithSeed(sys.File, nil, 1), "Scan", 200)
		}()
	}
	wg.Wait()
	for _, g := range got {
		assert.Equal(t, want, g)
	}
}

func BenchmarkNativeFanOut(b *testing.B) {
	defer QuietTest(b)()
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	sys, err := parseAndLoadSystem(nativeCacheSDL)
	require.NoError(b, err)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	b.ReportAllocs()
	for b.Loop() {
		meanLatency(b, sys, eval, "FanOut", 1)
	}
}

func TestParamChangeInOneRuntimeKeepsAnothersOutcomes(t *testing.T) {
	a := parseAndLoad(t, nativeCacheSDL)
	b := parseAndLoad(t, nativeCacheSDL)
	evalA := NewSimpleEvalWithSeed(a.File, nil, 1)
	meanLatency(t, a, evalA, "Scan", 1)
	index := a.FindComponent("app.index")
	require.NotNil(t, index)
	built := index.outcomesGen

	require.NoError(t, b.FindComponent("app.index").Set("NumRecords", IntValue(10)))
	meanLatency(t, a, evalA, "Scan", 1)
	assert.Equal(t, built, index.outcomesGen)
}
