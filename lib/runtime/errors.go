package runtime

import (
	"errors"
	"log"
)

var (
	ErrNotImplemented       = errors.New("evaluation for this node type not implemented")
	ErrNotFound             = errors.New("identifier not found")
	ErrInternalFuncNotFound = errors.New("internal function not found")
	ErrUnsupportedType      = errors.New("unsupported type for operation")
	ErrInvalidType          = errors.New("invalid type")

	// Errors the service layer maps to RPC codes: ErrInvalidMetric to
	// InvalidArgument, ErrMetricExists to AlreadyExists, ErrNoActiveSystem to
	// FailedPrecondition, and ErrPathNotFound to NotFound.
	ErrInvalidMetric  = errors.New("invalid metric")
	ErrMetricExists   = errors.New("metric already exists")
	ErrNoActiveSystem = errors.New("system or its env not defined")
	ErrPathNotFound   = errors.New("no component or parameter at path")
)

func ensureNoErr(err error, args ...any) error {
	if err != nil {
		if len(args) > 0 {
			msg := args[0].(string)
			args = args[1:]
			log.Printf(msg, args...)
		}
		panic(err)
	}
	return err
}
