package runtime

import (
	"slices"
	"testing"

	"github.com/panyam/sdl/lib/core"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const batchSummarySDL = `
import HttpStatusCode, WaitAll, WaitQuorum, BTreeIndex, ResourcePool, delay from "@stdlib/common.sdl"

component Store {
  uses index = BTreeIndex()
  method List() HttpStatusCode {
    if self.index.Range() {
      return HttpStatusCode.Ok
    }
    return HttpStatusCode.InternalError
  }
}

component Fan {
  uses store = Store()
  uses pool = ResourcePool(Size = 4, AvgHoldTime = 2ms)
  param Latency Float = 1ms

  method Jitter() HttpStatusCode {
    let f = gobatch 10 {
      delay(sample 1ms .. 10ms)
      return HttpStatusCode.Ok
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method Timeline() HttpStatusCode {
    let f = gobatch 200 {
      return self.store.List()
    }
    return wait f using WaitQuorum(198, HttpStatusCode.Ok)
  }
  method Writes() HttpStatusCode {
    let f = gobatch 20 {
      let ok = self.pool.Acquire()
      if not ok {
        return HttpStatusCode.ServiceUnavailable
      }
      delay(self.Latency)
      return HttpStatusCode.Ok
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method SometimesFails() HttpStatusCode {
    let f = gobatch 10 {
      if (sample 1 .. 10) == 1 {
        return HttpStatusCode.InternalError
      }
      return HttpStatusCode.Ok
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method Million() HttpStatusCode {
    let f = gobatch 1000000 {
      return self.store.List()
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method Read() HttpStatusCode {
    let cold = sample dist { 99 => false, 1 => true }
    let f = gobatch 1000 {
      if cold {
        delay(100ms)
      } else {
        delay(1ms)
      }
      return HttpStatusCode.Ok
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method Each(n Int) HttpStatusCode {
    delay(n * 1ms)
    return HttpStatusCode.Ok
  }
  method WithArgs() HttpStatusCode {
    let f = gobatch 10 {
      return self.Each(sample 1 .. 10)
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
}

system S(fan Fan) {}
`

// batchStats summarizes n calls of fan.<method>: the mean latency, the mean
// of the slowest 5%, and the share of calls that didn't return Ok. The
// latencies sit on a few discrete points, so a single quantile such as p99
// jumps between points from one sample to the next, and the tail's mean
// doesn't.
func batchStats(t *testing.T, sys *SystemInstance, walk bool, method string, n int) (mean, tail, failed float64) {
	t.Helper()
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	eval.WalkBatches = walk
	results, latencies := evalCalls(t, eval, sys, "fan", method, n)
	for i, l := range latencies {
		mean += l / float64(n)
		if results[i] != "Ok" {
			failed++
		}
	}
	slices.Sort(latencies)
	slowest := latencies[n*95/100:]
	for _, l := range slowest {
		tail += l / float64(len(slowest))
	}
	return mean, tail, failed / float64(n)
}

func TestBatchSampleMatchesTheWalk(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	pool := sys.FindComponent("fan.pool")
	require.NotNil(t, pool)
	require.NoError(t, pool.SetArrivalRate("Acquire", 1500))

	for _, method := range []string{"Jitter", "Timeline", "Writes", "SometimesFails"} {
		t.Run(method, func(t *testing.T) {
			walkMean, walkTail, walkFailed := batchStats(t, sys, true, method, 1000)
			mean, tail, failed := batchStats(t, sys, false, method, 1000)
			assert.InDelta(t, walkMean, mean, 0.05*walkMean, "mean")
			assert.InDelta(t, walkTail, tail, 0.05*walkTail, "slowest 5%")
			assert.InDelta(t, walkFailed, failed, 0.04, "failures")
		})
	}
}

func TestMillionWayBatchTakesOneDraw(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	evalCalls(t, eval, sys, "fan", "Million", 1)
	allocs := testing.AllocsPerRun(20, func() { evalCalls(t, eval, sys, "fan", "Million", 1) })
	assert.Less(t, allocs, 100.0)
}

func TestSharedValueKeysTheBatchSummary(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	_, latencies := evalCalls(t, eval, sys, "fan", "Read", 2000)
	slow := 0
	for _, l := range latencies {
		if l > 0.05 {
			slow++
		}
	}
	// One draw of cold decides all 1000 iterations, so about 1% of calls
	// are slow, not nearly all of them.
	assert.InDelta(t, 0.01, float64(slow)/2000, 0.01)
}

func TestParamChangeReachesTheNextBatchSample(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	fan := sys.FindComponent("fan")
	require.NotNil(t, fan)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)

	_, before := evalCalls(t, eval, sys, "fan", "Writes", 200)
	require.NoError(t, fan.Set("Latency", FloatValue(0.05)))
	_, after := evalCalls(t, eval, sys, "fan", "Writes", 200)
	assert.Less(t, slices.Max(before), 0.01)
	assert.GreaterOrEqual(t, slices.Min(after), 0.05)
}

func TestBatchWithArgumentsRunsEveryIteration(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	walk := NewSimpleEvalWithSeed(sys.File, nil, 1)
	walk.WalkBatches = true
	_, want := evalCalls(t, walk, sys, "fan", "WithArgs", 200)
	_, got := evalCalls(t, NewSimpleEvalWithSeed(sys.File, nil, 1), sys, "fan", "WithArgs", 200)
	assert.Equal(t, want, got)
}

func BenchmarkGobatchFanOut(b *testing.B) {
	defer QuietTest(b)()
	sys, err := parseAndLoadSystem(batchSummarySDL)
	require.NoError(b, err)
	for _, method := range []string{"Timeline", "Million"} {
		b.Run(method, func(b *testing.B) {
			eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
			b.ReportAllocs()
			for b.Loop() {
				var now core.Duration
				_, err := eval.Call(sys.Env.Push(), "fan", method, &now)
				require.NoError(b, err)
			}
		})
	}
}
