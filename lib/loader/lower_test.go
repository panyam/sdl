package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/ir"
)

// exampleSystems lists the example .sdl files that declare a system, keyed
// by the name their snapshot uses.
func exampleSystems(t *testing.T) map[string]string {
	t.Helper()
	files, _ := filepath.Glob("../../examples/*/*.sdl")
	top, _ := filepath.Glob("../../examples/*.sdl")
	out := map[string]string{}
	for _, f := range append(files, top...) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), "\nsystem ") {
			continue
		}
		rel, _ := filepath.Rel("../../examples", f)
		out[strings.ReplaceAll(strings.TrimSuffix(rel, ".sdl"), string(filepath.Separator), "_")] = f
	}
	if len(out) == 0 {
		t.Fatal("no example systems found")
	}
	return out
}

// lowerFile loads, validates and lowers file.
func lowerFile(t *testing.T, file string) *ir.Program {
	t.Helper()
	abs, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(abs, "", 0)
	if err != nil {
		t.Fatalf("loading %s: %v", file, err)
	}
	if !l.Validate(fs) {
		t.Fatalf("validating %s: %v", file, fs.Errors)
	}
	p, err := l.Lower(fs)
	if err != nil {
		t.Fatalf("lowering %s: %v", file, err)
	}
	return p
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestLowerSnapshots compares each example's lowered program with
// testdata/ir/<name>.ir. -update rewrites them.
func TestLowerSnapshots(t *testing.T) {
	examples := exampleSystems(t)
	root, _ := filepath.Abs("../..")
	for _, name := range sortedKeys(examples) {
		t.Run(name, func(t *testing.T) {
			p := lowerFile(t, examples[name])
			for _, f := range p.Files {
				if rel, err := filepath.Rel(root, f.Path); err == nil && !strings.HasPrefix(rel, "..") {
					f.Path = rel
				}
			}
			got := ir.Dump(p)
			path := filepath.Join("testdata", "ir", name+".ir")
			if *updateErrorGoldens {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./lib/loader -run LowerSnapshots -update to create it)", err)
			}
			if diff := firstDiff(string(want), got); diff != "" {
				t.Fatalf("%s %s", path, diff)
			}
		})
	}
}

func firstDiff(want, got string) string {
	if want == got {
		return ""
	}
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	n := len(wl)
	if len(gl) > n {
		n = len(gl)
	}
	for i := 0; i < n; i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("differs first at line %d\nwant: %s\ngot:  %s", i+1, w, g)
		}
	}
	return "differs"
}

// TestLowerSlots checks that fields, locals and system parameters are
// numbered 0..n-1 in order.
func TestLowerSlots(t *testing.T) {
	examples := exampleSystems(t)
	for _, name := range sortedKeys(examples) {
		p := lowerFile(t, examples[name])
		for _, c := range p.Components {
			for i, f := range c.Fields {
				if f.Slot != i {
					t.Errorf("%s: %s field %s has slot %d, want %d", name, c.Name, f.Name, f.Slot, i)
				}
			}
			for _, m := range c.Methods {
				checkLocalSlots(t, name, c.Name+"."+m.Name, m.Locals)
			}
		}
		for _, m := range p.Funcs {
			checkLocalSlots(t, name, m.Name, m.Locals)
		}
		for _, s := range p.Systems {
			for i, sp := range s.Params {
				if sp.Slot != i {
					t.Errorf("%s: system %s param %s has slot %d, want %d", name, s.Name, sp.Name, sp.Slot, i)
				}
			}
		}
	}
}

func checkLocalSlots(t *testing.T, example, method string, locals []*ir.Local) {
	t.Helper()
	for i, l := range locals {
		if l.Slot != i {
			t.Errorf("%s: %s local %s has slot %d, want %d", example, method, l.Name, l.Slot, i)
		}
	}
}
