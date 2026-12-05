package loader

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/ir"
)

// exampleSystems lists the example .sdl files that declare a system, keyed
// by the name their linked snapshot uses.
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

// loadValidated loads and validates file with a fresh loader.
func loadValidated(t *testing.T, file string) (*Loader, *FileStatus) {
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
	return l, fs
}

// lowerModules lowers file and its imports, imports first.
func lowerModules(t *testing.T, file string) []*ir.Module {
	t.Helper()
	l, fs := loadValidated(t, file)
	mods, err := l.LowerModules(fs)
	if err != nil {
		t.Fatalf("lowering %s: %v", file, err)
	}
	return mods
}

// entries lists the systems the last module, the root, declares.
func entries(mods []*ir.Module) (out []ir.Ref) {
	root := mods[len(mods)-1]
	for _, s := range root.Systems {
		out = append(out, ir.Ref{Module: root.Path, Name: s.Name})
	}
	return
}

var repoRoot, _ = filepath.Abs("../..")

// relPath shortens a module path to one relative to the repo.
func relPath(p string) string {
	if rel, err := filepath.Rel(repoRoot, p); err == nil && !strings.HasPrefix(rel, "..") && filepath.IsAbs(p) {
		return rel
	}
	return p
}

// snapshotName names a module's snapshot after its path.
func snapshotName(path string) string {
	p := strings.TrimPrefix(strings.TrimPrefix(relPath(path), "examples/"), "@")
	return strings.NewReplacer("/", "_", string(filepath.Separator), "_").Replace(strings.TrimSuffix(p, ".sdl"))
}

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func checkSnapshot(t *testing.T, path, got string) {
	t.Helper()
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
}

