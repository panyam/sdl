package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const regionSDL = leafSDL + `
enum Region { US, EU, AP }
component R {
  param Mix = dist { 60 => Region.US, 30 => Region.EU, 10 => Region.AP }
  uses us = Leaf()
  uses eu = Leaf()
  uses ap = Leaf()
  method Chain() Bool {
    let r = sample dist { 60 => Region.US, 30 => Region.EU, 10 => Region.AP }
    if r == Region.US { return self.us.A() }
    if r == Region.EU { return self.eu.A() }
    return self.ap.A()
  }
  method Else() Bool {
    let r = sample self.Mix
    if r == Region.US {
      return self.us.A()
    } else if r == Region.EU {
      return self.eu.A()
    } else {
      return self.ap.A()
    }
  }
  method NotUS() Bool {
    let r = sample self.Mix
    if r != Region.US { return self.eu.A() }
    return self.us.A()
  }
  method Nested() Bool {
    let r = sample self.Mix
    if r != Region.AP {
      if r == Region.US { self.us.A() }
    }
    return true
  }
}
system S(r R) {}
`

func TestFlowRoutesOnASampledEnum(t *testing.T) {
	for method, want := range map[string]map[string]float64{
		"Chain":  {"r.us.A": 60, "r.eu.A": 30, "r.ap.A": 10},
		"Else":   {"r.us.A": 60, "r.eu.A": 30, "r.ap.A": 10},
		"NotUS":  {"r.us.A": 60, "r.eu.A": 40},
		"Nested": {"r.us.A": 60},
	} {
		t.Run(method, func(t *testing.T) {
			assertRates(t, flowRates(t, regionSDL, "r."+method, 100), want)
		})
	}
}

func TestFlowRoutesOnASampledInt(t *testing.T) {
	src := leafSDL + `
component R {
  uses a = Leaf()
  uses b = Leaf()
  uses c = Leaf()
  method Pick() Bool {
    let pick = sample dist { 1 => 0, 1 => 1, 1 => 2 }
    if pick == 0 { return self.a.A() }
    if pick == 1 { return self.b.A() }
    return self.c.A()
  }
  method Ranged() Bool {
    let k = sample dist { 50 => 0, 50 => 1 .. 3 }
    if k == 0 { return self.a.A() }
    if k == 3 { return self.b.A() }
    return self.c.A()
  }
}
system S(r R) {}
`
	assertRates(t, flowRates(t, src, "r.Pick", 240), map[string]float64{"r.a.A": 80, "r.b.A": 80, "r.c.A": 80})
	// k is 0 half the time and 1, 2 or 3 a sixth of the time each.
	assertRates(t, flowRates(t, src, "r.Ranged", 120), map[string]float64{"r.a.A": 60, "r.b.A": 20, "r.c.A": 40})
}

func TestFlowSplitsOnASampledComponent(t *testing.T) {
	src := leafSDL + `
component R {
  uses a = Leaf()
  uses b = Leaf()
  method Get() Bool {
    let leaf = sample dist { 70 => self.a, 30 => self.b }
    return leaf.A()
  }
}
system S(r R) {}
`
	assertRates(t, flowRates(t, src, "r.Get", 100), map[string]float64{"r.a.A": 70, "r.b.A": 30})

	sys := parseAndLoad(t, src)
	var got []string
	for _, n := range sys.FindComponent("r").NeighborsFromMethod("Get") {
		got = append(got, n.Component.ID()+"."+n.MethodName)
	}
	a, b := sys.FindComponent("r.a"), sys.FindComponent("r.b")
	assert.ElementsMatch(t, []string{a.ID() + ".A", b.ID() + ".A"}, got)
}

func TestFlowSplitsOnASampledRunOfAList(t *testing.T) {
	sys := parseAndLoad(t, `
import ResourcePool from "@stdlib/common.sdl"
component Shard {
  uses cpu = ResourcePool(Size = 1, AvgHoldTime = 10ms)
  method Get() Bool { return self.cpu.Acquire() }
}
component DB {
  uses hot = List[Shard](1)
  uses rest = List[Shard](15)
  method Get() Bool {
    let run = sample dist { 50 => self.hot, 50 => self.rest }
    let s = sample run
    return s.Get()
  }
}
system S(db DB) {}
`)
	runFlows(t, sys, GeneratorConfigAPI{ID: "g", Component: "db", Method: "Get", Rate: 160})
	// The hot shard gets 80/s at 10ms. Each of the other 15 gets 80/15.
	assert.InDelta(t, 0.80, utilizationOf(t, sys, "db.hot.cpu"), 0.01)
	assert.InDelta(t, 80.0/15*0.010, utilizationOf(t, sys, "db.rest.cpu"), 0.005)
}
