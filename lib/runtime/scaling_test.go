package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scalingSDL = `
import ResourcePool from "@stdlib/common.sdl"

component Tier {
  param Instances Int = 1
  param Concurrency Int = 1
  param Headroom Int = self.Instances * 10
  uses pool = ResourcePool(Size = self.Concurrency, Instances = self.Instances, AvgHoldTime = 10ms)
  method Handle() Bool { return self.pool.Acquire() }
}

component Db {
  uses pool = ResourcePool(Size = 2, AvgHoldTime = 10ms)
  method Query() Bool { return self.pool.Acquire() }
}

component App {
  uses db Db
  uses tier = Tier()
  method Handle() Bool {
    let ok = self.tier.Handle()
    if not ok {
      return false
    }
    return self.db.Query()
  }
}

component Arch {
  uses db = Db()
  uses app = App(db = db)
}

component Pools {
  uses one = ResourcePool(Size = 1, AvgHoldTime = 10ms)
  uses split = ResourcePool(Size = 1, Instances = 3, AvgHoldTime = 10ms)
  uses shared = ResourcePool(Size = 3, AvgHoldTime = 10ms)
  method One() Bool { return self.one.Acquire() }
  method Split() Bool { return self.split.Acquire() }
  method Shared() Bool { return self.shared.Acquire() }
}

system S(arch Arch, pools Pools) {}
`

// waitTime is the mean latency of n calls to path.method on one seeded
// evaluator.
func waitTime(t *testing.T, sys *SystemInstance, path, method string, n int) float64 {
	t.Helper()
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	total := 0.0
	for range n {
		var now core.Duration
		_, err := eval.Call(sys.Env.Push(), path, method, &now)
		require.NoError(t, err)
		total += float64(now)
	}
	return total / float64(n)
}

func field(t *testing.T, sys *SystemInstance, path, name string) string {
	t.Helper()
	comp := sys.FindComponent(path)
	require.NotNil(t, comp, path)
	v, ok := comp.Get(name)
	require.True(t, ok, name)
	return v.String()
}

func TestSetReachesTheValuesDerivedFromIt(t *testing.T) {
	sys := parseAndLoad(t, scalingSDL)
	tier := sys.FindComponent("arch.app.tier")
	require.NoError(t, tier.Set("Instances", IntValue(3)))
	assert.Equal(t, "RV(int: 3)", field(t, sys, "arch.app.tier.pool", "Instances"))
	assert.Equal(t, "RV(int: 30)", field(t, sys, "arch.app.tier", "Headroom"))
	assert.Equal(t, "RV(int: 1)", field(t, sys, "arch.app.tier.pool", "Size"))
}

func TestHandSetValueFollowsItsSourceAgain(t *testing.T) {
	sys := parseAndLoad(t, scalingSDL)
	require.NoError(t, sys.FindComponent("arch.app.tier.pool").Set("Instances", IntValue(7)))
	require.NoError(t, sys.FindComponent("arch.app.tier").Set("Instances", IntValue(4)))
	assert.Equal(t, "RV(int: 4)", field(t, sys, "arch.app.tier.pool", "Instances"))
}

func TestInstancesQueueSeparately(t *testing.T) {
	sys := parseAndLoad(t, scalingSDL)
	for path, rate := range map[string]float64{"pools.one": 50, "pools.split": 150, "pools.shared": 150} {
		require.NoError(t, sys.FindComponent(path).SetArrivalRate("Acquire", rate))
	}
	one := waitTime(t, sys, "pools", "One", 4000)
	split := waitTime(t, sys, "pools", "Split", 4000)
	shared := waitTime(t, sys, "pools", "Shared", 4000)
	// Three servers at 150/s each get 50/s, so each waits like one server
	// at 50/s: an M/M/1 at 50% waits 10ms on average. One queue for all
	// three, an M/M/3 at 50%, waits 1.58ms. Acquire draws from 5
	// exponential buckets whose mean is 0.932 of the true wait, so the
	// draws average 9.3ms and 1.47ms.
	assert.InDelta(t, one, split, 0.1*one)
	assert.InDelta(t, 0.0093, split, 0.001)
	assert.InDelta(t, 0.00147, shared, 0.0002)
}

func TestScalingATierLeavesTheSharedDatabaseSaturated(t *testing.T) {
	sys := parseAndLoad(t, scalingSDL)
	gens := []GeneratorConfigAPI{{ID: "g", Component: "arch.app", Method: "Handle", Rate: 150}}
	utilization := func(path string) float64 {
		infos := sys.FindComponent(path).GetUtilizationInfo()
		require.Len(t, infos, 1, path)
		return infos[0].Utilization
	}

	_, err := EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens)
	require.NoError(t, err)
	assert.InDelta(t, 1.5, utilization("arch.app.tier.pool"), 0.01)

	require.NoError(t, sys.FindComponent("arch.app.tier").Set("Instances", IntValue(3)))
	_, err = EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens)
	require.NoError(t, err)
	assert.InDelta(t, 0.5, utilization("arch.app.tier.pool"), 0.01)
	// Every instance queries the one database, so it still sees 150/s on
	// its 2 slots.
	assert.Greater(t, utilization("arch.db.pool"), 0.5)
}
