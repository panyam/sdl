package loader

import (
	"errors"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/panyam/sdl/lib/ir"
)

func (l *Loader) LoadFilesAndValidate(sourceFiles ...string) (success bool) {
	success = true
	for _, f := range sourceFiles {
		fs, err := l.LoadFile(f, "", 0)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			success = false
			continue
		}
		l.Validate(fs)
		if fs.HasErrors() {
			success = false
			fs.PrintErrors()
		} else {
			log.Printf("\nFile %s - Validated Successfully at: %v\n", fs.FullPath, fs.LastValidated)
		}
	}
	return
}

// FileSource returns a function that gives the runtime a file
// (runtime.FileSource). It loads and validates the file at path, lowers it
// with everything it imports (LowerModules), links every system it declares
// (ir.Link), and returns the program with the file's canonical path.
// A file that doesn't validate, lower or link returns the error. When none of the modules changed since the last call
// for path, it returns the same program again (#135).
func (l *Loader) FileSource() func(path string) (*ir.Program, string, error) {
	return func(path string) (*ir.Program, string, error) {
		fs, err := l.LoadFile(path, "", 0)
		if err != nil {
			return nil, "", err
		}
		if !l.Validate(fs) {
			return nil, "", errors.Join(fs.Errors...)
		}
		log.Printf("\nFile %s - Validated Successfully at: %v\n", fs.FullPath, fs.LastValidated)
		mods, err := l.LowerModules(fs)
		if err != nil {
			return nil, "", err
		}
		if last, ok := l.linked[fs.FullPath]; ok && slices.Equal(last.mods, mods) {
			return last.program, fs.FullPath, nil
		}
		var entries []ir.Ref
		for _, s := range mods[len(mods)-1].Systems {
			entries = append(entries, ir.Ref{Module: fs.FullPath, Name: s.Name})
		}
		program, err := ir.Link(mods, entries)
		if err != nil {
			return nil, "", err
		}
		l.linked[fs.FullPath] = linkedProgram{mods: mods, program: program}
		return program, fs.FullPath, nil
	}
}
