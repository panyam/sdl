package runtime

import (
	"github.com/panyam/sdl/lib/core"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadFileReportsAnUnwiredDependency(t *testing.T) {
	defer QuietTest(t)()
	fi, err := NewRuntime(newTestLoader().FileSource()).LoadFile("../../test/fixtures/unwired_dependency.sdl")
	require.Nil(t, fi)
	require.EqualError(t, err, "../../test/fixtures/unwired_dependency.sdl:8:5: dependency 'store' of component 'Unwired' is never wired: system UnwiredDependency creates app as a parameter, which can't set app.store")
}

func TestCallReturnsDivisionByZero(t *testing.T) {
	defer QuietTest(t)()
	sys := loadFixtureSystem(t, "DivideByZero")

	var now core.Duration
	_, err := NewSimpleEval(sys.File, nil).Call(sys.Env.Push(), "app", "Divide", &now)
	require.EqualError(t, err, "Line 6, Col 16: /: division by zero")

	got, err := NewSimpleEval(sys.File, nil).Call(sys.Env.Push(), "app", "Ok", &now)
	require.NoError(t, err)
	require.Equal(t, int64(1), got.IntVal())
}

func loadFixtureSystem(t *testing.T, name string) *SystemInstance {
	t.Helper()
	fi, err := NewRuntime(newTestLoader().FileSource()).LoadFile("../../test/fixtures/runtime_errors.sdl")
	require.NoError(t, err)
	sys, _, err := fi.NewSystem(name, true)
	require.NoError(t, err)
	return sys
}

func TestBinaryOperators(t *testing.T) {
	defer QuietTest(t)()
	sys := loadFixtureSystem(t, "Operators")
	for _, tc := range []struct {
		method string
		want   any
		time   core.Duration
	}{
		{"Arith", 8.0, 0},
		{"IntDiv", int64(3), 0},
		{"Mod", int64(1), 0},
		{"Less", true, 0},
		{"Join", "ab", 0},
		{"EnumEq", true, 0},
		{"EnumNe", false, 0},
		{"ShortAnd", false, 0},
		{"ShortOr", true, 0},
		{"FullAnd", true, 0.01},
	} {
		t.Run(tc.method, func(t *testing.T) {
			var now core.Duration
			got, err := NewSimpleEval(sys.File, nil).Call(sys.Env.Push(), "ops", tc.method, &now)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Value)
			require.InDelta(t, float64(tc.time), float64(now), 1e-9)
		})
	}
}
