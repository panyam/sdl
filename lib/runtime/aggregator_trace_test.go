package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exitRecorder struct{ exits []core.Duration }

func (r *exitRecorder) Enter(core.Duration, TraceEventKind, *ComponentInstance, *ir.Method, ...string) int64 {
	return 0
}
func (r *exitRecorder) Exit(ts core.Duration, _ core.Duration, _ *ComponentInstance, _ *ir.Method, _ Value, _ error) {
	r.exits = append(r.exits, ts)
}
func (r *exitRecorder) PushParentID(int64) {}
func (r *exitRecorder) PopParent()         {}

// A waited-on future is traced at the current simulated time, in seconds (#91).
func TestWaitAllTracesFutureInSeconds(t *testing.T) {
	rec := &exitRecorder{}
	eval := NewSimpleEval(nil, rec)
	env := value.NewEnv[Value](nil)
	future, err := NewValue(value.FutureType(BoolType, nil), &FutureValue{
		Body:    ThunkValue{Stmt: irCode{&ir.Const{Value: BoolValue(true)}}, SavedEnv: env.Push()},
		TraceID: 1,
	})
	require.NoError(t, err)

	currTime := core.Duration(2.5)
	(&WaitAll{}).Eval(eval, env, &currTime, []Value{future})

	require.Len(t, rec.exits, 1)
	assert.Equal(t, core.Duration(2.5), rec.exits[0])
}
