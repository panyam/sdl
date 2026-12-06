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
		{"p.kv", "Get", 0.002, "p.kv.shards", 350}, // 200 reads from 1 replica, 50 writes to 3
		{"p.kv", "Put", 0.005, "", 0},
		{"p.db", "Query", 0.005, "p.db.connections", 120},
		{"p.db", "Transact", 0.020, "", 0},
		{"p.blobs", "Get", 0.040, "p.blobs.requests", 10},
		{"p.nodes", "Read", 0.001, "p.nodes.nodes", 500}, // 100 reads from 2 replicas, 100 writes to 3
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
		{"p.fanout", "Send", 0.005, "p.fanout.writers", 145},
		{"p.pubsub", "Publish", 0.007, "p.pubsub.deliverers", 200},
		{"p.relays", "Broadcast", 0.060, "p.relays.sends", 2000},
		{"p.workflows", "Run", 0.275, "p.workflows.workers", 50},
		{"p.router", "Route", 0.006, "p.router.copies", 460}, // 100 routes to 3 replicas, 10 scatters to 16 shards
		{"p.router", "Scatter", 0.006, "", 0},
		{"p.coord", "Write", 0.010, "p.coord.replicas", 100},
		{"p.coord", "Read", 0.001, "p.coord.leader", 100},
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

// A pattern with a hot-key pool sends HotKeyShare of its rate to the hot
// pool and the rest to its shards.
func TestHotKeyPoolsSplitByHotKeyShare(t *testing.T) {
	sys := loadAll(t)
	for _, tc := range []struct {
		comp, method, shards, hot string
	}{
		{"p.shard", "Op", "p.shard.shards", "p.shard.hot"},
		{"p.kv", "Get", "p.kv.shards", "p.kv.hot"},
	} {
		for _, share := range []float64{0, 0.25} {
			sys.FindComponent(tc.comp).Set("HotKeyShare", runtime.FloatValue(share))
			gens := []runtime.GeneratorConfigAPI{{ID: "g", Component: tc.comp, Method: tc.method, Rate: 200}}
			if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
				t.Fatal(err)
			}
			for pool, want := range map[string]float64{tc.hot: 200 * share, tc.shards: 200 * (1 - share)} {
				v, _ := sys.FindComponent(pool).Get("ArrivalRate")
				got, _ := v.Value.(float64)
				if math.Abs(got-want) > 2 {
					t.Errorf("HotKeyShare %v: %s gets %v/s, want %v", share, pool, got, want)
				}
			}
		}
	}
}

// TestFlowCountsRetriedWorkflowSteps checks that a step failing with chance
// f runs 1/(1-f) times on average.
func TestFlowCountsRetriedWorkflowSteps(t *testing.T) {
	sys := loadAll(t)
	sys.FindComponent("p.workflows").Set("StepFailure", runtime.FloatValue(0.5))
	gens := []runtime.GeneratorConfigAPI{{ID: "g", Component: "p.workflows", Method: "Run", Rate: 10}}
	if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
		t.Fatal(err)
	}
	v, _ := sys.FindComponent("p.workflows.workers").Get("ArrivalRate")
	if got, _ := v.Value.(float64); math.Abs(got-100) > 1 {
		t.Errorf("workers get %v/s, want 100 (10/s, 5 steps, 2 tries each)", got)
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
	pool := sys.FindComponent("p.app.pool")
	size, _ := pool.Get("Size")
	instances, _ := pool.Get("Instances")
	if size.String() != "RV(int: 8)" || instances.String() != "RV(int: 10)" {
		t.Fatalf("p.app.pool Size = %s, Instances = %s, want 8 slots on each of 10 instances", size.String(), instances.String())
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

// meanLatency averages the latency of calls run with seeds 1 to n.
func meanLatency(t *testing.T, sys *runtime.SystemInstance, comp, method string, n int) float64 {
	t.Helper()
	total := 0.0
	for seed := int64(1); seed <= int64(n); seed++ {
		eval := runtime.NewSimpleEvalWithSeed(sys.File, nil, seed)
		var tm core.Duration
		if _, err := eval.Call(sys.Env.Push(), comp, method, &tm); err != nil {
			t.Fatalf("%s.%s: %v", comp, method, err)
		}
		total += float64(tm)
	}
	return total / float64(n)
}

func arrivalRate(sys *runtime.SystemInstance, path string) float64 {
	v, _ := sys.FindComponent(path).Get("ArrivalRate")
	got, _ := v.Value.(float64)
	return got
}

// At 1000/s a batch of 16 fills in 15ms, before the 20ms timeout, so the
// devices see 1000/16 acquires a second and a request waits 7.5ms on average
// for its batch.
func TestModelServerAcquiresOncePerBatch(t *testing.T) {
	sys := loadAll(t)
	batcher := sys.FindComponent("p.model.batcher")
	batcher.Set("BatchSize", runtime.IntValue(16))
	batcher.Set("Timeout", runtime.FloatValue(0.020))
	gens := []runtime.GeneratorConfigAPI{{ID: "g", Component: "p.model", Method: "Infer", Rate: 1000}}
	if _, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens); err != nil {
		t.Fatal(err)
	}
	if got := arrivalRate(sys, "p.model.batcher"); math.Abs(got-1000) > 10 {
		t.Errorf("batcher gets %v/s, want 1000", got)
	}
	if got := arrivalRate(sys, "p.model.devices"); math.Abs(got-62.5) > 1 {
		t.Errorf("devices get %v/s, want 62.5", got)
	}
	// Each of the 4 devices gets 62.5/4 batches a second on 8 slots: an
	// M/M/8 queue at 59% that waits 11.4ms on average (#224).
	if got := meanLatency(t, sys, "p.model", "Infer", 200); got < 0.313 || got > 0.324 {
		t.Errorf("Infer takes %.6fs on average, want 0.300s plus about 7.5ms of batching and 11.4ms of queueing", got)
	}
}

// Batched calls its target through the BatchTarget interface. At 100/s a
// batch gathers 1 per 10ms timeout, so Gpu.Process runs at 100/s; at 2000/s a
// batch of 8 fills first, so it runs at 250/s.
func TestBatchedRunsItsTargetOncePerBatch(t *testing.T) {
	sys := loadAll(t)
	for _, tc := range []struct{ rate, want float64 }{{100, 100}, {2000, 250}} {
		gens := []runtime.GeneratorConfigAPI{{ID: "g", Component: "p.batched", Method: "Submit", Rate: tc.rate}}
		res, err := runtime.EvaluateFlowStrategy(runtime.GetDefaultFlowStrategy(), sys, gens)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Flows.ComponentRates["p.gpu.Process"]; math.Abs(got-tc.want) > 0.01*tc.want {
			t.Errorf("at %v/s, Gpu.Process runs %v/s, want %v (rates: %v)", tc.rate, got, tc.want, res.Flows.ComponentRates)
		}
	}
	if ok, latency := call(t, sys, "p.batched", "Submit"); !ok || latency < 0.050 {
		t.Errorf("Submit = %v in %.6fs, want true in at least Gpu's 50ms", ok, latency)
	}
}
