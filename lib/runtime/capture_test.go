package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A go body captures the method's locals when the go runs (#117), so a later
// let of the same name isn't seen, in a method body or inside a loop.
const captureSDL = `
import HttpStatusCode, WaitAll from "@stdlib/common.sdl"

component Echo {
  method Id(x Int) HttpStatusCode {
    return HttpStatusCode.Ok
  }
}

component App {
  uses q = Echo()

  method Rebind() HttpStatusCode {
    let x = 1
    let f = gobatch 1 {
      return q.Id(x)
    }
    let x = 2
    let r = wait f using WaitAll(HttpStatusCode.Ok)
    return HttpStatusCode.Ok
  }

  method Loop() HttpStatusCode {
    for 3 {
      let i = 7
      let f = gobatch 1 {
        return q.Id(i)
      }
      let i = 8
      let r = wait f using WaitAll(HttpStatusCode.Ok)
    }
    return HttpStatusCode.Ok
  }
}

system S(app App) {
  generator("g", app.Rebind, rate(1))
}
`

// idArgs calls app.<method> and returns the argument of every Echo.Id call.
func idArgs(t *testing.T, method string) []string {
	t.Helper()
	defer QuietTest(t)()
	sys := parseAndLoad(t, captureSDL)
	tracer := NewExecutionTracer()
	eval := NewSimpleEvalWithSeed(sys.File, tracer, 1)
	var currTime core.Duration
	eval.CallPath(sys.Env.Push(), "app", method, &currTime)
	var args []string
	for _, ev := range tracer.Events {
		if ev.Kind == EventEnter && ev.MethodName == "Id" {
			args = append(args, ev.Arguments...)
		}
	}
	return args
}

func TestGoCapturesLocalsWhenItRuns(t *testing.T) {
	assert.Equal(t, []string{"RV(int: 1)"}, idArgs(t, "Rebind"))
}

func TestGoInLoopCapturesLocalsWhenItRuns(t *testing.T) {
	args := idArgs(t, "Loop")
	require.Len(t, args, 3)
	for _, a := range args {
		assert.Equal(t, "RV(int: 7)", a)
	}
}
