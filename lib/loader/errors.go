package loader

import (
	"fmt"
	"os"
)

type ErrorCollector struct {
	// Errors for this file
	Errors []error
}

func (f *ErrorCollector) HasErrors() bool {
	return len(f.Errors) > 0
}

func (f *ErrorCollector) PrintErrors() {
	for _, err := range f.Errors {
		fmt.Fprintln(os.Stderr, err)
	}
}

func (i *ErrorCollector) AddErrors(errs ...error) {
	i.Errors = append(i.Errors, errs...)
}

func (i *ErrorCollector) Errorf(pos Location, format string, args ...any) bool {
	i.AddErrors(InfErrorf(pos, format, args...))
	return false
}
