package runtime

import (
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rangeSDL = `
import delay from "@stdlib/common.sdl"

component Hop {
  param Lat Range[Float] = 8ms .. 12ms
  method Call() Bool {
    delay(sample self.Lat)
    return true
  }
}

component Store {
  method Get() Bool {
    delay(sample dist { 50 => 1ms, 50 => 5ms .. 6ms })
    return true
  }
}

component App {
  uses hop = Hop()
  uses fixed = Hop(Lat = 10ms)
  uses store = Store()
  param Lo = 5
  param Hi = 9
  param Spread Range[Float] = 1 .. 2
  method ViaHop() Bool { return self.hop.Call() }
  method ViaFixed() Bool { return self.fixed.Call() }
  method ViaStore() Bool { return self.store.Get() }
  method Retries() Int { return sample 1 .. 3 }
  method Computed() Int { return sample self.Lo .. self.Hi }
  method Spread() Float { return sample self.Spread }
}

system S(app App) {}
`

// delayArgs calls app.<method> n times on one seeded evaluator and returns
// every delay it made, in seconds.
func delayArgs(t *testing.T, sys *SystemInstance, method string, n int) []float64 {
	t.Helper()
	tracer := NewExecutionTracer()
	eval := NewSimpleEvalWithSeed(sys.File, tracer, 1)
	for range n {
		var now core.Duration
		_, err := eval.Call(sys.Env.Push(), "app", method, &now)
		require.NoError(t, err)
	}
	var out []float64
	for _, ev := range tracer.Events {
		if ev.Kind == EventEnter && ev.MethodName == "delay" {
			arg := strings.TrimSuffix(strings.TrimPrefix(ev.Arguments[0], "RV(float: "), ")")
			f, err := strconv.ParseFloat(arg, 64)
			require.NoError(t, err, ev.Arguments[0])
			out = append(out, f)
		}
	}
	return out
}

func TestSampledRangeDelaysSpreadWithinTheBounds(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	got := delayArgs(t, sys, "ViaHop", 200)
	require.Len(t, got, 200)
	distinct := map[float64]bool{}
	for _, d := range got {
		assert.True(t, d >= 0.008 && d <= 0.012, "delay %v outside 8ms .. 12ms", d)
		distinct[d] = true
	}
	assert.Greater(t, len(distinct), 190)
}

func TestRangeParamTakesAPlainOverride(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	for _, d := range delayArgs(t, sys, "ViaFixed", 20) {
		assert.Equal(t, 0.01, d)
	}
}

func TestDistBucketHoldingARangeDrawsFromIt(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	points, ranged := 0, 0
	for _, d := range delayArgs(t, sys, "ViaStore", 200) {
		switch {
		case d == 0.001:
			points++
		case d >= 0.005 && d <= 0.006:
			ranged++
		default:
			t.Errorf("delay %v is neither 1ms nor in 5ms .. 6ms", d)
		}
	}
	assert.Greater(t, points, 70)
	assert.Greater(t, ranged, 70)
}

func TestIntRangeDrawsEveryWholeNumberInIt(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	seen := map[int64]int{}
	for range 300 {
		var now core.Duration
		v, err := eval.Call(sys.Env.Push(), "app", "Retries", &now)
		require.NoError(t, err)
		seen[v.IntVal()]++
	}
	assert.Len(t, seen, 3)
	for _, n := range []int64{1, 2, 3} {
		assert.Greater(t, seen[n], 70, "drew %d %d times", n, seen[n])
	}
}

func TestComputedBoundsOutOfOrderAreAnError(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	app := sys.FindComponent("app")
	require.NotNil(t, app)
	require.NoError(t, app.Set("Lo", IntValue(12)))
	var now core.Duration
	_, err := NewSimpleEvalWithSeed(sys.File, nil, 1).Call(sys.Env.Push(), "app", "Computed", &now)
	require.ErrorContains(t, err, "range 12 .. 9 has a bound out of order")
}

func TestFlowUsesARangesMean(t *testing.T) {
	src := leafSDL + `
component Fanout {
  uses leaf = Leaf()
  method Uniform() Bool {
    let n = sample 1 .. 5
    for n { self.leaf.A() }
    return true
  }
  method Mixed() Bool {
    let n = sample dist { 50 => 2, 50 => 10 .. 20 }
    for n { self.leaf.B() }
    return true
  }
}
system S(f Fanout) {}
`
	assertRates(t, flowRates(t, src, "f.Uniform", 10), map[string]float64{"f.leaf.A": 30})
	assertRates(t, flowRates(t, src, "f.Mixed", 10), map[string]float64{"f.leaf.B": 85})
}

func TestIntRangeOnAFloatParamDrawsFloats(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, rangeSDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	fractional := 0
	for range 50 {
		var now core.Duration
		v, err := eval.Call(sys.Env.Push(), "app", "Spread", &now)
		require.NoError(t, err)
		require.True(t, v.Type.Equals(FloatType), v.String())
		f := v.FloatVal()
		assert.True(t, f >= 1 && f <= 2, "draw %v outside 1 .. 2", f)
		if f != float64(int64(f)) {
			fractional++
		}
	}
	assert.Greater(t, fractional, 45)
}

// A batch run starts its workers together, so their evaluators are made in
// the same instant and must still draw different sequences.
func TestUnseededEvaluatorsDrawDifferentSequences(t *testing.T) {
	const n = 50
	draws := make([]float64, n)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := range n {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			draws[i] = NewSimpleEval(nil, nil).Rand.Float64()
		}()
	}
	start.Done()
	done.Wait()
	distinct := map[float64]bool{}
	for _, d := range draws {
		distinct[d] = true
	}
	assert.Len(t, distinct, n)
}
