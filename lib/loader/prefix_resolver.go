package loader

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/panyam/sdl/lib/patterns"
	"github.com/panyam/sdl/lib/stdlib"
)

// StdlibPrefix is the import prefix for SDL's embedded standard library.
const StdlibPrefix = "@stdlib/"

// PatternsPrefix is the import prefix for SDL's embedded pattern library.
const PatternsPrefix = "@patterns/"

// prefixResolver serves imports under mounted prefixes (e.g. "@stdlib/") from
// their own FileSystem, and passes every other import to next.
type prefixResolver struct {
	mu     sync.RWMutex
	mounts map[string]FileSystem
	next   FileResolver
}

func newPrefixResolver(next FileResolver) *prefixResolver {
	stdlibFS := NewMemoryFS()
	stdlibFS.PreloadFiles(stdlib.Files())
	patternsFS := NewMemoryFS()
	patternsFS.PreloadFiles(patterns.Files())
	return &prefixResolver{
		mounts: map[string]FileSystem{StdlibPrefix: stdlibFS, PatternsPrefix: patternsFS},
		next:   next,
	}
}

func (r *prefixResolver) mount(prefix string, fs FileSystem) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mounts[prefix] = fs
}

// match returns the FileSystem for the longest mounted prefix of path, and
// path with that prefix removed.
func (r *prefixResolver) match(path string) (FileSystem, string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	best := ""
	for prefix := range r.mounts {
		if strings.HasPrefix(path, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best == "" {
		return nil, "", false
	}
	return r.mounts[best], strings.TrimPrefix(path, best), true
}

// Resolve implements FileResolver. A mounted import's canonical path is the
// import path itself (e.g. "@stdlib/common.sdl"), wherever it is imported from.
func (r *prefixResolver) Resolve(importerPath, importPath string, open bool) (io.ReadCloser, string, error) {
	fs, rel, ok := r.match(importPath)
	if !ok {
		return r.next.Resolve(importerPath, importPath, open)
	}
	if !fs.Exists(rel) {
		return nil, "", fmt.Errorf("file not found: %s", importPath)
	}
	if !open {
		return nil, importPath, nil
	}
	data, err := fs.ReadFile(rel)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read %s: %w", importPath, err)
	}
	return io.NopCloser(bytes.NewReader(data)), importPath, nil
}
