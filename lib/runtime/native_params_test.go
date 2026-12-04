package runtime

import (
	"slices"
	"sort"
	"testing"

	"github.com/panyam/sdl/lib/value"
)

// undeclaredNativeFields are settable Go fields that common.sdl leaves out on
// purpose. Name is the instance name, set by the runtime, not by an override.
var undeclaredNativeFields = []string{"Name"}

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
	comps, err := fi.Decl.GetComponents()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name, c := range comps {
		if c.IsNative {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no native components in common.sdl")
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			native := rt.CreateNativeComponent(comps[name])
			lister, ok := native.(interface{ ParamNames() []string })
			if !ok {
				t.Fatalf("%T does not list its params", native)
			}
			goFields := lister.ParamNames()

			params, _ := comps[name].Params()
			declared := map[string]bool{}
			for _, p := range params {
				pname := p.Name.Value
				declared[pname] = true
				if !slices.Contains(goFields, pname) {
					t.Errorf("param %s has no settable Go field on %T", pname, native)
					continue
				}
				v, _ := native.Get(pname)
				if got := sdlTypeOfValue[v.Type]; got != p.TypeDecl.Name {
					t.Errorf("param %s is declared %s, but the Go field holds %s", pname, p.TypeDecl.Name, got)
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