// TestLowerSnapshots compares each module the examples reach with
// testdata/ir/<module>.ir, once per module, and each example's linked
// program with testdata/ir/<example>.link.ir. -update rewrites them.
func TestLowerSnapshots(t *testing.T) {
	examples := exampleSystems(t)
	modules := map[string]*ir.Module{}
	for _, name := range sortedKeys(examples) {
		mods := lowerModules(t, examples[name])
		for _, m := range mods {
			modules[m.Path] = m
		}
		t.Run(name+".link", func(t *testing.T) {
			p, err := ir.Link(mods, entries(mods))
			if err != nil {
				t.Fatal(err)
			}
			checkSnapshot(t, filepath.Join("testdata", "ir", name+".link.ir"), ir.DumpProgram(p, relPath))
		})
	}
	for _, path := range sortedKeys(modules) {
		name := snapshotName(path)
		t.Run(name, func(t *testing.T) {
			checkSnapshot(t, filepath.Join("testdata", "ir", name+".ir"), ir.DumpModule(modules[path], relPath))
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
	for _, file := range exampleSystems(t) {
		for _, m := range lowerModules(t, file) {
			name := relPath(m.Path)
			for _, c := range m.Components {
				for i, f := range c.Fields {
					if f.Slot != i {
						t.Errorf("%s: %s field %s has slot %d, want %d", name, c.Name, f.Name, f.Slot, i)
					}
				}
				for _, meth := range c.Methods {
					checkLocalSlots(t, name, c.Name+"."+meth.Name, meth.Locals)
				}
			}
			for _, f := range m.Funcs {
				checkLocalSlots(t, name, f.Name, f.Locals)
			}
			for _, s := range m.Systems {
				for i, sp := range s.Params {
					if sp.Slot != i {
						t.Errorf("%s: system %s param %s has slot %d, want %d", name, s.Name, sp.Name, sp.Slot, i)
					}
				}
			}
		}
	}
}

func checkLocalSlots(t *testing.T, module, method string, locals []*ir.Local) {
	t.Helper()
	for i, l := range locals {
		if l.Slot != i {
			t.Errorf("%s: %s local %s has slot %d, want %d", module, method, l.Name, l.Slot, i)
		}
	}
}

// TestLowerModuleDeterministic lowers each module twice against the same
// imported interfaces and expects the same module.
func TestLowerModuleDeterministic(t *testing.T) {
	for _, file := range exampleSystems(t) {
		l, root := loadValidated(t, file)
		mods, err := l.LowerModules(root)
		if err != nil {
			t.Fatal(err)
		}
		ifaces := map[string]*ir.Interface{}
		for _, m := range mods {
			ifaces[m.Path] = m.Interface
		}
		for _, m := range mods {
			reach := map[string]*ir.Interface{}
			for p, i := range ifaces {
				if p != m.Path {
					reach[p] = i
				}
			}
			again, err := LowerModule(l.fileStatuses[m.Path], reach)
			if err != nil {
				t.Fatal(err)
			}
			if diff := firstDiff(ir.DumpModule(m, relPath), ir.DumpModule(again, relPath)); diff != "" {
				t.Errorf("%s lowered twice: %s", relPath(m.Path), diff)
			}
		}
	}
}

const depV1 = `
component Store {
    param Size Int = 10
    method Get() Bool {
        return true
    }
}
`

// depV2 changes Get's body but not its signature.
const depV2 = `
component Store {
    param Size Int = 10
    method Get() Bool {
        let ok = sample dist {
            9 => true
            1 => false
        }
        return ok
    }
}
`

// depV3 drops Get, so a module lowered against depV1 no longer links.
const depV3 = `
component Store {
    param Size Int = 10
    method Put() Bool {
        return true
    }
}
`

const appSrc = `
import Store from "./dep.sdl"

component App {
    uses store = Store(Size = 20)
    method Handle() Bool {
        return store.Get()
    }
}

component Arch {
    uses app = App()
}

system Shop(arch Arch) {
    generator("load", arch.app.Handle, rate(10))
}
`

// lowerApp writes app.sdl and dep.sdl with depSrc into dir and lowers them.
func lowerApp(t *testing.T, dir, depSrc string) (dep, app *ir.Module) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "dep.sdl"), []byte(depSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.sdl"), []byte(appSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	mods := lowerModules(t, filepath.Join(dir, "app.sdl"))
	if len(mods) != 2 {
		t.Fatalf("got %d modules, want dep.sdl and app.sdl", len(mods))
	}
	return mods[0], mods[1]
}

// TestLowerBodyChangeKeepsDependents changes a dependency's method body but
// not its signature, and expects the dependent module to lower the same.
func TestLowerBodyChangeKeepsDependents(t *testing.T) {
	dir := t.TempDir()
	rel := func(p string) string { return strings.TrimPrefix(p, dir+string(filepath.Separator)) }
	dep1, app1 := lowerApp(t, dir, depV1)
	dep2, app2 := lowerApp(t, dir, depV2)
	if ir.DumpModule(dep1, rel) == ir.DumpModule(dep2, rel) {
		t.Fatal("dep.sdl lowered the same after its body changed")
	}
	if diff := firstDiff(ir.DumpInterface(dep1.Interface, rel), ir.DumpInterface(dep2.Interface, rel)); diff != "" {
		t.Errorf("dep.sdl's interface changed with only a body change: %s", diff)
	}
	if diff := firstDiff(ir.DumpModule(app1, rel), ir.DumpModule(app2, rel)); diff != "" {
		t.Errorf("app.sdl lowered differently after only dep.sdl's body changed: %s", diff)
	}
}

// TestLinkErrors links modules whose references don't resolve, and expects
// errors that locate the reference.
func TestLinkErrors(t *testing.T) {
	dir := t.TempDir()
	_, app := lowerApp(t, dir, depV1)
	if err := os.WriteFile(filepath.Join(dir, "dep.sdl"), []byte(depV3), 0o644); err != nil {
		t.Fatal(err)
	}
	dep3 := lowerModules(t, filepath.Join(dir, "dep.sdl"))[0]
	entry := []ir.Ref{{Module: app.Path, Name: "Shop"}}

	_, err := ir.Link([]*ir.Module{app}, entry)
	var lerr *ir.LinkError
	if !errors.As(err, &lerr) || !strings.Contains(lerr.Msg, "not given to Link") || lerr.Span.Start.Line == 0 {
		t.Errorf("linking without dep.sdl: got %v, want a LinkError with a span", err)
	}

	_, err = ir.Link([]*ir.Module{dep3, app}, entry)
	if !errors.As(err, &lerr) || !strings.Contains(err.Error(), "declares no Store.Get") || lerr.Span.Start.Line != 7 {
		t.Errorf("linking against a dep.sdl without Get: got %v, want an error at app.sdl line 7", err)
	}
}

// Two imported modules may declare enums with the same name and variants.
// A value of one of them in a file that imports neither by name lowers to
// the module that declares it, not to a search across reachable interfaces
// (#131).
func TestLowerNamesTheDeclaringModule(t *testing.T) {
	mods := lowerModules(t, "testdata/vendors/app.sdl")
	app := mods[len(mods)-1]
	local := app.Component("App").Method("Serve").Locals[0]
	acme, _ := filepath.Abs("testdata/vendors/acme.sdl")
	if got, want := local.Type.String(), "enum Status { Ok, Fail };"; got != want {
		t.Fatalf("local s has type %s, want %s", got, want)
	}
	info, ok := local.Type.Info.(*ir.EnumTypeInfo)
	if !ok || info.Enum != (ir.Ref{Module: acme, Name: "Status"}) {
		t.Fatalf("local s's enum is %+v, want acme.sdl's Status", local.Type.Info)
	}
}

func TestLowerInterfaceCallDispatches(t *testing.T) {
	mods := lowerModules(t, "testdata/interfaces/app.sdl")
	disks, app := mods[0], mods[len(mods)-1]
	if sig := disks.Interface.Component("Disk"); sig == nil || !sig.Interface || sig.Method("Read") == nil {
		t.Fatalf("disks.sdl exports Disk as %+v, want an interface with Read", sig)
	}
	if c := disks.Component("MyDisk"); c == nil || c.Interface {
		t.Fatalf("MyDisk lowers as %+v, want a component", c)
	}
	ret, ok := app.Component("Store").Method("Get").Body.Stmts[0].(*ir.Return)
	if !ok {
		t.Fatalf("Store.Get starts with %T, want a return", app.Component("Store").Method("Get").Body.Stmts[0])
	}
	call, ok := ret.Value.(*ir.Call)
	if !ok || !call.Dispatch || call.Method.Name != "Disk.Read" {
		t.Fatalf("Store.Get returns %+v, want a dispatched call to Disk.Read", ret.Value)
	}
	if _, err := ir.Link(mods, entries(mods)); err != nil {
		t.Fatal(err)
	}
}
