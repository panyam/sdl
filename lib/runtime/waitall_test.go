package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waitAllSDL = `
import HttpStatusCode, WaitAll, WaitQuorum, delay from "@stdlib/common.sdl"

component Fan {
  method All() HttpStatusCode {
    let f = gobatch 10 {
      delay(sample 1ms .. 10ms)
      return HttpStatusCode.Ok
    }
    return wait f using WaitAll(HttpStatusCode.Ok)
  }
  method Quorum() HttpStatusCode {
    let f = gobatch 10 {
      delay(sample 1ms .. 10ms)
      return HttpStatusCode.Ok
    }
    return wait f using WaitQuorum(10, HttpStatusCode.Ok)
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
}

system S(fan Fan) {}
`

// waitCalls calls fan.<method> n times on one evaluator seeded with 1 that
// runs every gobatch iteration, and returns each call's result name and
// latency.
func waitCalls(t *testing.T, sys *SystemInstance, tracer Tracer, method string, n int) ([]string, []float64) {
	t.Helper()
	eval := NewSimpleEvalWithSeed(sys.File, tracer, 1)
	eval.WalkBatches = true
	return evalCalls(t, eval, sys, "fan", method, n)
}

// evalCalls calls <path>.<method> n times on eval, and returns each call's
// result name and latency.
func evalCalls(t *testing.T, eval *SimpleEval, sys *SystemInstance, path, method string, n int) ([]string, []float64) {
	t.Helper()
	var results []string
	var latencies []float64
	for range n {
		var now core.Duration
		res, err := eval.Call(sys.Env.Push(), path, method, &now)
		require.NoError(t, err)
		results = append(results, res.Type.Info.(*ir.EnumTypeInfo).Variants[res.Value.(int)])
		latencies = append(latencies, float64(now))
	}
	return results, latencies
}

func TestWaitAllOverGobatchTakesTheSlowestIteration(t *testing.T) {
	sys := parseAndLoad(t, waitAllSDL)
	_, all := waitCalls(t, sys, nil, "All", 500)
	_, quorum := waitCalls(t, sys, nil, "Quorum", 500)
	// Both draw the same sequence, and WaitQuorum(10) of 10 takes the slowest.
	assert.Equal(t, quorum, all)

	mean := 0.0
	for _, l := range all {
		mean += l / float64(len(all))
	}
	// One draw averages 5.5ms, and the slowest of 10 averages 1 + 9*10/11 = 9.18ms.
	assert.InDelta(t, 0.00918, mean, 0.0003)
}

func TestWaitAllOverGobatchFailsWhenAnyIterationFails(t *testing.T) {
	sys := parseAndLoad(t, waitAllSDL)
	results, _ := waitCalls(t, sys, nil, "SometimesFails", 1000)
	failed := 0
	for _, r := range results {
		if r != "Ok" {
			assert.Equal(t, "InternalError", r)
			failed++
		}
	}
	// Each iteration fails one time in 10, so a call fails 1 - 0.9^10 = 65% of the time.
	assert.InDelta(t, 0.65, float64(failed)/float64(len(results)), 0.05)
}

func TestWaitAllTracesOneIterationAndTheSlowestLatency(t *testing.T) {
	sys := parseAndLoad(t, waitAllSDL)
	tracer := NewExecutionTracer()
	_, latencies := waitCalls(t, sys, tracer, "All", 1)

	delays := 0
	var goExit *TraceEvent
	for _, ev := range tracer.Events {
		switch {
		case ev.Kind == EventEnter && ev.MethodName == "delay":
			delays++
		case ev.Kind == EventExit && ev.Method == nil && ev.MethodName == "":
			goExit = ev
		}
	}
	assert.Equal(t, 1, delays)
	require.NotNil(t, goExit)
	assert.InDelta(t, latencies[0], float64(goExit.Duration), 1e-12)
}

func TestWaitQuorumTracesOneIteration(t *testing.T) {
	sys := parseAndLoad(t, waitAllSDL)
	tracer := NewExecutionTracer()
	waitCalls(t, sys, tracer, "Quorum", 1)

	delays := 0
	for _, ev := range tracer.Events {
		if ev.Kind == EventEnter && ev.MethodName == "delay" {
			delays++
		}
	}
	assert.Equal(t, 1, delays)
}
