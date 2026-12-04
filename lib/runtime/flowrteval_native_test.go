package runtime

import (
	"math"
	"testing"

	"github.com/panyam/sdl/lib/components"
	compdecl "github.com/panyam/sdl/lib/components/decl"
)

func nativeInstance(id string, native NativeObject) *ComponentInstance {
	return &ComponentInstance{
		ObjectInstance: ObjectInstance{IsNative: true, NativeInstance: native},
		id:             id,
	}
}

func TestFlowEvalRuntimeNatives(t *testing.T) {
	t.Run("ResourcePool has no outflows", func(t *testing.T) {
		pool := compdecl.NewResourcePool("testpool")
		pool.Wrapped.Size = 5
		pool.Wrapped.ArrivalRate = 1e-9
		pool.Wrapped.AvgHoldTime = 0.02
		pool.Wrapped.Init()
		compInst := nativeInstance("testpool", pool)

		for _, rate := range []float64{10.0, 50.0, 100.0, 200.0} {
			flows := FlowEvalRuntime(compInst, "Acquire", rate, NewFlowScope(nil))
			if total := flows.GetTotalRate(); total != 0 {
				t.Errorf("rate %f: total outflow = %f, want 0", rate, total)
			}
		}
	})

	t.Run("native outflows scale with the input rate", func(t *testing.T) {
		mockFlows := map[string]float64{"db.Query": 0.8, "cache.Get": 0.2}
		compInst := nativeInstance("service", compdecl.NewMockFlowComponent("service", mockFlows))
		scope := NewFlowScope(nil)
		scope.SysEnv.Set("db", Value{Value: nativeInstance("db", compdecl.NewMockFlowComponent("db", map[string]float64{}))})
		scope.SysEnv.Set("cache", Value{Value: nativeInstance("cache", compdecl.NewMockFlowComponent("cache", map[string]float64{}))})

		inputRate := 100.0
		flows := FlowEvalRuntime(compInst, "Process", inputRate, scope)
		if total := flows.GetTotalRate(); math.Abs(total-inputRate) > 1e-9 {
			t.Errorf("total outflow = %f, want %f", total, inputRate)
		}
		pattern := compInst.GetFlowPattern("Process", inputRate)
		for target, fraction := range mockFlows {
			if got, want := pattern.Outflows[target], inputRate*fraction; math.Abs(got-want) > 1e-9 {
				t.Errorf("flow to %s = %f, want %f", target, got, want)
			}
		}
	})

	t.Run("system solve carries A's rate to B", func(t *testing.T) {
		compA := nativeInstance("compA", compdecl.NewMockFlowComponent("compA", map[string]float64{"compB.Process": 1.0}))
		compB := nativeInstance("compB", compdecl.NewMockFlowComponent("compB", map[string]float64{}))
		scope := NewFlowScope(nil)
		scope.SysEnv.Set("compA", Value{Value: compA})
		scope.SysEnv.Set("compB", Value{Value: compB})

		result := SolveSystemFlowsRuntime([]GeneratorEntryPointRuntime{
			{Component: compA, Method: "Process", Rate: 50.0, GeneratorID: "gen1"},
		}, scope)
		if got := result.GetRate(compA, "Process"); math.Abs(got-50.0) > 0.1 {
			t.Errorf("compA rate = %f, want ~50", got)
		}
		if got := result.GetRate(compB, "Process"); math.Abs(got-50.0) > 0.1 {
			t.Errorf("compB rate = %f, want ~50", got)
		}
	})
}

// TestFlowAnalyzableInterface tests the FlowAnalyzable implementations
func TestFlowAnalyzableInterface(t *testing.T) {
	// Test ResourcePool FlowAnalyzable
	pool := &components.ResourcePool{
		Name:        "testPool",
		Size:        5,
		ArrivalRate: 1e-9,
		AvgHoldTime: 0.02, // 20ms
	}
	pool.Init()

	// Test under normal load
	pattern := pool.GetFlowPattern("Acquire", 50.0)
	t.Logf("ResourcePool under normal load (50 RPS):")
	t.Logf("  Success Rate: %.3f", pattern.SuccessRate)
	t.Logf("  Service Time: %.3fs", pattern.ServiceTime)

	if pattern.SuccessRate < 0.9 {
		t.Error("Expected high success rate under normal load")
	}

	// Test under high load (should trigger back-pressure)
	patternHigh := pool.GetFlowPattern("Acquire", 500.0)
	t.Logf("ResourcePool under high load (500 RPS):")
	t.Logf("  Success Rate: %.3f", patternHigh.SuccessRate)
	t.Logf("  Service Time: %.3fs", patternHigh.ServiceTime)

	if patternHigh.SuccessRate >= pattern.SuccessRate {
		t.Error("Expected success rate degradation under high load")
	}

	// Test MM1Queue FlowAnalyzable
	queue := &components.MM1Queue{
		Name:           "testQueue",
		ArrivalRate:    1e-9,
		AvgServiceTime: 0.01, // 10ms
	}
	queue.Init()

	// Test under stable load
	queuePattern := queue.GetFlowPattern("Dequeue", 50.0)
	t.Logf("MM1Queue under stable load (50 RPS):")
	t.Logf("  Success Rate: %.3f", queuePattern.SuccessRate)
	t.Logf("  Service Time: %.3fs", queuePattern.ServiceTime)

	if queuePattern.SuccessRate < 0.9 {
		t.Error("Expected high success rate under stable load")
	}

	// Test under overload (should be unstable)
	queuePatternUnstable := queue.GetFlowPattern("Dequeue", 200.0) // > 100 RPS = unstable
	t.Logf("MM1Queue under overload (200 RPS):")
	t.Logf("  Success Rate: %.3f", queuePatternUnstable.SuccessRate)
	t.Logf("  Service Time: %.3fs", queuePatternUnstable.ServiceTime)

	if queuePatternUnstable.SuccessRate >= queuePattern.SuccessRate {
		t.Error("Expected success rate degradation under overload")
	}

	t.Logf("✓ FlowAnalyzable interface working correctly")
}
