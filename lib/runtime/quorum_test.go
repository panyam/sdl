package runtime

import (
	"math"
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
)

// runWait calls C.Run with body as its method body, and returns the wait's
// result name and the call's latency.
func runWait(t *testing.T, body string) (string, float64) {
	t.Helper()
	sys := parseAndLoad(t, `import HttpStatusCode, WaitQuorum, WaitAny, delay from "@stdlib/common.sdl"
component C {
  param Replicas = 3
  method Run() HttpStatusCode {
    let fast = go {
      delay(1ms)
      return HttpStatusCode.Ok
    }
    let mid = go {
      delay(5ms)
      return HttpStatusCode.Ok
    }
    let slow = go {
      delay(9ms)
      return HttpStatusCode.Ok
    }
    let failsAt3 = go {
      delay(3ms)
      return HttpStatusCode.InternalError
    }
    let failsAt9 = go {
      delay(9ms)
      return HttpStatusCode.InternalError
    }
    let batch = gobatch self.Replicas {
      delay(2ms)
      return HttpStatusCode.Ok
    }
    `+body+`
  }
}
system S(c C) {}
`)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	var tm core.Duration
	res, err := eval.Call(sys.Env.Push(), "c", "Run", &tm)
	if err != nil {
		t.Fatal(err)
	}
	return res.Type.Info.(*ir.EnumTypeInfo).Variants[res.Value.(int)], float64(tm)
}

func TestWaitQuorumReturnsAtTheKthSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, wait, result string
		latency            float64
	}{
		{"2 of 3 succeed", "wait fast, mid, failsAt9 using WaitQuorum(2, HttpStatusCode.Ok)", "Ok", 0.005},
		{"3 of 3 can't, fails at the first failure", "wait fast, mid, failsAt9 using WaitQuorum(3, HttpStatusCode.Ok)", "InternalError", 0.009},
		{"2 of 3 can't, fails at the second failure", "wait fast, failsAt3, failsAt9 using WaitQuorum(2, HttpStatusCode.Ok)", "InternalError", 0.009},
		{"a gobatch counts each reply", "wait batch using WaitQuorum(3, HttpStatusCode.Ok)", "Ok", 0.002},
		{"a gobatch can't reach more than its count", "wait batch using WaitQuorum(4, HttpStatusCode.Ok)", "InternalError", 0.002},
		{"WaitAny takes the fastest", "wait slow, fast using WaitAny(HttpStatusCode.Ok)", "Ok", 0.001},
		{"WaitAny skips a failure", "wait failsAt3, mid using WaitAny(HttpStatusCode.Ok)", "Ok", 0.005},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, latency := runWait(t, "return "+tc.wait)
			if result != tc.result || math.Abs(latency-tc.latency) > 1e-9 {
				t.Errorf("%s gave %s after %.4fs, want %s after %.4fs", tc.wait, result, latency, tc.result, tc.latency)
			}
		})
	}
}

func TestFlowSendsAQuorumsFullRateToEveryReplica(t *testing.T) {
	src := leafSDL + `import HttpStatusCode, WaitQuorum from "@stdlib/common.sdl"
component Store {
  uses leaf = Leaf()
  param Replicas = 5
  method Write() Bool {
    let acks = gobatch self.Replicas {
      self.leaf.A()
      return HttpStatusCode.Ok
    }
    let done = wait acks using WaitQuorum(3, HttpStatusCode.Ok)
    return done == HttpStatusCode.Ok
  }
}
system S(s Store) {}
`
	assertRates(t, flowRates(t, src, "s.Write", 10), map[string]float64{"s.leaf.A": 50})
}
