package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Refresh keeps the FileInstance of every file whose program didn't change,
// replaces an importer's after its dependency changed, and drops one that no
// longer loads (#181).
func TestRefreshReloadsImporters(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.sdl"), filepath.Join(dir, "b.sdl")
	require.NoError(t, os.WriteFile(b, []byte("component Store {\n  method Get() Int { return 1 }\n}\n"), 0o644))
	require.NoError(t, os.WriteFile(a, []byte("import Store from \"./b.sdl\"\ncomponent App {\n  uses s = Store()\n  method Run() Int { return s.Get() }\n}\nsystem A(app App) {}\n"), 0o644))
	rt := NewRuntime(newTestLoader().FileSource())
	ai, err := rt.LoadFile(a)
	require.NoError(t, err)
	_, err = rt.LoadFile(b)
	require.NoError(t, err)

	changed, failed := rt.Refresh(b)
	assert.Empty(t, changed)
	assert.Empty(t, failed)

	require.NoError(t, os.WriteFile(b, []byte("component Store {\n  method Get() Int { return 2 }\n}\n"), 0o644))
	_, err = rt.LoadFile(b)
	require.NoError(t, err)
	changed, failed = rt.Refresh(b)
	assert.Empty(t, failed)
	require.Len(t, changed, 1)
	assert.Equal(t, a, changed[0].Module.Path)
	assert.NotSame(t, ai, changed[0])

	require.NoError(t, os.WriteFile(b, []byte("component Store {\n  method Fetch() Int { return 2 }\n}\n"), 0o644))
	_, err = rt.LoadFile(b)
	require.NoError(t, err)
	changed, failed = rt.Refresh(b)
	assert.Empty(t, changed)
	require.Contains(t, failed, a)
	assert.NotContains(t, rt.AvailableSystems(), "A")
}
