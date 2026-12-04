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
		{"p.cdn", "Get", 0.015, "", 0},
		{"p.gateway", "Handle", 0.003, "p.gateway.servers", 100},
		{"p.conns", "Connect", 0, "p.conns.connections", 10},
		{"p.conns", "Push", 0.005, "p.conns.pushers", 100},
		{"p.limiter", "Allow", 0.001, "p.limiter.tokens", 50},
		{"p.dns", "Resolve", 0.001, "p.dns.servers", 100},
		{"p.media", "Forward", 0.002, "p.media.forwarders", 100},
		{"p.kv", "Get", 0.002, "", 0},
		{"p.kv", "Put", 0.005, "", 0},
		{"p.db", "Query", 0.005, "p.db.connections", 120},
		{"p.db", "Transact", 0.020, "", 0},
		{"p.blobs", "Get", 0.040, "p.blobs.requests", 10},
		{"p.nodes", "Read", 0.001, "p.nodes.nodes", 200},
		{"p.nodes", "Write", 0.003, "", 0},
		{"p.search", "Query", 0.020, "p.search.shards", 50},
		{"p.search", "Index", 1, "", 0},
		{"p.geo", "Query", 0.010, "p.geo.nodes", 100},
		{"p.geo", "Update", 0.002, "", 0},
		{"p.vectors", "Query", 0.015, "p.vectors.nodes", 20},
		{"p.series", "Write", 0.001, "p.series.nodes", 105},
		{"p.series", "Query", 0.050, "", 0},
		{"p.olap", "Ingest", 0.005, "", 0},
		{"p.olap", "Query", 0.500, "p.olap.nodes", 2},
		{"p.ranks", "Update", 0.001, "p.ranks.nodes", 100},
		{"p.prefixes", "Lookup", 0.001, "", 0},
		{"p.graph", "Query", 0.020, "p.graph.nodes", 40},
		{"p.graph", "Update", 0.002, "", 0},
		{"p.ids", "Next", 0.011, "p.ids.servers", 100},
		{"p.members", "Heartbeat", 0.001, "", 0},
		{"p.members", "DetectFailure", 5, "", 0},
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

// A pattern with a hot-key pool splits its rate between that pool and its
// shards. Flow analysis splits an if on a sampled dist 50/50 rather than by
// the dist's weights (#150), so only the total is checked here.
func TestHotKeyPoolsShareTheirPatternsRate(t *testing.T) {
	sys := loadAll(t)
	for _, tc := range []struct {
		comp, method string
		pools        []string
	}{
		{"p.shard", "Op", []string{"p.shard.shards", "p.shard.hot"}},
		{"p.kv", "Get", []string{"p.kv.shards", "p.kv.hot"}},
	} {
		gens := []runtime.GeneratorConfigAPI{{ID: "g", Component: tc.comp, Method: tc.method, Rate: 200}}
		if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
			t.Fatal(err)
		}
		total := 0.0
		for _, pool := range tc.pools {
			v, _ := sys.FindComponent(pool).Get("ArrivalRate")
			r, _ := v.Value.(float64)
			total += r
		}
		if math.Abs(total-200) > 2 {
			t.Errorf("%s pools get %v/s together, want 200", tc.comp, total)
		}
	}
}

// TestRateLimiterRejectsPastItsLimit checks that RateLimiter admits load under
// LimitPerWindow / Window (100/s here) and rejects load over it.
func TestRateLimiterRejectsPastItsLimit(t *testing.T) {
	sys := loadAll(t)
	for _, tc := range []struct {
		rate float64
		ok   bool
	}{{50, true}, {150, false}} {
		gens := []runtime.GeneratorConfigAPI{{ID: "limiter", Component: "p.limiter", Method: "Allow", Rate: tc.rate}}
		if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
			t.Fatal(err)
		}
		if ok, _ := call(t, sys, "p.limiter", "Allow"); ok != tc.ok {
			t.Errorf("at %v/s Allow = %v, want %v", tc.rate, ok, tc.ok)
		}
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
