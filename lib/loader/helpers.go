package loader

import (
	"log"

	"github.com/panyam/sdl/lib/decl"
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

// FileSource returns a function that gives the runtime its files
// (runtime.FileSource). A root file, one with no importer, is validated and
// its errors logged, and its declarations come back even when validation
// fails, as the runtime has always run them. An imported file is only
// loaded, as Runtime.LoadFile did before #116.
func (l *Loader) FileSource() func(path, importer string) (*decl.FileDecl, error) {
	return func(path, importer string) (*decl.FileDecl, error) {
		fs, err := l.LoadFile(path, importer, 0)
		if err != nil {
			return nil, err
		}
		if importer == "" {
			l.Validate(fs)
			if fs.HasErrors() {
				log.Printf("\nError Validating File %s\n", fs.FullPath)
				fs.PrintErrors()
			} else {
				log.Printf("\nFile %s - Validated Successfully at: %v\n", fs.FullPath, fs.LastValidated)
			}
		}
		return fs.FileDecl, nil
	}
}
