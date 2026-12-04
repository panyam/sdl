package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
)

// The benchmarks run the golden workloads: every example system, through the
// same helpers as TestGoldenTraces, so a port of the engine updates both
// together. `make profile` and `make benchcmp` run them (#112).

// BenchmarkCalls times one generator call: a seeded, untraced evaluation of
// the generator's target method.
func BenchmarkCalls(b *testing.B) {
	defer QuietTest(b)()
	for _, ex := range exampleFiles(b) {
		fi, names := loadExample(b, ex.file)
		for _, sysName := range names {
			sys := newExampleSystem(b, fi, sysName)
			for _, gen := range sys.Generators {
				b.Run(ex.name+"/"+gen.Name, func(b *testing.B) {
					eval := NewSimpleEvalWithSeed(sys.File, nil, goldenSeed)
					env := sys.Env.Push()
					call := generatorCall(gen)
					b.ReportAllocs()
					for b.Loop() {
						var currTime core.Duration
						eval.Eval(call, env, &currTime)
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
