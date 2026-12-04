package loader

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/panyam/sdl/lib/decl"
)

// Loading and validating a file leaves its AST as parsing left it (#131):
// the loader keeps types, resolved imports, uses targets and system specs in
// FileStatus.Facts. Each example is loaded and validated, and compared with
// a copy that was only parsed and indexed (FileDecl.Resolve).
func TestValidateLeavesTheASTAlone(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*/*.sdl")
	top, _ := filepath.Glob("../../examples/*.sdl")
	files = append(files, top...)
	if len(files) == 0 {
		t.Fatal("no examples")
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			abs, _ := filepath.Abs(file)
			validated := NewLoader(nil, nil, 10)
			a, err := validated.LoadFile(abs, "", 0)
			if err != nil {
				t.Fatal(err)
			}
			if !validated.Validate(a) {
				t.Fatalf("validating: %v", a.Errors)
			}
			if !reflect.DeepEqual(a.FileDecl, parseOnly(t, abs)) {
				t.Errorf("loading and validating changed the AST")
			}
		})
	}
}

// parseOnly parses and indexes file the way LoadFile does, without
// resolving its imports or validating it.
func parseOnly(t *testing.T, file string) *decl.FileDecl {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fd, err := (&SDLParserAdapter{}).Parse(f, file)
	if err != nil {
		t.Fatal(err)
	}
	fd.FullPath = file
	if err := fd.Resolve(); err != nil {
		t.Fatal(err)
	}
	return fd
}
