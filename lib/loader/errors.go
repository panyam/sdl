package loader

import (
	"fmt"
	"os"
)

type ErrorCollector struct {
	// Errors for this file
	Errors []error

	// Max errors before we panic
	// 0 => no limit
	MaxErrors int
}

func (f *ErrorCollector) HasErrors() bool {
	return len(f.Errors) > 0
}

func (f *ErrorCollector) PrintErrors() {
	for _, err := range f.Errors {
		fmt.Fprintln(os.Stderr, err)
	}
}

// errorLimit is the panic AddErrors raises when Errors reaches MaxErrors.
// Validate recovers it, and any other panic propagates (#194).
type errorLimit struct{ err error }

func (i *ErrorCollector) AddErrors(errs ...error) {
	for _, err := range errs {
		i.Errors = append(i.Errors, err)
		if i.MaxErrors > 0 && len(i.Errors) >= i.MaxErrors {
			panic(errorLimit{err})
		}
	}
}

func (i *ErrorCollector) Errorf(pos Location, format string, args ...any) bool {
	i.AddErrors(InfErrorf(pos, format, args...))
	return false
}
