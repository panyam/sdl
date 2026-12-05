package runtime

import (
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/core"
)

const interfaceSDL = `import ResourcePool from "@stdlib/common.sdl"
interface Disk { method Read() Int }
interface Pool { method Acquire() Bool }
component MyDisk { method Read() Int { return 2 } }
component OtherDisk { method Read() Int { return 3 } }
component FakePool { method Acquire() Bool { return false } }
component Store {
  uses d Disk
  method Get() Int { return self.d.Read() }
}
component Gate {
  uses p Pool
  method Enter() Bool { return self.p.Acquire() }
}
component PoolUser {
  uses p ResourcePool
  method Enter() Bool { return self.p.Acquire() }
}
component Arch {
  uses mine = MyDisk()
  uses other = OtherDisk()
  uses fake = FakePool()
  uses real = ResourcePool(Size = 4)
  uses store = Store(d = mine)
  uses otherStore = Store(d = other)
  uses gate = Gate(p = real)
  uses user = PoolUser(p = fake)
}
system S(arch Arch) {
  generator("load", arch.store.Get, rate(10))
  generator("direct", arch.store.d.Read, rate(5))
}
`

func callTarget(t *testing.T, sys *SystemInstance, path, method string) string {
	t.Helper()
	eval := NewSimpleEvalWithSeed(sys.File, nil, 1)
	var tm core.Duration
	res, err := eval.Call(sys.Env.Push(), path, method, &tm)
	if err != nil {
		t.Fatalf("%s.%s: %v", path, method, err)
	}
	return res.String()
}

func TestInterfaceCallRunsTheWiredComponent(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, interfaceSDL)
	for _, tc := range []struct{ path, method, want string }{
		{"arch.store", "Get", "RV(int: 2)"},
		{"arch.otherStore", "Get", "RV(int: 3)"},
		{"arch.store.d", "Read", "RV(int: 2)"},
		{"arch.gate", "Enter", "RV(bool: true)"},
		{"arch.user", "Enter", "RV(bool: false)"},
	} {
		if got := callTarget(t, sys, tc.path, tc.method); got != tc.want {
			t.Errorf("%s.%s = %s, want %s", tc.path, tc.method, got, tc.want)
		}
	}
}

func TestInterfaceFlowReachesTheWiredComponent(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, interfaceSDL)
	store := sys.FindComponent("arch.store")
	mine := sys.FindComponent("arch.mine")
	other := sys.FindComponent("arch.other")
	result := SolveSystemFlowsRuntime([]GeneratorEntryPointRuntime{
		{Component: store, Method: "Get", Rate: 10, GeneratorID: "g"},
	}, NewFlowScope(sys.Env))
	if got := result.GetRate(mine, "Read"); got != 10 {
		t.Errorf("arch.mine.Read gets %.2f RPS, want 10", got)
	}
	if got := result.GetRate(other, "Read"); got != 0 {
		t.Errorf("arch.other.Read gets %.2f RPS, want 0", got)
	}
}

func TestInterfacePathStopsAtTheDeclaredInterface(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, interfaceSDL)
	var b strings.Builder
	writePaths(&b, sys, "arch.store", "Get")
	want := `
paths arch.store.Get
  Store.Get
    edge edge_1 calls
      Disk.Read
`
	if got := b.String(); got != want {
		t.Errorf("paths through an interface field:\n%s\nwant:\n%s", got, want)
	}
}
