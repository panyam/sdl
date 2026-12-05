package loader

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/decl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSDL(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	return path
}

func TestValidateRecordsInferenceErrorWithItsFile(t *testing.T) {
	path := writeSDL(t, t.TempDir(), "bad.sdl", "component A {\n    method Get() Int { return true }\n}\n")
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)

	assert.False(t, l.Validate(fs))
	require.Len(t, fs.Errors, 1)
	var se *decl.SourceError
	require.True(t, errors.As(fs.Errors[0], &se))
	assert.Equal(t, path, se.File)
	assert.Equal(t, 2, se.Pos.Line)
	assert.Equal(t, 24, se.Pos.Col)
	assert.Equal(t, "method 'A.Get' returns bool but declares int", se.Msg)
}

func TestValidateNamesTheImportedFileThatFailed(t *testing.T) {
	dir := t.TempDir()
	writeSDL(t, dir, "lib.sdl", "component Disk {\n    method Read() Int { return \"x\" }\n}\n")
	path := writeSDL(t, dir, "main.sdl", "import Disk from \"./lib.sdl\"\ncomponent App {\n    uses d = Disk()\n}\n")
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)

	assert.False(t, l.Validate(fs))
	require.Len(t, fs.Errors, 1)
	var se *decl.SourceError
	require.True(t, errors.As(fs.Errors[0], &se))
	assert.Equal(t, path, se.File)
	assert.Equal(t, 1, se.Pos.Line)
	assert.Equal(t, 18, se.Pos.Col)
	msg := fs.Errors[0].Error()
	assert.True(t, strings.HasPrefix(msg, decl.DisplayPath(path)+`:1:18: import "./lib.sdl" failed: `), msg)
	assert.True(t, strings.HasSuffix(msg, "lib.sdl:2:25: method 'Disk.Read' returns string but declares int"), msg)
}

func TestLoadFilesAndValidateFailsOnInferenceError(t *testing.T) {
	path := writeSDL(t, t.TempDir(), "bad.sdl", "component A {\n    method Get() Int { return true }\n}\n")
	assert.False(t, NewLoader(nil, nil, 10).LoadFilesAndValidate(path))
}

func TestFileSourceReturnsValidationErrorsInsteadOfLowering(t *testing.T) {
	path, err := filepath.Abs("testdata/errors/unknown_import.sdl")
	require.NoError(t, err)
	_, _, err = NewLoader(nil, nil, 10).FileSource()(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "definition 'NoSuchThing' not found")
}

func TestValidateReportsEveryInferenceError(t *testing.T) {
	src := "component A {\n  method X() Bool { return 1 }\n  method Y() Int { return true }\n}\nsystem S(a A) {\n  generator(\"g\", a.Z, rate(10))\n}\n"
	path := writeSDL(t, t.TempDir(), "three.sdl", src)
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)

	assert.False(t, l.Validate(fs))
	var lines []int
	for _, e := range fs.Errors {
		var se *decl.SourceError
		require.True(t, errors.As(e, &se), e.Error())
		lines = append(lines, se.Pos.Line)
	}
	assert.ElementsMatch(t, []int{2, 3, 6}, lines)
}

func TestAnImportThatDoesNotLoadIsReportedAtItsPath(t *testing.T) {
	path := writeSDL(t, t.TempDir(), "main.sdl", "import Disk from \"./nowhere.sdl\"\n")
	fs, err := NewLoader(nil, nil, 10).LoadFile(path, "", 0)
	require.Error(t, err)
	require.Len(t, fs.Errors, 1)
	var se *decl.SourceError
	require.True(t, errors.As(fs.Errors[0], &se), fs.Errors[0].Error())
	assert.Equal(t, path, se.File)
	assert.Equal(t, 1, se.Pos.Line)
	assert.Equal(t, 18, se.Pos.Col)
}
