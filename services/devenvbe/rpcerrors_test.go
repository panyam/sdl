package devenvbe

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/panyam/sdl/lib/runtime"
	"github.com/panyam/sdl/services"
)

func TestRPCErrorCodes(t *testing.T) {
	cases := []struct {
		err  error
		want connect.Code
	}{
		{fmt.Errorf("%w: component cannot be empty", runtime.ErrInvalidMetric), connect.CodeInvalidArgument},
		{fmt.Errorf("%w: m1", runtime.ErrMetricExists), connect.CodeAlreadyExists},
		{runtime.ErrNoActiveSystem, connect.CodeFailedPrecondition},
		{fmt.Errorf("%w: arch.x", runtime.ErrPathNotFound), connect.CodeNotFound},
		{services.ErrNoEventStream, connect.CodeUnimplemented},
		{errors.New("other"), connect.CodeUnknown},
	}
	for _, c := range cases {
		if got := connect.CodeOf(rpcError(c.err)); got != c.want {
			t.Errorf("rpcError(%v) code = %v, want %v", c.err, got, c.want)
		}
	}
	if rpcError(nil) != nil {
		t.Error("rpcError(nil) should be nil")
	}
}
