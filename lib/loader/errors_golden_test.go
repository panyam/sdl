package loader

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updateErrorGoldens = flag.Bool("update", false, "rewrite the .want files under testdata/errors")

// TestCompileErrorPositions pins the message, file, line and column of each
// broken file under testdata/errors, so a front-end change that moves an error
// shows up (#118).
func TestCompileErrorPositions(t *testing.T) {
	files, err := filepath.Glob("testdata/errors/*.sdl")
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".sdl")
		t.Run(name, func(t *testing.T) {
			got := compileErrors(t, file)
			if got == "" {
				t.Fatalf("%s compiled without errors", file)
			}
			wantPath := strings.TrimSuffix(file, ".sdl") + ".want"
			if *updateErrorGoldens {
				if err := os.WriteFile(wantPath, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(wantPath)
			if err != nil {
				t.Fatalf("%v (run go test ./lib/loader -run CompileErrorPositions -update to create it)", err)
			}
			if string(want) != got {
				t.Fatalf("%s\nwant: %s\ngot:  %s", wantPath, want, got)
			}
		})
	}
}

// compileErrors loads and validates file, and returns each error as
// "<file>: <message>", with the file relative to testdata/errors.
func compileErrors(t *testing.T, file string) string {
	t.Helper()
	abs, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(abs)
	l := NewLoader(nil, nil, 10)
	fs, _ := l.LoadFile(abs, "", 0)
	var lines []string
	if fs != nil && !fs.HasErrors() {
		func() {
			// Inference stops at its first error by panicking with it, before
			// Validate copies it into fs.Errors.
			defer func() {
				if r := recover(); r != nil {
					e, ok := r.(error)
					if !ok {
						panic(r)
					}
					lines = append(lines, fmt.Sprintf("%s: panic: %s", filepath.Base(file), e))
				}
			}()
			l.Validate(fs)
		}()
	}

	for path, status := range l.GetAllLoadedFiles() {
		rel, err := filepath.Rel(dir, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = path
		}
		for _, e := range status.Errors {
			lines = append(lines, fmt.Sprintf("%s: %s", rel, strings.ReplaceAll(e.Error(), dir+string(filepath.Separator), "")))
		}
	}
	sort.Strings(lines)
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}
