package runtime

import (
	"github.com/panyam/sdl/lib/ir"
	"slices"
	"sort"
	"testing"

	"github.com/panyam/sdl/lib/value"
)

// undeclaredNativeFields are settable Go fields that common.sdl leaves out on
// purpose. Name is the instance name, set by the runtime, not by an override.
// Batcher's Policy stays Combined from SDL.
var undeclaredNativeFields = []string{"Name", "Policy"}

var sdlTypeOfValue = map[*value.Type]string{
	value.IntType:   "Int",
	value.FloatType: "Float",
	value.BoolType:  "Bool",
	value.StrType:   "String",
}

// TestNativeParamsMatchGoFields checks common.sdl's native param declarations
// against the Go structs behind them, both ways (#136).
func TestNativeParamsMatchGoFields(t *testing.T) {
	defer QuietTest(t)()
	rt := NewRuntime(newTestLoader().FileSource())
	fi, err := rt.LoadFile("../stdlib/common.sdl")
	if err != nil {
		t.Fatalf("loading common.sdl: %v", err)
	}
	var names []string
	for _, c := range fi.Module.Components {
		if c.Native {
			names = append(names, c.Name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no native components in common.sdl")
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			native := rt.CreateNativeComponent(name)
			lister, ok := native.(interface{ ParamNames() []string })
			if !ok {
				t.Fatalf("%T does not list its params", native)
			}
			goFields := lister.ParamNames()

			declared := map[string]bool{}
			for _, p := range fi.Module.Component(name).Fields {
				if p.Kind != ir.FieldParam {
					continue
				}
				pname := p.Name
				declared[pname] = true
				if !slices.Contains(goFields, pname) {
					t.Errorf("param %s has no settable Go field on %T", pname, native)
					continue
				}
				v, _ := native.Get(pname)
				if got, want := sdlTypeOfValue[v.Type], sdlTypeOfValue[p.Type]; want == "" || got != want {
					t.Errorf("param %s is declared %s, but the Go field holds %s", pname, p.Type, got)
				}
			}
			for _, f := range goFields {
				if !declared[f] && !slices.Contains(undeclaredNativeFields, f) {
					t.Errorf("Go field %s on %T is settable but common.sdl does not declare it", f, native)
				}
			}
		})
	}
}
