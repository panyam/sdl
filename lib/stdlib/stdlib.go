// Package stdlib embeds SDL's standard library, which SDL files import as
// "@stdlib/<file>", e.g. `import ResourcePool from "@stdlib/common.sdl"`.
package stdlib

import (
	"embed"
	"io/fs"
)

//go:embed *.sdl
var files embed.FS

// Files returns a copy of each standard library file, keyed by file name
// (e.g. "common.sdl"), the path after the "@stdlib/" prefix.
func Files() map[string][]byte {
	out := map[string][]byte{}
	entries, _ := fs.ReadDir(files, ".")
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if data, err := files.ReadFile(e.Name()); err == nil {
			out[e.Name()] = data
		}
	}
	return out
}
