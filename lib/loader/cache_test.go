package loader

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/panyam/sdl/lib/ir"
)

// depV4 adds a method to depV1's Store, which changes its interface.
const depV4 = `
component Store {
    param Size Int = 10
    method Get() Bool {
        return true
    }
    method Put() Bool {
        return true
    }
}
`

// cachedApp writes app.sdl and dep.sdl with depSrc into dir, and returns a
// loader's FileSource and app.sdl's path.
func cachedApp(t *testing.T, dir, depSrc string) (*Loader, func(string) (*ir.Program, string, error), string) {
	t.Helper()
	writeFile(t, dir, "dep.sdl", depSrc)
	writeFile(t, dir, "app.sdl", appSrc)
	l := NewLoader(nil, nil, 10)
	return l, l.FileSource(), filepath.Join(dir, "app.sdl")
}

func writeFile(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

// load calls src on path, and returns the program and how many modules it
// lowered.
func load(t *testing.T, l *Loader, src func(string) (*ir.Program, string, error), path string) (*ir.Program, int) {
	t.Helper()
	before := l.lowerings
	p, _, err := src(path)
	if err != nil {
		t.Fatal(err)
	}
	return p, l.lowerings - before
}

// Loading a file again, with nothing changed, lowers nothing and returns the
// same program (#135).
func TestReloadUnchangedLowersNothing(t *testing.T) {
	l, src, app := cachedApp(t, t.TempDir(), depV1)
	first, n := load(t, l, src, app)
	if n != 2 {
		t.Fatalf("first load lowered %d modules, want 2", n)
	}
	again, n := load(t, l, src, app)
	if n != 0 {
		t.Errorf("second load lowered %d modules, want 0", n)
	}
	if again != first {
		t.Errorf("second load returned a new program")
	}
}

// A body edit in dep.sdl re-lowers dep.sdl alone and relinks. A signature
// edit re-lowers app.sdl too, since app.sdl was lowered against dep.sdl's
// interface (#135).
func TestEditLowersWhatChanged(t *testing.T) {
	dir := t.TempDir()
	l, src, app := cachedApp(t, dir, depV1)
	first, _ := load(t, l, src, app)

	writeFile(t, dir, "dep.sdl", depV2)
	body, n := load(t, l, src, app)
	if n != 1 {
		t.Errorf("a body edit lowered %d modules, want 1", n)
	}
	if body == first {
		t.Errorf("a body edit returned the old program")
	}

	writeFile(t, dir, "dep.sdl", depV4)
	sig, n := load(t, l, src, app)
	if n != 2 {
		t.Errorf("a signature edit lowered %d modules, want 2", n)
	}
	if sig.Module(filepath.Join(dir, "dep.sdl")).Component("Store").Method("Put") == nil {
		t.Errorf("the program after a signature edit has no Store.Put")
	}
}

// Editing the root file shows the edit: the program has the renamed system.
func TestReloadSeesAnEditedRoot(t *testing.T) {
	dir := t.TempDir()
	l, src, app := cachedApp(t, dir, depV1)
	load(t, l, src, app)
	writeFile(t, dir, "app.sdl", appSrc[:len(appSrc)-len("system Shop(arch Arch) {\n    generator(\"load\", arch.app.Handle, rate(10))\n}\n")]+
		"system Mall(arch Arch) {\n    generator(\"load\", arch.app.Handle, rate(10))\n}\n")
	p, _ := load(t, l, src, app)
	if len(p.Systems) != 1 || p.Systems[0].Ref.Name != "Mall" {
		t.Errorf("after renaming Shop to Mall the program has systems %v", p.Systems)
	}
}

// An interface's hash stays the same across a body edit and changes with a
// signature. A module's hash changes with its source (#135).
func TestHashes(t *testing.T) {
	dir := t.TempDir()
	dep1, app1 := lowerApp(t, dir, depV1)
	dep2, app2 := lowerApp(t, dir, depV2)
	dep4, _ := lowerApp(t, dir, depV4)
	for _, m := range []*ir.Module{dep1, dep2, dep4, app1} {
		if m.Hash == "" || m.Interface.Hash == "" {
			t.Fatalf("%s has an empty hash", m.Path)
		}
	}
	if dep1.Interface.Hash != dep2.Interface.Hash {
		t.Errorf("a body edit changed dep.sdl's interface hash")
	}
	if dep1.Interface.Hash == dep4.Interface.Hash {
		t.Errorf("adding Store.Put left dep.sdl's interface hash alone")
	}
	if dep1.Hash == dep2.Hash {
		t.Errorf("a body edit left dep.sdl's module hash alone")
	}
	if app1.Hash != app2.Hash {
		t.Errorf("a body edit in dep.sdl changed app.sdl's module hash")
	}
}
