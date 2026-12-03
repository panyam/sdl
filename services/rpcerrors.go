package services

import (
	"errors"

	"connectrpc.com/connect"
	"github.com/panyam/sdl/lib/runtime"
)

// RPCError gives a runtime error the RPC code callers expect. Errors that
// wrap runtime.ErrInvalidMetric, ErrMetricExists or ErrNoActiveSystem become
// InvalidArgument, AlreadyExists and FailedPrecondition. Any other error,
// and nil, comes back unchanged.
func RPCError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, runtime.ErrInvalidMetric):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, runtime.ErrMetricExists):
		return connect.NewError(connect.CodeAlreadyExists, err)
	case errors.Is(err, runtime.ErrNoActiveSystem):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	return err
}
