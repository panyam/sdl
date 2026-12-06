package loader

import (
	"testing"

	"github.com/panyam/sdl/lib/decl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What inference gives the range forms it accepts (#201). The rejected forms
// are error goldens in testdata/errors/range_*.
func TestRangeTypes(t *testing.T) {
	src := `component Hop {
    param Lat = 8ms .. 12ms
    param Tri = 1 .. 2 .. 9
    param Mixed = 0 .. 1.5
    param D Range[Duration] = 1ms .. 2ms
    param N Range[Int] = 3
    param F Range[Float] = 1 .. 2
    param Timeout Duration = 100ms
    param Bimodal = dist { 50 => 1.0  50 => 2.0 .. 3.0 }
    param Points = dist { 50 => 1.0  50 => 2.0 }
}
component App { uses h = Hop(Lat = 10ms, N = 1 .. 9, F = 4) }
`
	path := writeSDL(t, t.TempDir(), "ranges.sdl", src)
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)
	require.True(t, l.Validate(fs), "%v", fs.Errors)

	hop := fs.FileDecl.Declarations[0].(*decl.ComponentDecl)
	want := map[string]string{
		"Lat": "Range[float]", "Tri": "Range[int]", "Mixed": "Range[float]",
		"D": "Range[float]", "N": "Range[int]", "F": "Range[float]", "Timeout": "float",
		"Bimodal": "Outcomes[Range[float]]", "Points": "Outcomes[float]",
	}
	for name, typ := range want {
		p, err := hop.GetParam(name)
		require.NoError(t, err)
		require.NotNil(t, p, name)
		assert.Equal(t, typ, fs.Facts.Types.Of(p.Name).String(), name)
	}
}

func TestSampleGivesTheRangesElementType(t *testing.T) {
	src := `component Hop {
    method A() Float { return sample 8ms .. 12ms }
    method B() Int { return sample 1 .. 3 }
    method C() Float { return sample dist { 90 => 2ms, 10 => 20ms .. 30ms .. 80ms } }
    method D() Int { return sample dist { 50 => 1 .. 2  50 => 7 } }
}
`
	path := writeSDL(t, t.TempDir(), "sample.sdl", src)
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)
	assert.True(t, l.Validate(fs), "%v", fs.Errors)
}

// `using` gives a Range[float], and a family name means nothing outside
// `using`, so it stays usable as a local (#202).
func TestRangeFamilies(t *testing.T) {
	src := `component Hop {
    param Tail = 5ms .. 500ms using lognormal(20ms, 120ms)
    param Median Float = 0.02
    param Mixed = dist { 95 => 8ms .. 12ms, 5 => 50ms .. 2s using lognormal(200ms, 1s) }
    method Computed() Float {
        let lognormal = 3
        return sample 0.005 .. 0.5 using lognormal(self.Median, 0.12)
    }
}
`
	path := writeSDL(t, t.TempDir(), "families.sdl", src)
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)
	require.True(t, l.Validate(fs), "%v", fs.Errors)
	hop := fs.FileDecl.Declarations[0].(*decl.ComponentDecl)
	p, err := hop.GetParam("Tail")
	require.NoError(t, err)
	assert.Equal(t, "Range[float]", fs.Facts.Types.Of(p.Name).String())
	p, err = hop.GetParam("Mixed")
	require.NoError(t, err)
	assert.Equal(t, "Outcomes[Range[float]]", fs.Facts.Types.Of(p.Name).String())
}
