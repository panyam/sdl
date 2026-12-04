package loader

import (
	"log"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
)

func (l *Loader) LoadFilesAndValidate(sourceFiles ...string) (success bool) {
	success = true
	for _, f := range sourceFiles {
		fs, err := l.LoadFile(f, "", 0)
		if err != nil {
			log.Println("Error loading file: ", f, err)
			success = false
			continue
		}
		l.Validate(fs)
		if fs.HasErrors() {
			success = false
			log.Printf("\nError Validating File %s\n", fs.FullPath)
			fs.PrintErrors()
		} else {
			log.Printf("\nFile %s - Validated Successfully at: %v\n", fs.FullPath, fs.LastValidated)
		}
	}
	return
}

// FileSource returns a function that gives the runtime a file
// (runtime.FileSource). It loads and validates the file at path, lowers it
// with everything it imports (LowerModules), and links every system it
// declares (ir.Link). It also maps each component in the program to its
// declaration, which the runtime's flow solver, path traversal and diagram
// read until #116 moves them to ir. Validation errors are logged, and a file
// that doesn't lower or link returns the error.
func (l *Loader) FileSource() func(path string) (*decl.FileDecl, *ir.Program, map[ir.Ref]*decl.ComponentDecl, error) {
	return func(path string) (*decl.FileDecl, *ir.Program, map[ir.Ref]*decl.ComponentDecl, error) {
		fs, err := l.LoadFile(path, "", 0)
		if err != nil {
			return nil, nil, nil, err
		}
		l.Validate(fs)
		if fs.HasErrors() {
			log.Printf("\nError Validating File %s\n", fs.FullPath)
			fs.PrintErrors()
		} else {
			log.Printf("\nFile %s - Validated Successfully at: %v\n", fs.FullPath, fs.LastValidated)
		}
		mods, err := l.LowerModules(fs)
		if err != nil {
			return nil, nil, nil, err
		}
		var entries []ir.Ref
		for _, s := range mods[len(mods)-1].Systems {
			entries = append(entries, ir.Ref{Module: fs.FullPath, Name: s.Name})
		}
		program, err := ir.Link(mods, entries)
		if err != nil {
			return nil, nil, nil, err
		}
		componentDecls := map[ir.Ref]*decl.ComponentDecl{}
		for _, m := range mods {
			comps, _ := l.fileStatuses[m.Path].FileDecl.GetComponents()
			for name, c := range comps {
				componentDecls[ir.Ref{Module: m.Path, Name: name}] = c
			}
		}
		return fs.FileDecl, program, componentDecls, nil
	}
}
