package patterns_test

import (
	"math"
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/loader"
	"github.com/panyam/sdl/lib/runtime"
)

func loadAll(t *testing.T) *runtime.SystemInstance {
	t.Helper()
	rt := runtime.NewRuntime(loader.NewLoader(nil, nil, 10).FileSource())
	fi, err := rt.LoadFile("testdata/all.sdl")
	if err != nil {
		t.Fatalf("loading testdata/all.sdl: %v", err)
	}
	sys, _, err := fi.NewSystem("All", true)
	if err != nil {
		t.Fatalf("system All: %v", err)
	}
	return sys
}

// call runs one seeded call and returns its result and latency in seconds.
func call(t *testing.T, sys *runtime.SystemInstance, comp, method string) (bool, float64) {
	t.Helper()
	eval := runtime.NewSimpleEvalWithSeed(sys.File, nil, 1)
	var tm core.Duration
	res, err := eval.Call(sys.Env.Push(), comp, method, &tm)
	if err != nil {
		t.Fatalf("%s.%s: %v", comp, method, err)
	}
	ok, _ := res.Value.(bool)
	return ok, float64(tm)
}

// TestPatternsUnderLightLoad runs every pattern in testdata/all.sdl at its
// generator's rate. Each call succeeds in its service time, and flow analysis
// gives the pattern's pool or queue the rate its methods receive.
func TestPatternsUnderLightLoad(t *testing.T) {
	sys := loadAll(t)
	var gens []runtime.GeneratorConfigAPI
	for _, g := range sys.Generators {
		gens = append(gens, runtime.GeneratorConfigAPI{ID: g.Name, Component: g.Component, Method: g.Method, Rate: g.RPS()})
	}
	if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		comp, method string
		latency      float64
		resource     string  // the pattern's pool or queue, if it has one
		rate         float64 // the arrival rate that resource should see
	}{
		{"p.lb", "Route", 0.002, "", 0},
		{"p.app", "Handle", 0.020, "p.app.pool", 100},
		{"p.workers", "Submit", 0.050, "p.workers.queue", 50},
		{"p.api", "Call", 0.100, "p.api.limit", 20},
		{"p.shard", "Op", 0.002, "", 0},
		{"p.placer", "Place", 0.010, "p.placer.slots", 10},
		{"p.hsm", "Op", 0.005, "p.hsm.devices", 50},
		{"p.sandbox", "Run", 0.205, "p.sandbox.pool", 5},
		{"p.model", "Infer", 0.300, "p.model.devices", 10},
		{"p.log", "Append", 0.005, "p.log.partitions", 1000},
		{"p.log", "Read", 0.002, "", 0},
		{"p.job", "Run", 10, "", 0},
		{"p.stream", "Process", 1.002, "p.stream.workers", 100},
		{"p.delayed", "Schedule", 0, "p.delayed.queue", 20},
		{"p.delayed", "Release", 0.105, "", 0},
	} {
		ok, latency := call(t, sys, tc.comp, tc.method)
		if !ok {
			t.Errorf("%s.%s failed under light load", tc.comp, tc.method)
		}
		if math.Abs(latency-tc.latency) > 1e-4 {
			t.Errorf("%s.%s took %.6fs, want %.6fs", tc.comp, tc.method, latency, tc.latency)
		}
		if tc.resource == "" {
			continue
		}
		rate, _ := sys.FindComponent(tc.resource).Get("ArrivalRate")
		got, _ := rate.Value.(float64)
		if math.Abs(got-tc.rate) > 0.01*tc.rate {
			t.Errorf("%s ArrivalRate = %v, want %v", tc.resource, got, tc.rate)
		}
	}
}

// StatefulShard's two pools share its rate. Flow analysis splits an if on a
// sampled dist 50/50 rather than by the dist's weights (#150), so only the
// total is checked here.
func TestStatefulShardPoolsShareItsRate(t *testing.T) {
	sys := loadAll(t)
	gens := []runtime.GeneratorConfigAPI{{ID: "shard", Component: "p.shard", Method: "Op", Rate: 200}}
	if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
		t.Fatal(err)
	}
	total := 0.0
	for _, pool := range []string{"p.shard.shards", "p.shard.hot"} {
		v, _ := sys.FindComponent(pool).Get("ArrivalRate")
		r, _ := v.Value.(float64)
		total += r
	}
	if math.Abs(total-200) > 2 {
		t.Errorf("shard pools get %v/s together, want 200", total)
	}
}

// TestAppServerSizesItsPoolFromItsParams checks that Instances and Concurrency
// set the pool, so load past Instances × Concurrency / ServiceTime fails.
func TestAppServerSizesItsPoolFromItsParams(t *testing.T) {
	sys := loadAll(t)
	size, _ := sys.FindComponent("p.app.pool").Get("Size")
	if size.String() != "RV(int: 80)" {
		t.Fatalf("p.app.pool Size = %s, want RV(int: 80) (10 instances × 8)", size.String())
	}
	// Capacity is 80 / 20ms = 4000 requests per second.
	for _, tc := range []struct {
		rate float64
		ok   bool
	}{{3000, true}, {5000, false}} {
		gens := []runtime.GeneratorConfigAPI{{ID: "app", Component: "p.app", Method: "Handle", Rate: tc.rate}}
		if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
			t.Fatal(err)
		}
		if ok, _ := call(t, sys, "p.app", "Handle"); ok != tc.ok {
			t.Errorf("at %v/s Handle succeeded = %v, want %v", tc.rate, ok, tc.ok)
		}
	}
}
