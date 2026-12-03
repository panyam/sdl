package services

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Nested components are reported by their path from the system, as
// `sdl flows show` prints them (#64).
func TestFlowStateNamesNestedComponents(t *testing.T) {
	_, filename, _, _ := runtime.Caller(0)
	mvp := filepath.Join(filepath.Dir(filename), "..", "examples", "uber", "mvp.sdl")

	dev := newTestDevEnv()
	dev.SetPage(NewConsoleWorkspacePage(false))
	require.NoError(t, dev.LoadFile(mvp))
	require.NoError(t, dev.Use("UberMVP"))
	_, _, _, err := dev.StartAllGenerators()
	require.NoError(t, err)
	defer dev.StopAllGenerators()

	rates, _ := dev.GetFlowState()
	t.Logf("rates: %v", rates)
	require.NotEmpty(t, rates)
	for key := range rates {
		assert.NotContains(t, key, "comp:", "rate key %q uses an internal id", key)
	}
	assert.Contains(t, rates, "arch.database.FindNearestDriver")
}
