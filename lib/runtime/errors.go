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

// ErrorCollector keeps the errors an evaluation hit. With MaxErrors above 0,
// the error that reaches MaxErrors panics; SimpleEval sets 1, so its first
// error panics (#120).
type ErrorCollector struct {
	Errors    []error
	MaxErrors int
}

// HasErrors reports whether any error was added.
func (c *ErrorCollector) HasErrors() bool {
	return len(c.Errors) > 0
}

// AddErrors appends errs, and panics with the one that reaches MaxErrors.
func (c *ErrorCollector) AddErrors(errs ...error) {
	for _, err := range errs {
		c.Errors = append(c.Errors, err)
		if c.MaxErrors > 0 && len(c.Errors) >= c.MaxErrors {
			panic(err)
		}
	}
}
