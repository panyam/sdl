package runtime

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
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

const familySDL = `
import delay from "@stdlib/common.sdl"

component Tail {
  param Median Float = 20ms
  method Get() Bool {
    delay(sample 5ms .. 500ms using lognormal(20ms, 120ms))
    return true
  }
  method Computed() Bool {
    delay(sample 5ms .. 500ms using lognormal(self.Median, 120ms))
    return true
  }
}

component App {
  uses tail = Tail()
  method ViaTail() Bool { return self.tail.Get() }
  method ViaComputed() Bool { return self.tail.Computed() }
}

system S(app App) {}
`

// #202's "Done when": a seeded run of `5ms .. 500ms using lognormal(20ms,
// 120ms)` has its median near 20ms and its p99 near 120ms, and stays in bounds.
func TestLogNormalRangeDelays(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, familySDL)
	got := delayArgs(t, sys, "ViaTail", 4000)
	require.Len(t, got, 4000)
	for _, d := range got {
		require.True(t, d >= 0.005 && d <= 0.5, "delay %v outside 5ms .. 500ms", d)
	}
	sort.Float64s(got)
	p50, p99 := got[len(got)/2], got[len(got)*99/100]
	assert.InDelta(t, 0.0207, p50, 0.0015, "p50")
	assert.InDelta(t, 0.121, p99, 0.015, "p99")
}

func TestComputedFamilyArgsOutOfOrderAreAnError(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, familySDL)
	tail := sys.FindComponent("app.tail")
	require.NotNil(t, tail)
	require.NoError(t, tail.Set("Median", FloatValue(0.2)))
	var now core.Duration
	_, err := NewSimpleEvalWithSeed(sys.File, nil, 1).Call(sys.Env.Push(), "app", "ViaComputed", &now)
	require.ErrorContains(t, err, "lognormal needs low <= median < p99 <= high")
}

// No flow result reads a Float mean yet (a loop count must be an Int), so this
// checks the expectation a `let` records for a family range.
func TestFlowExpectsAFamilyRangesMean(t *testing.T) {
	defer QuietTest(t)()
	scope := &FlowScope{CurrentComponent: parseAndLoad(t, familySDL).FindComponent("app.tail")}
	num := func(f float64) ir.Expr { return &ir.Const{Value: FloatValue(f)} }
	n := &ir.Range{Low: num(1), High: num(40), Family: "lognormal", Args: []ir.Expr{num(4), num(20)}}
	got, ok := expect(&ir.Sample{From: n}, scope)
	require.True(t, ok)
	want := core.Range{Low: 1, High: 40, Family: core.LogNormal, Args: []float64{4, 20}}.Mean()
	assert.InDelta(t, want, got.Mean, 1e-12)
	assert.InDelta(t, 5.161, got.Mean, 0.001)

	n.Args[0] = num(30)
	_, ok = expect(n, scope)
	assert.False(t, ok, "args out of order give no mean")
}

// Seeds come from a fixed base plus a counter, so no two unseeded evaluators share one, however
// their creation interleaves.
func TestNextSeedNeverRepeats(t *testing.T) {
	const goroutines, each = 16, 5000
	seeds := make([][]int64, goroutines)
	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				seeds[g] = append(seeds[g], nextSeed())
			}
		}()
	}
	wg.Wait()
	seen := map[int64]bool{}
	for _, s := range seeds {
		for _, v := range s {
			if seen[v] {
				t.Fatalf("seed %d given twice", v)
			}
			seen[v] = true
		}
	}
}
