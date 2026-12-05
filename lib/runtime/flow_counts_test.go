package runtime

import (
	"math"
	"testing"
)

// flowRates solves flows for one generator on the system's first parameter
// and returns the rate each "path.Method" receives.
func flowRates(t *testing.T, src, target string, rate float64) map[string]float64 {
	t.Helper()
	sys := parseAndLoad(t, src)
	gens := []GeneratorConfigAPI{{ID: "g", Component: target[:lastDot(target)], Method: target[lastDot(target)+1:], Rate: rate}}
	res, err := EvaluateFlowStrategy(GetDefaultFlowStrategy(), sys, gens)
	if err != nil {
		t.Fatal(err)
	}
	return res.Flows.ComponentRates
}

func lastDot(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}

func assertRates(t *testing.T, rates map[string]float64, want map[string]float64) {
	t.Helper()
	for k, w := range want {
		if got := rates[k]; math.Abs(got-w) > 0.01*math.Max(w, 1) {
			t.Errorf("%s = %.3f, want %.3f (all rates: %v)", k, got, w, rates)
		}
	}
}

const leafSDL = `
component Leaf {
  method A() Bool { return true }
  method B() Bool { return true }
}
`

func TestFlowMultipliesLoopsByTheirExpectedCount(t *testing.T) {
	src := leafSDL + `
component Fanout {
  uses leaf = Leaf()
  param Size = dist { 0.5 => 1  0.4 => 10  0.1 => 100 }
  param Count = 3
  method Send() Bool {
    let n = sample self.Size
    for n { self.leaf.A() }
    return true
  }
  method Fixed() Bool {
    for self.Count { self.leaf.B() }
    return true
  }
}
system S(f Fanout) {}
`
	assertRates(t, flowRates(t, src, "f.Send", 10), map[string]float64{"f.leaf.A": 145})
	assertRates(t, flowRates(t, src, "f.Fixed", 10), map[string]float64{"f.leaf.B": 30})
}

func TestFlowCountsCallsInsideGo(t *testing.T) {
	src := leafSDL + `
component Scatter {
  uses leaf = Leaf()
  param Shards = 4
  method Query() Bool {
    let f = gobatch self.Shards {
      return self.leaf.A()
    }
    let one = go {
      return self.leaf.B()
    }
    return true
  }
}
system S(s Scatter) {}
`
	assertRates(t, flowRates(t, src, "s.Query", 10), map[string]float64{"s.leaf.A": 40, "s.leaf.B": 10})
}

func TestFlowSplitsOnASampledDistByItsWeights(t *testing.T) {
	src := leafSDL + `
component Shard {
  uses leaf = Leaf()
  param HotKeyShare = 0.25
  method Op() Bool {
    let isHot = sample dist {
      self.HotKeyShare => true
      1.0 - self.HotKeyShare => false
    }
    if isHot { self.leaf.A() } else { self.leaf.B() }
    if not isHot { self.leaf.B() }
    return true
  }
}
system S(s Shard) {}
`
	assertRates(t, flowRates(t, src, "s.Op", 200), map[string]float64{"s.leaf.A": 50, "s.leaf.B": 300})
}

func TestFlowFollowsCallsToTheComponentsOwnMethods(t *testing.T) {
	src := leafSDL + `
component Store {
  uses leaf = Leaf()
  method acquire() Bool { return self.leaf.A() }
  method Get() Bool {
    let ok = self.acquire()
    return ok
  }
}
system S(s Store) {}
`
	assertRates(t, flowRates(t, src, "s.Get", 20), map[string]float64{"s.leaf.A": 20})
}

func TestFlowCountsRetries(t *testing.T) {
	src := leafSDL + `
component Client {
  uses leaf = Leaf()
  method Bounded() Bool {
    for 3 {
      let ok = sample dist { 0.5 => true  0.5 => false }
      if ok {
        self.leaf.A()
        return true
      }
      self.leaf.B()
    }
    return false
  }
  param Retry = dist { 0.75 => true  0.25 => false }
  method UntilSuccess() Bool {
    self.leaf.A()
    for sample self.Retry {
      self.leaf.A()
    }
    return true
  }
}
system S(c Client) {}
`
	// Bounded: success on try i has chance 0.5^i, so A gets 0.875 calls per
	// request and B gets one per failed try, 0.5 + 0.25 + 0.125.
	assertRates(t, flowRates(t, src, "c.Bounded", 100), map[string]float64{"c.leaf.A": 87.5, "c.leaf.B": 87.5})
	// UntilSuccess: 1/0.25 = 4 tries, the first before the loop.
	assertRates(t, flowRates(t, src, "c.UntilSuccess", 100), map[string]float64{"c.leaf.A": 400})
}

func TestFlowStopsCountingAfterAReturn(t *testing.T) {
	src := leafSDL + `
component Cache {
  uses leaf = Leaf()
  method Get() Bool {
    let hit = sample dist { 0.8 => true  0.2 => false }
    if hit {
      return true
    }
    self.leaf.A()
    return true
  }
}
system S(c Cache) {}
`
	assertRates(t, flowRates(t, src, "c.Get", 100), map[string]float64{"c.leaf.A": 20})
}
