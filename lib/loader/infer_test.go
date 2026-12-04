package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReturnParamFromTypedMethod(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.sdl")
	src := `component Disk {
    param V Int = 1
    method Read() Int { return self.V }
}
`
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))

	l := NewLoader(nil, nil, 10)
	ok := false
	assert.NotPanics(t, func() { ok = l.LoadFilesAndValidate(path) })
	assert.True(t, ok, "returning an Int param from an Int method should validate")
}
