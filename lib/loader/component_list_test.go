package loader

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The list forms inference accepts (#224). The rejected forms are error
// goldens in testdata/errors/list_*.
func TestComponentListsValidate(t *testing.T) {
	src := `import WaitAll, HttpStatusCode from "@stdlib/common.sdl"
component Disk {
    param Profile String = "HDD"
    method Read() HttpStatusCode { return HttpStatusCode.Ok }
}
interface Reader { method Read() HttpStatusCode }
component Farm {
    param N Int = 2
    uses shared List[Disk]
    uses disks = List[Disk](self.N * 2, Profile = "SSD")
    method Count() Int { return len(self.disks) + len(self.shared) }
    method Any() HttpStatusCode {
        let d = sample self.shared
        return d.Read()
    }
    method All() Bool {
        for d in self.disks { d.Read() }
        let reads = gobatch d in self.disks { return d.Read() }
        let done = wait reads using WaitAll(HttpStatusCode.Ok)
        return done == HttpStatusCode.Ok
    }
}
component ShadowsLen {
    method len(x Int) Int { return x }
    method M() Int { return len(3) }
}
component Arch {
    uses pool = List[Disk](4)
    uses farm = Farm(shared = pool)
}
system S(arch Arch) {
    generator("g", arch.farm.All, rate(10))
    metric("disk_reads", arch.farm.disks.Read, "latency", "p95", 5s)
}
`
	path := writeSDL(t, t.TempDir(), "lists.sdl", src)
	l := NewLoader(nil, nil, 10)
	fs, err := l.LoadFile(path, "", 0)
	require.NoError(t, err)
	require.True(t, l.Validate(fs), "%v", fs.Errors)
}
