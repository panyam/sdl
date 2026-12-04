package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
)

// A go block's returns give the future its value, so they can have another
// type than the method's. Its count, and a for loop's, may be a param.
func TestGoBlocksAndLoopCountsInfer(t *testing.T) {
	sys := parseAndLoad(t, `import HttpStatusCode, WaitAll from "@stdlib/common.sdl"
component C {
  param Count = 3
  method Run() Bool {
    let many = gobatch self.Count {
      if true {
        return HttpStatusCode.Ok
      }
      return HttpStatusCode.InternalError
    }
    let one = go {
      return HttpStatusCode.Ok
    }
    for self.Count {
      let r = wait one using WaitAll(HttpStatusCode.Ok)
    }
    let all = wait many using WaitAll(HttpStatusCode.Ok)
    return all == HttpStatusCode.Ok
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
	if ok, _ := res.Value.(bool); !ok {
		t.Errorf("Run returned %v, want true", res)
	}
}
