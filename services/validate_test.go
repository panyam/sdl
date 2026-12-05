package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
	"github.com/panyam/sdl/lib/decl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validSDL = "component A {\n  method X() Bool { return true }\n}\nsystem S(a A) {\n  generator(\"g\", a.X, rate(10))\n}\n"

func writeDesign(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	return path
}

// positions gives each error's line:col, failing on any error without one.
func positions(t *testing.T, path string, errs []error) []decl.Location {
	t.Helper()
	var out []decl.Location
	for _, e := range errs {
		var se *decl.SourceError
		require.True(t, errors.As(e, &se), e.Error())
		assert.Equal(t, path, se.File)
		out = append(out, decl.Location{Line: se.Pos.Line, Col: se.Pos.Col})
	}
	return out
}

func TestValidateFileChecksTheBufferNotTheSavedFile(t *testing.T) {
	path := writeDesign(t, t.TempDir(), "a.sdl", validSDL)
	dev := newTestDevEnv()

	edited := "component A {\n  method X() Bool { return 1 }\n  method Y() Int { return true }\n}\nsystem S(a A) {\n  generator(\"g\", a.Z, rate(10))\n}\n"
	got := positions(t, path, dev.ValidateFile(path, edited))
	assert.ElementsMatch(t, []decl.Location{{Line: 2, Col: 21}, {Line: 3, Col: 20}, {Line: 6, Col: 3}}, got)

	assert.Empty(t, dev.ValidateFile(path, validSDL))
	assert.Empty(t, dev.AvailableSystems(), "validating must not load the file's systems")
}

func TestValidateFileReportsAParseErrorAtItsPosition(t *testing.T) {
	path := writeDesign(t, t.TempDir(), "a.sdl", validSDL)
	got := positions(t, path, newTestDevEnv().ValidateFile(path, "component A {\n  method X( Bool {}\n}\n"))
	require.Len(t, got, 1)
	assert.Equal(t, 2, got[0].Line)
}

func TestValidateFileReportsABrokenImportAtTheImport(t *testing.T) {
	dir := t.TempDir()
	writeDesign(t, dir, "lib.sdl", "component Disk {\n  method Read() Int { return \"x\" }\n}\n")
	path := writeDesign(t, dir, "main.sdl", validSDL)
	got := positions(t, path, newTestDevEnv().ValidateFile(path, "import Disk from \"./lib.sdl\"\n"+validSDL))
	assert.Equal(t, []decl.Location{{Line: 1, Col: 18}}, got)
}

func TestValidateFileLeavesTheActiveSystemAlone(t *testing.T) {
	path := writeDesign(t, t.TempDir(), "a.sdl", validSDL)
	dev := newTestDevEnv()
	require.NoError(t, dev.LoadFile(path))
	require.NoError(t, dev.Use("S"))
	active := dev.ActiveSystem()

	assert.NotEmpty(t, dev.ValidateFile(path, "component A {"))
	assert.Same(t, active, dev.ActiveSystem())
}

func TestPresenterValidateFileGivesSortedDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := writeDesign(t, dir, "a.sdl", validSDL)
	p := NewWorkspacePresenter(newTestDevEnv())

	edited := "component A {\n  method X() Bool { return 1 }\n  method Y() Int { return true }\n}\nsystem S(a A) {\n  generator(\"g\", a.Z, rate(10))\n}\n"
	resp, err := p.ValidateFile(context.Background(), &plain.ValidateFileRequest{FilePath: path, Content: edited})
	require.NoError(t, err)
	require.Len(t, resp.Diagnostics, 3)
	assert.Equal(t, &plain.Diagnostic{Line: 2, Column: 21, Message: "method 'A.X' returns int but declares bool"}, resp.Diagnostics[0])
	assert.Equal(t, int32(3), resp.Diagnostics[1].Line)
	assert.Equal(t, int32(6), resp.Diagnostics[2].Line)

	resp, err = p.ValidateFile(context.Background(), &plain.ValidateFileRequest{FilePath: filepath.Join(dir, "gone.sdl"), Content: validSDL})
	require.NoError(t, err)
	assert.Empty(t, resp.Diagnostics, "an unsaved file validates from its buffer")
}
