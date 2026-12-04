package runtime

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/core"
)

var updateGoldens = flag.Bool("update", false, "rewrite the golden files under testdata/golden")

const (
	goldenSeed  = 1
	goldenCalls = 20
)

// TestGoldenTraces pins the engine's behavior for every example system. A
// golden may change only when the PR says why (#113).
func TestGoldenTraces(t *testing.T) {
	found := 0
	for _, ex := range exampleFiles(t) {
		out := goldenTrace(t, ex.file)
		if out == "" {
			continue
		}
		found++
		t.Run(ex.name, func(t *testing.T) {
			checkGolden(t, filepath.Join("testdata", "golden", ex.name+".trace"), out)
		})
	}
	if found == 0 {
		t.Fatal("no example systems found")
	}
}

type example struct{ name, file string }

// exampleFiles lists every example .sdl file, sorted, each named by its path
// under examples/ with separators turned into underscores (uber/modern.sdl
// is uber_modern). The goldens and the benchmarks run over the same list.
func exampleFiles(tb testing.TB) (out []example) {
	files, err := filepath.Glob("../../examples/*/*.sdl")
	if err != nil {
		tb.Fatal(err)
	}
	top, _ := filepath.Glob("../../examples/*.sdl")
	files = append(files, top...)
	sort.Strings(files)
	for _, file := range files {
		rel, _ := filepath.Rel("../../examples", file)
		name := strings.ReplaceAll(strings.TrimSuffix(rel, ".sdl"), string(filepath.Separator), "_")
		out = append(out, example{name, file})
	}
	return out
}

// loadExample loads file and returns it with its system names, sorted.
func loadExample(tb testing.TB, file string) (*FileInstance, []string) {
	rt := NewRuntime(newTestLoader().FileSource())
	fi, err := rt.LoadFile(file)
	if err != nil || fi == nil {
		tb.Fatalf("loading %s: %v", file, err)
	}
	systems, err := fi.Decl.GetSystems()
	if err != nil {
		tb.Fatalf("systems in %s: %v", file, err)
	}
	var names []string
	for name := range systems {
		names = append(names, name)
	}
	sort.Strings(names)
	return fi, names
}

// newExampleSystem initializes a system from loadExample.
func newExampleSystem(tb testing.TB, fi *FileInstance, name string) *SystemInstance {
	sys, _ := fi.NewSystem(name, true)
	if sys == nil {
		tb.Fatalf("system %s in %s did not initialize", name, fi.Decl.FullPath)
	}
	return sys
}

// generatorCall builds the call a generator makes on each tick.
func generatorCall(gen *Generator) *CallExpr {
	return &CallExpr{Function: buildMemberAccessExpr(append(strings.Split(gen.Component, "."), gen.Method))}
}

// generatorConfigs gives the flow solver the system's generators and rates.
func generatorConfigs(sys *SystemInstance) (gens []GeneratorConfigAPI) {
	for _, gen := range sys.Generators {
		gens = append(gens, GeneratorConfigAPI{ID: gen.Name, Component: gen.Component, Method: gen.Method, Rate: gen.RPS()})
	}
	return gens
}

// goldenTrace runs every generator target of every system in file, serially
// and with a fixed seed, and returns the trace, the return values and the
// flow rates as text. It returns "" for a file with no systems.
func goldenTrace(t *testing.T, file string) string {
	defer QuietTest(t)()
	fi, names := loadExample(t, file)

	var b strings.Builder
	for _, sysName := range names {
		sys := newExampleSystem(t, fi, sysName)
		fmt.Fprintf(&b, "system %s seed=%d calls=%d\n", sysName, goldenSeed, goldenCalls)
		for _, gen := range sys.Generators {
			writeGeneratorTrace(&b, sys, gen)
		}
		writeFlowRates(&b, sys, generatorConfigs(sys))
	}
	return b.String()
}

func writeGeneratorTrace(b *strings.Builder, sys *SystemInstance, gen *Generator) {
	fmt.Fprintf(b, "\ngenerator %s %s.%s\n", gen.Name, gen.Component, gen.Method)
	tracer := NewExecutionTracer()
	eval := NewSimpleEvalWithSeed(sys.File, tracer, goldenSeed)
	env := sys.Env.Push()
	for i := range goldenCalls {
		var currTime core.Duration
		call := generatorCall(gen)
		start := len(tracer.Events)
		res, _ := eval.Eval(call, env, &currTime)
		fmt.Fprintf(b, "call %d ret=%s t=%v\n", i, res.String(), currTime)
		for _, ev := range tracer.Events[start:] {
			writeEvent(b, ev)
		}
	}
	for _, err := range eval.Errors {
		fmt.Fprintf(b, "error %v\n", err)
	}
}

func writeEvent(b *strings.Builder, ev *TraceEvent) {
	fmt.Fprintf(b, "  %d<%d %s %s.%s ts=%v", ev.ID, ev.ParentID, ev.Kind, ev.ComponentName, ev.MethodName, ev.Timestamp)
	if ev.Kind == EventExit {
		fmt.Fprintf(b, " dur=%v", ev.Duration)
	}
	if len(ev.Arguments) > 0 {
		fmt.Fprintf(b, " args=%s", strings.Join(ev.Arguments, ","))
	}
	if ev.ReturnValue != "" {
		fmt.Fprintf(b, " ret=%s", ev.ReturnValue)
	}
	if ev.ErrorMessage != "" {
		fmt.Fprintf(b, " err=%s", ev.ErrorMessage)
	}
	b.WriteString("\n")
}

func writeFlowRates(b *strings.Builder, sys *SystemInstance, gens []GeneratorConfigAPI) {
	b.WriteString("\nflows\n")
	if len(gens) == 0 {
		return
	}
	res, err := EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens)
	if err != nil {
		fmt.Fprintf(b, "error %v\n", err)
		return
	}
	fmt.Fprintf(b, "status=%s iterations=%d\n", res.Status, res.Iterations)
	var rates []string
	for k, v := range res.Flows.ComponentRates {
		rates = append(rates, fmt.Sprintf("rate %s %.6g", k, v))
	}
	sort.Strings(rates)
	var edges []string
	for _, e := range res.Flows.Edges {
		edges = append(edges, fmt.Sprintf("edge %s.%s -> %s.%s %.6g", e.From.Component, e.From.Method, e.To.Component, e.To.Method, e.Rate))
	}
	sort.Strings(edges)
	for _, line := range append(rates, edges...) {
		b.WriteString(line + "\n")
	}
}

func checkGolden(t *testing.T, path, got string) {
	t.Helper()
	if *updateGoldens {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./lib/runtime -run Golden -update to create it)", err)
	}
	if string(want) == got {
		return
	}
	wl, gl := strings.Split(string(want), "\n"), strings.Split(got, "\n")
	n := len(wl)
	if len(gl) > n {
		n = len(gl)
	}
	for i := 0; i < n; i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			t.Fatalf("%s differs first at line %d\nwant: %s\ngot:  %s\n(if the change is intended, rerun with -update and say why in the PR)", path, i+1, w, g)
		}
	}
}
