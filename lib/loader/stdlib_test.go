package loader

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultLoaderResolvesStdlib(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.sdl")
	src := `import ResourcePool from "@stdlib/common.sdl"

component App {
    uses pool = ResourcePool(Size = 2)
}
`
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))

	l := NewLoader(nil, nil, 10)
	assert.True(t, l.LoadFilesAndValidate(path), "a loader with no resolver should resolve @stdlib/")
}

func TestDefaultLoaderResolvesPatterns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.sdl")
	src := `import AppServer from "@patterns/compute.sdl"

component Arch {
    uses app = AppServer(Instances = 2)
}
`
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))

	l := NewLoader(nil, nil, 10)
	assert.True(t, l.LoadFilesAndValidate(path), "a loader with no resolver should resolve @patterns/")
}

func TestMountPrefixOverridesStdlib(t *testing.T) {
	override := NewMemoryFS()
	override.PreloadFiles(map[string][]byte{"common.sdl": []byte("native component Only {\n  method Run() Bool\n}\n")})

	l := NewLoader(nil, nil, 10)
	l.MountPrefix("@stdlib/", override)

	fs, err := l.LoadFile("@stdlib/common.sdl", "", 0)
	require.NoError(t, err)
	assert.Equal(t, "@stdlib/common.sdl", fs.FullPath)
	only, err := fs.FileDecl.GetComponent("Only")
	require.NoError(t, err)
	assert.NotNil(t, only, "the mounted file should replace the embedded one")
}

func TestExamplesLoadWithDefaultLoader(t *testing.T) {
	_, thisFile, _, _ := goruntime.Caller(0)
	examples := filepath.Join(filepath.Dir(thisFile), "..", "..", "examples")

	var files []string
	require.NoError(t, filepath.Walk(examples, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Ext(p) == ".sdl" {
			files = append(files, p)
		}
		return err
	}))
	require.NotEmpty(t, files)

	for _, f := range files {
		rel, _ := filepath.Rel(examples, f)
		t.Run(rel, func(t *testing.T) {
			l := NewLoader(nil, nil, 10)
			assert.True(t, l.LoadFilesAndValidate(f))
		})
	}
}
