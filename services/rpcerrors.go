package services

import (
	"errors"

	"github.com/panyam/sdl/lib/runtime"
)

// ErrNoEventStream is returned by WatchWorkspace on a presenter built without
// an event stream.
var ErrNoEventStream = errors.New("this presenter has no event stream")

// ErrorCode names the Connect code a caller should see for err: errors that
// wrap runtime.ErrInvalidMetric, ErrMetricExists, ErrNoActiveSystem,
// ErrPathNotFound or ErrNoEventStream become "invalid_argument",
// "already_exists", "failed_precondition", "not_found" and "unimplemented".
// Any other error is "unknown". It names the code rather than building a
// connect error, so the wasm worker can map errors without linking connect
// (#127).
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, runtime.ErrInvalidMetric):
		return "invalid_argument"
	case errors.Is(err, runtime.ErrMetricExists):
		return "already_exists"
	case errors.Is(err, runtime.ErrNoActiveSystem):
		return "failed_precondition"
	case errors.Is(err, runtime.ErrPathNotFound):
		return "not_found"
	case errors.Is(err, ErrNoEventStream):
		return "unimplemented"
	}
	return "unknown"
}
