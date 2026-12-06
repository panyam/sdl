package runtime

import (
	"math"
	"testing"
)

const guardSDL = `
component Leaf {
  method Handle() Bool { return true }
  method Query() Bool { return true }
}

component Front {
  uses tier = Leaf()
  uses db = Leaf()
  method Guard() Bool {
    if not self.tier.Handle() {
      return false
    }
    return self.db.Query()
  }
  method Let() Bool {
    let ok = self.tier.Handle()
    if not ok {
      return false
    }
    return self.db.Query()
  }
}
system S(f Front) {}
`

// A call in an if condition gets the if's traffic, and the if splits by its
// success rate, as when the call's result goes through a let first (#231).
func TestFlowCountsCallsInConditions(t *testing.T) {
	for _, rate := range []float64{50, 150} {
		guard := flowRates(t, guardSDL, "f.Guard", rate)
		let := flowRates(t, guardSDL, "f.Let", rate)
		if got := guard["f.tier.Handle"]; math.Abs(got-rate) > 0.01*rate {
			t.Errorf("at %v/s, f.tier.Handle = %.3f, want %v", rate, got, rate)
		}
		for _, k := range []string{"f.tier.Handle", "f.db.Query"} {
			if math.Abs(guard[k]-let[k]) > 0.01*math.Max(let[k], 1) {
				t.Errorf("at %v/s, %s = %.3f with the call in the condition, %.3f through a let", rate, k, guard[k], let[k])
			}
		}
	}
}

func TestFlowCountsCallsInsideExpressions(t *testing.T) {
	src := `
component Leaf {
  method A() Bool { return true }
  method B(x Bool) Bool { return x }
}

component Front {
  uses a = Leaf()
  uses b = Leaf()
  uses c = Leaf()
  method Negated() Bool {
    return not self.a.A()
  }
  method Argument() Bool {
    return self.b.B(self.c.A())
  }
}
system S(f Front) {}
`
	assertRates(t, flowRates(t, src, "f.Negated", 10), map[string]float64{"f.a.A": 10})
	assertRates(t, flowRates(t, src, "f.Argument", 10), map[string]float64{"f.b.B": 10, "f.c.A": 10})
}

// The right side of && runs only when the left is true, and of || only when
// it is false, at runtime and so in the flow (#231).
func TestFlowShortCircuitsAndOr(t *testing.T) {
	src := `
component Leaf {
  method A() Bool { return true }
}

component Front {
  uses d = Leaf()
  uses e = Leaf()
  param Hit = dist { 0.9 => true  0.1 => false }
  method Both() Bool {
    let both = (sample self.Hit) && self.d.A()
    return both
  }
  method Either() Bool {
    let either = (sample self.Hit) || self.e.A()
    return either
  }
}
system S(f Front) {}
`
	assertRates(t, flowRates(t, src, "f.Both", 100), map[string]float64{"f.d.A": 90})
	assertRates(t, flowRates(t, src, "f.Either", 100), map[string]float64{"f.e.A": 10})
}
