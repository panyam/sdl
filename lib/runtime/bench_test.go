package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
)

// The benchmarks run the golden workloads: every example system, through the
// same helpers as TestGoldenTraces, so a port of the engine updates both
// together. `make profile` and `make benchcmp` run them (#112).

// BenchmarkCalls times one generator call: a seeded, untraced evaluation of
// the generator's target method.
func BenchmarkCalls(b *testing.B) { benchCalls(b, false) }

// BenchmarkCallsMetrics times the same calls with the system's declared
// metrics watched, as the dashboard runs them. It drops the events: each
// metric reads them on its own goroutine, which a benchmark loop outruns.
func BenchmarkCallsMetrics(b *testing.B) { benchCalls(b, true) }

type droppedMetrics struct{ *MetricTracer }

func (droppedMetrics) Exit(core.Duration, core.Duration, *ComponentInstance, *ir.Method, Value, error) {
}

func benchCalls(b *testing.B, metrics bool) {
	defer QuietTest(b)()
	for _, ex := range exampleFiles(b) {
		fi, names := loadExample(b, ex.file)
		for _, sysName := range names {
			sys := newExampleSystem(b, fi, sysName)
			var tracer Tracer
			if metrics {
				mt := NewMetricTracer(sys, nil)
				b.Cleanup(mt.Clear)
				for _, m := range sys.Metrics {
					if m.MetricType != MetricUtilization {
						if err := mt.AddMetric(&Metric{MetricConfig: m.MetricConfig}); err != nil {
							b.Fatal(err)
						}
					}
				}
				tracer = droppedMetrics{mt}
			}
			for _, gen := range sys.Generators {
				b.Run(ex.name+"/"+gen.Name, func(b *testing.B) {
					eval := NewSimpleEvalWithSeed(sys.File, tracer, goldenSeed)
					env := sys.Env.Push()
					b.ReportAllocs()
					for b.Loop() {
						var currTime core.Duration
						eval.CallPath(env, gen.Component, gen.Method, &currTime)
					}
				})
			}
		}
	}
}

// BenchmarkFlows times one run of the default flow strategy over a system's
// generators.
func BenchmarkFlows(b *testing.B) {
	defer QuietTest(b)()
	for _, ex := range exampleFiles(b) {
		fi, names := loadExample(b, ex.file)
		for _, sysName := range names {
			sys := newExampleSystem(b, fi, sysName)
			gens := generatorConfigs(sys)
			if len(gens) == 0 {
				continue
			}
			b.Run(ex.name+"/"+sysName, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkLoad times loading an example from source and initializing each of
// its systems.
func BenchmarkLoad(b *testing.B) {
	defer QuietTest(b)()
	for _, ex := range exampleFiles(b) {
		_, names := loadExample(b, ex.file)
		if len(names) == 0 {
			continue
		}
		b.Run(ex.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				fi, names := loadExample(b, ex.file)
				for _, sysName := range names {
					newExampleSystem(b, fi, sysName)
				}
			}
		})
	}
}
