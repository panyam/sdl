package runtime

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewSystemReportsAnUnwiredDependency(t *testing.T) {
	defer QuietTest(t)()
	fi, err := NewRuntime(newTestLoader().FileSource()).LoadFile("../../test/fixtures/runtime_errors.sdl")
	require.NoError(t, err)

	sys, _, err := fi.NewSystem("UnwiredDependency", true)
	require.Nil(t, sys)
	require.ErrorContains(t, err, "Line: 18, Col: 26 - Uninitialized Dependency: Unwired.store")
}
