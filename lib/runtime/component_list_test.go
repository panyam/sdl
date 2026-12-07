package runtime

import (
	"testing"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const listSDL = `
import ResourcePool, WaitAll, HttpStatusCode, delay from "@stdlib/common.sdl"

component Shard {
  method Read() HttpStatusCode {
    delay(sample 1ms .. 20ms)
    return HttpStatusCode.Ok
  }
}

component Search {
  param N Int = 1
  uses shards = List[Shard](self.N)
  method Query() Bool {
    let reads = gobatch s in self.shards {
      return s.Read()
    }
    let done = wait reads using WaitAll(HttpStatusCode.Ok)
    return done == HttpStatusCode.Ok
  }
}

component Coordinator {
  uses pool = ResourcePool(Size = 1, AvgHoldTime = 2ms)
  method Check() Bool { return self.pool.Acquire() }
}

component Box {
  param HoldTime Float = 10ms
  uses cpu = ResourcePool(Size = 1, AvgHoldTime = self.HoldTime)
  uses disk = ResourcePool(Size = 1, AvgHoldTime = 5ms)
  method Handle() Bool {
    let ok = self.cpu.Acquire()
    if not ok { return false }
    return self.disk.Acquire()
  }
  method Write() Bool { return self.disk.Acquire() }
}

component Worker {
  uses coord Coordinator
  uses cpu = ResourcePool(Size = 1, AvgHoldTime = 10ms)
  method Handle() Bool {
    let ok = self.cpu.Acquire()
    if not ok { return false }
    return self.coord.Check()
  }
}

component Hand {
  uses a = Box()
  uses b = Box()
  uses c = Box()
  method Handle() Bool {
    let toA = sample dist { 1 => true, 2 => false }
    if toA { return self.a.Handle() }
    let toB = sample dist { 1 => true, 1 => false }
    if toB { return self.b.Handle() }
    return self.c.Handle()
  }
}

component Farm {
  param N Int = 3
  uses boxes = List[Box](self.N, HoldTime = 10ms)
  uses log = ResourcePool(Size = 4, AvgHoldTime = 1ms)
  method Handle() Bool {
    let box = sample self.boxes
    return box.Handle()
  }
  method WriteAll() Bool {
    for b in self.boxes {
      b.Write()
      self.log.Acquire()
    }
    return true
  }
  method Size() Int { return len(self.boxes) }
}

component Cluster {
  param N Int = 2
  uses coord Coordinator
  uses workers = List[Worker](self.N, coord = coord)
  method Handle() Bool {
    let w = sample self.workers
    return w.Handle()
  }
}

component Front {
  uses boxes List[Box]
  method Handle() Bool {
    let box = sample self.boxes
    return box.Handle()
  }
}

component Arch {
  uses shared = List[Box](4)
  uses front = Front(boxes = shared)
  uses hand = Hand()
  uses farm = Farm()
  uses coord = Coordinator()
  uses cluster = Cluster(coord = coord)
  uses search = Search()
}

system S(arch Arch) {}
`

func utilizationOf(t *testing.T, sys *SystemInstance, path string) float64 {
	t.Helper()
	comp := sys.FindComponent(path)
	require.NotNil(t, comp, path)
	infos := comp.GetUtilizationInfo()
	require.Len(t, infos, 1, path)
	return infos[0].Utilization
}

func runFlows(t *testing.T, sys *SystemInstance, gens ...GeneratorConfigAPI) {
	t.Helper()
	_, err := EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens)
	require.NoError(t, err)
}

func TestListOfBoxesMatchesHandWiredCopies(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	runFlows(t, sys,
		GeneratorConfigAPI{ID: "h", Component: "arch.hand", Method: "Handle", Rate: 240},
		GeneratorConfigAPI{ID: "f", Component: "arch.farm", Method: "Handle", Rate: 240})

	// Each of 3 boxes gets 80/s: its 10ms cpu is 80% busy, its 5ms disk 40%.
	assert.InDelta(t, 0.80, utilizationOf(t, sys, "arch.hand.a.cpu"), 0.01)
	assert.InDelta(t, 0.40, utilizationOf(t, sys, "arch.hand.a.disk"), 0.01)
	assert.InDelta(t, 0.80, utilizationOf(t, sys, "arch.farm.boxes.cpu"), 0.01)
	assert.InDelta(t, 0.40, utilizationOf(t, sys, "arch.farm.boxes.disk"), 0.01)

	hand := waitTime(t, sys, "arch.hand", "Handle", 4000)
	farm := waitTime(t, sys, "arch.farm", "Handle", 4000)
	assert.InDelta(t, hand, farm, 0.1*hand)
	assert.Less(t, farm, 0.1, "a list of 3 shouldn't saturate at 240/s")
}

