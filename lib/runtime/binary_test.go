package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
)

func TestOperatorsInDefaultsAndArguments(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, `
import ResourcePool, HttpStatusCode from "@stdlib/common.sdl"
component Ops {
  param IntMul = 4 * 8
  param IntDiv = 10 / 3
  param IntMod = 10 % 3
  param IntSub = 2 - 5
  param FloatMix = 10 * 1.5
  param FloatDiv = 10 * 1.0 / 4
  param Join = "a" + "b"
  param Less = 2 < 3
  param GreaterEq = 2.5 >= 3
  param IntEq = 3 == 3
  param FloatNe = 1.5 != 1.5
  param EnumEq = HttpStatusCode.Ok == HttpStatusCode.Ok
  param EnumNe = HttpStatusCode.Ok == HttpStatusCode.NotFound
  param And = true && 1 < 2
  param ShortAnd = false && 1 / 0 == 1
  param ShortOr = true || 1 / 0 == 1
  param Precedence = 2 + 3 * 4
  uses pool = ResourcePool(Size = 4 * 8)
  method M() Bool { return true }
}
system S(o Ops) { generator("g", o.M, rate(1)) }
`)
	ops := sys.FindComponent("o")
	want := map[string]string{
		"IntMul":     "RV(int: 32)",
		"IntDiv":     "RV(int: 3)",
		"IntMod":     "RV(int: 1)",
		"IntSub":     "RV(int: -3)",
		"FloatMix":   "RV(float: 15)",
		"FloatDiv":   "RV(float: 2.5)",
		"Join":       "RV(string: ab)",
		"Less":       "RV(bool: true)",
		"GreaterEq":  "RV(bool: false)",
		"IntEq":      "RV(bool: true)",
		"FloatNe":    "RV(bool: false)",
		"EnumEq":     "RV(bool: true)",
		"EnumNe":     "RV(bool: false)",
		"And":        "RV(bool: true)",
		"ShortAnd":   "RV(bool: false)",
		"ShortOr":    "RV(bool: true)",
		"Precedence": "RV(int: 14)",
	}
	for name, w := range want {
		got, ok := ops.Get(name)
		if !ok {
			t.Errorf("%s: not set", name)
			continue
		}
		if got.String() != w {
			t.Errorf("%s = %s, want %s", name, got.String(), w)
		}
	}
	size, _ := sys.FindComponent("o.pool").Get("Size")
	if size.String() != "RV(int: 32)" {
		t.Errorf("pool Size = %s, want RV(int: 32)", size.String())
	}
}

func TestDistWeightsFromParams(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, `
component K {
  param HotKeyShare Float = 1.0
  method Get() Bool {
    return sample dist {
      self.HotKeyShare => true
      1.0 - self.HotKeyShare => false
    }
  }
}
system S(k K) { generator("g", k.Get, rate(1)) }
`)
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	env := sys.Env.Push()
	for i := 0; i < 20; i++ {
		var tm core.Duration
		r, _ := eval.CallPath(env, "k", "Get", &tm)
		if r.String() != "RV(bool: true)" {
			t.Fatalf("call %d = %s, want RV(bool: true) with HotKeyShare = 1", i, r.String())
		}
	}
}
