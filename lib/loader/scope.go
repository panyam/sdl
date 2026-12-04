package loader

import (
	"fmt"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// When performing static checking we want to create an initial scope starting at this file
// and adding items to the scope for name resolution
func addFileToScope(f *decl.FileDecl, currentScope *value.Env[decl.Node]) (errors []error) {
	// 1. Add local symbols to the scope
	localEnums, err := f.GetEnums()
	if err != nil {
		errors = append(errors, fmt.Errorf("error getting local enums for scope: %w", err))
	} else {
		for name, enumDecl := range localEnums {
			if existingRef := currentScope.GetRef(name); existingRef != nil {
				errors = append(errors, fmt.Errorf("duplicate definition for local enum '%s'", name))
			} else {
				currentScope.Set(name, enumDecl)
			}
		}
	}

	localComponents, err := f.GetComponents()
	if err != nil {
		errors = append(errors, fmt.Errorf("error getting local components for scope: %w", err))
	} else {
		for name, compDecl := range localComponents {
			if existingRef := currentScope.GetRef(name); existingRef != nil {
				errors = append(errors, fmt.Errorf("duplicate definition for local component '%s'", name))
			} else {
				currentScope.Set(name, compDecl)
			}
		}
	}

	// Add aggregators and methods
	aggs, err := f.Aggregators()
	if err != nil {
		errors = append(errors, fmt.Errorf("error getting local aggregators for scope: %w", err))
	} else {
		for name, aggDecl := range aggs {
			if existingRef := currentScope.GetRef(name); existingRef != nil {
				errors = append(errors, fmt.Errorf("duplicate definition for local aggregator '%s'", name))
			} else {
				currentScope.Set(name, aggDecl)
			}
		}
	}

	nativeMethods, err := f.GetNativeMethods()
	if err != nil {
		errors = append(errors, fmt.Errorf("error getting local native methods for scope: %w", err))
	} else {
		for name, methodDecl := range nativeMethods {
			if existingRef := currentScope.GetRef(name); existingRef != nil {
				errors = append(errors, fmt.Errorf("duplicate definition for local native method '%s'", name))
			} else {
				currentScope.Set(name, methodDecl)
			}
		}
	}

	// ... Add other types - eg internal enums, internal constants etc when we enable them
	return
}