func TestForInGivesEveryItemTheCall(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	runFlows(t, sys, GeneratorConfigAPI{ID: "w", Component: "arch.farm", Method: "WriteAll", Rate: 40})

	// Every box writes once per request, so each disk sees 40/s at 5ms.
	assert.InDelta(t, 0.20, utilizationOf(t, sys, "arch.farm.boxes.disk"), 0.01)
	// The log is called once per box, 3 x 40/s at 1ms over 4 slots.
	assert.InDelta(t, 0.03, utilizationOf(t, sys, "arch.farm.log"), 0.005)
}

func TestLenGivesTheCount(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	var now core.Duration
	v, err := eval.Call(sys.Env.Push(), "arch.farm", "Size", &now)
	require.NoError(t, err)
	n, err := v.GetInt()
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
}

func TestSettingTheCountMovesUtilization(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	gen := GeneratorConfigAPI{ID: "f", Component: "arch.farm", Method: "Handle", Rate: 240}
	runFlows(t, sys, gen)
	assert.InDelta(t, 0.80, utilizationOf(t, sys, "arch.farm.boxes.cpu"), 0.01)

	require.NoError(t, sys.FindComponent("arch.farm").Set("N", IntValue(6)))
	runFlows(t, sys, gen)
	assert.InDelta(t, 0.40, utilizationOf(t, sys, "arch.farm.boxes.cpu"), 0.01)
}

func TestASharedCoordinatorStopsScaling(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	gen := GeneratorConfigAPI{ID: "c", Component: "arch.cluster", Method: "Handle", Rate: 150}
	runFlows(t, sys, gen)
	assert.InDelta(t, 0.75, utilizationOf(t, sys, "arch.cluster.workers.cpu"), 0.01)
	assert.InDelta(t, 0.30, utilizationOf(t, sys, "arch.coord.pool"), 0.01)

	// More workers lower each one's load, but every worker checks in with
	// the one coordinator, so its load stays where it was.
	require.NoError(t, sys.FindComponent("arch.cluster").Set("N", IntValue(6)))
	runFlows(t, sys, gen)
	assert.InDelta(t, 0.25, utilizationOf(t, sys, "arch.cluster.workers.cpu"), 0.01)
	assert.InDelta(t, 0.30, utilizationOf(t, sys, "arch.coord.pool"), 0.01)
}

func TestGobatchInWaitsForTheSlowestItem(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	one := waitTime(t, sys, "arch.search", "Query", 2000)
	require.NoError(t, sys.FindComponent("arch.search").Set("N", IntValue(8)))
	eight := waitTime(t, sys, "arch.search", "Query", 2000)
	// One shard waits 10.5ms on average. The slowest of 8 uniform draws
	// over 1..20ms averages 1 + 19 * 8/9, about 17.9ms.
	assert.InDelta(t, 0.0105, one, 0.001)
	assert.InDelta(t, 0.0179, eight, 0.0015)
}

func TestAWiredListSplitsLikeAnOwnedOne(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	runFlows(t, sys, GeneratorConfigAPI{ID: "f", Component: "arch.front", Method: "Handle", Rate: 240})
	// Front picks one of the 4 boxes Arch built, so each gets 60/s.
	assert.InDelta(t, 0.60, utilizationOf(t, sys, "arch.shared.cpu"), 0.01)
	assert.InDelta(t, 0.60, utilizationOf(t, sys, "arch.front.boxes.cpu"), 0.01)
}

func TestAGeneratorOnAListSpreadsOverItsItems(t *testing.T) {
	sys := parseAndLoad(t, listSDL)
	runFlows(t, sys, GeneratorConfigAPI{ID: "b", Component: "arch.farm.boxes", Method: "Handle", Rate: 240})
	assert.InDelta(t, 0.80, utilizationOf(t, sys, "arch.farm.boxes.cpu"), 0.01)
}

func TestAForOverZeroRunsNoPasses(t *testing.T) {
	sys := parseAndLoad(t, `
component Loop {
  param N Int = 0
  method Count() Int {
    for self.N { return 1 }
    return 0
  }
}
system S(l Loop) {}
`)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	var now core.Duration
	done := make(chan Value, 1)
	go func() {
		v, _ := eval.Call(sys.Env.Push(), "l", "Count", &now)
		done <- v
	}()
	select {
	case v := <-done:
		n, err := v.GetInt()
		require.NoError(t, err)
		assert.Equal(t, int64(0), n)
	case <-time.After(2 * time.Second):
		t.Fatal("for over 0 never stopped")
	}
}
