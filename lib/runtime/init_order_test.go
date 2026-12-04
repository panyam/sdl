package runtime

import "testing"

// A parent's arguments reach a component before its defaults and its
// constructed uses fields are evaluated (#149).
func TestParentArgumentsApplyBeforeDefaultsAndChildren(t *testing.T) {
	defer QuietTest(t)()
	sys := parseAndLoad(t, `
import ResourcePool from "@stdlib/common.sdl"
component AppServer {
  param Instances Int = 4
  param Concurrency Int = 8
  param Headroom Int = self.Instances
  uses pool = ResourcePool(Size = self.Instances * self.Concurrency)
  method Handle() Bool { return self.pool.Acquire() }
}
component Worker {
  uses pool ResourcePool
  method Handle() Bool { return self.pool.Acquire() }
}
component Arch {
  uses shared = ResourcePool(Size = 3)
  uses sized = AppServer(Instances = 10)
  uses wired = Worker(pool = shared)
}
system S(arch Arch) {
  generator("a", arch.sized.Handle, rate(1))
  generator("b", arch.wired.Handle, rate(1))
}
`)
	check := func(path, field, want string) {
		t.Helper()
		got, ok := sys.FindComponent(path).Get(field)
		if !ok || got.String() != want {
			t.Errorf("%s.%s = %s, want %s", path, field, got.String(), want)
		}
	}
	check("arch.sized.pool", "Size", "RV(int: 80)")
	check("arch.sized", "Headroom", "RV(int: 10)")
	check("arch.wired.pool", "Size", "RV(int: 3)")

	shared, _ := sys.FindComponent("arch").Get("shared")
	wiredPool, _ := sys.FindComponent("arch.wired").Get("pool")
	if shared.Value != wiredPool.Value {
		t.Errorf("arch.wired.pool is a new pool, want the parent's shared pool")
	}
}
