package services

import (
	"errors"

	"connectrpc.com/connect"
	"github.com/panyam/sdl/lib/runtime"
)

// RPCError gives a runtime error the RPC code callers expect. Errors that
// wrap runtime.ErrInvalidMetric, ErrMetricExists, ErrNoActiveSystem or
// ErrPathNotFound become InvalidArgument, AlreadyExists, FailedPrecondition
// and NotFound. Any other error, and nil, comes back unchanged.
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
	case errors.Is(err, runtime.ErrPathNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	}
	return err
}
