package services

import (
	"io"
	"strings"
	"sync"

	"github.com/panyam/sdl/lib/loader"
)

// validator loads edited buffers with a loader of its own, so a check never
// touches the runtime's loaded files or the active system.
type validator struct {
	lock    sync.Mutex
	overlay *overlayResolver
	loader  *loader.Loader
}

func newValidator(resolver loader.FileResolver) *validator {
	overlay := &overlayResolver{inner: resolver}
	return &validator{overlay: overlay, loader: loader.NewLoader(nil, overlay, 10)}
}

// overlayResolver serves content for path, and every other file from inner.
type overlayResolver struct {
	inner   loader.FileResolver
	path    string
	content string
}

func (o *overlayResolver) Resolve(importerPath, importPath string, open bool) (io.ReadCloser, string, error) {
	if importerPath == "" && importPath == o.path {
		canonical := o.path
		if _, c, err := o.inner.Resolve(importerPath, importPath, false); err == nil {
			canonical = c
		}
		if !open {
			return nil, canonical, nil
		}
		return io.NopCloser(strings.NewReader(o.content)), canonical, nil
	}
	return o.inner.Resolve(importerPath, importPath, open)
}

// ValidateFile returns the parse and validation errors in content as if it
// were saved at path. It saves nothing and leaves the loaded files and the
// active system alone. An error with a position is a *decl.SourceError, and
// an error in a file that path imports is reported at that import.
func (d *DevEnv) ValidateFile(path, content string) []error {
	v := d.validator
	v.lock.Lock()
	defer v.lock.Unlock()
	v.overlay.path, v.overlay.content = path, content
	fs, err := v.loader.LoadFile(path, "", 0)
	if fs == nil {
		return []error{err}
	}
	if !fs.HasErrors() {
		v.loader.Validate(fs)
	}
	return fs.Errors
}
