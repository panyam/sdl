// Package patterns embeds SDL's pattern library, which SDL files import as
// "@patterns/<file>", e.g. `import AppServer from "@patterns/compute.sdl"`.
// A pattern is an SDL component built from stdlib parts; docs/PATTERNS.md
// has the design and lists which patterns exist (#102, #103).
package patterns

import (
	"embed"
	"io/fs"
)

//go:embed *.sdl
var files embed.FS

// Files returns a copy of each pattern file, keyed by file name (e.g.
// "compute.sdl"), the path after the "@patterns/" prefix.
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
