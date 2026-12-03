package services

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/panyam/sdl/lib/runtime"
)

func TestRPCErrorCodes(t *testing.T) {
	cases := []struct {
		err  error
		want connect.Code
	}{
		{fmt.Errorf("%w: component cannot be empty", runtime.ErrInvalidMetric), connect.CodeInvalidArgument},
		{fmt.Errorf("%w: m1", runtime.ErrMetricExists), connect.CodeAlreadyExists},
		{runtime.ErrNoActiveSystem, connect.CodeFailedPrecondition},
		{errors.New("other"), connect.CodeUnknown},
	}
	for _, c := range cases {
		if got := connect.CodeOf(RPCError(c.err)); got != c.want {
			t.Errorf("RPCError(%v) code = %v, want %v", c.err, got, c.want)
		}
	}
	if RPCError(nil) != nil {
		t.Error("RPCError(nil) should be nil")
	}
}
