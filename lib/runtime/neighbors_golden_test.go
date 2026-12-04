package runtime

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNeighborGoldens pins NeighborsFromMethod, which draws the system
// diagram's edges, for every method of every SDL component instance in the
// examples. A method whose walk panics is recorded as a panic.
func TestNeighborGoldens(t *testing.T) {
	defer QuietTest(t)()
	for _, ex := range exampleFiles(t) {
		fi, names := loadExample(t, ex.file)
		if len(names) == 0 {
			continue
		}
		var b strings.Builder
		for _, sysName := range names {
			sys := newExampleSystem(t, fi, sysName)
			fmt.Fprintf(&b, "system %s\n", sysName)
			paths := sys.ComponentPaths()
			var insts []*ComponentInstance
			for ci := range paths {
				if !ci.IsNative {
					insts = append(insts, ci)
				}
			}
			sort.Slice(insts, func(i, j int) bool { return paths[insts[i]] < paths[insts[j]] })
			for _, ci := range insts {
				for _, m := range ci.Component.Methods {
					fmt.Fprintf(&b, "\n%s %s.%s\n", paths[ci], ci.Component.Name, m.Name)
					for _, line := range neighborLines(ci, m.Name, paths) {
						fmt.Fprintf(&b, "  %s\n", line)
					}
				}
			}
		}
		t.Run(ex.name, func(t *testing.T) {
			checkGolden(t, filepath.Join("testdata", "golden", "neighbors", ex.name+".neighbors"), b.String())
		})
	}
}

func neighborLines(ci *ComponentInstance, method string, paths map[*ComponentInstance]string) (out []string) {
	defer func() {
		if r := recover(); r != nil {
			out = []string{"panic"}
		}
	}()
	for _, n := range ci.NeighborsFromMethod(method) {
		out = append(out, fmt.Sprintf("%s %s.%s", paths[n.Component], n.Component.Component.Name, n.MethodName))
	}
	sort.Strings(out)
	return out
}
