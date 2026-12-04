// Package presenterhost runs the dashboard's WorkspacePresenter inside a goapplib
// wasmhost.Host, so the page reaches it over Connect from a Web Worker (#53).
//
// wasmhost answers each request on its own goroutine, so a handler may wait on
// the browser: an import from an http(s) or github.com URL fetches mid-request
// without deadlocking the page. The page pushes design sources into the
// "designs" mount before it asks the presenter to load them, since a worker has
// no DOM to read them from.
package presenterhost

import (
	"io/fs"
	"net/http"

	"github.com/panyam/goapplib/wasmhost"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
	"github.com/panyam/sdl/lib/loader"
	"github.com/panyam/sdl/lib/stdlib"
	"github.com/panyam/sdl/services"
)

// DesignsMount is the wasmhost mount the page fills with design sources. Its
// files load as "/designs/<name>".
const DesignsMount = "designs"

// Handler builds the presenter over h's mounts and returns its Connect handler.
// f fetches imports by URL.
func Handler(h *wasmhost.Host, f loader.Fetcher) http.Handler {
	devEnv := services.NewDevEnv(loader.NewFileSystemResolver(FileSystem(h.Root(), f)))
	events := services.NewWorkspaceEvents()
	devEnv.SetPage(events)
	presenter := services.NewWorkspacePresenter(devEnv)
	presenter.Events = events

	mux := http.NewServeMux()
	mux.Handle(sdlv1connect.NewWorkspacePresenterHandler(presenter))
	return mux
}

// FileSystem is the loader's view of root, wasmhost's mount table: designs from
// the page, the embedded stdlib, and imports fetched by URL through f.
func FileSystem(root fs.FS, f loader.Fetcher) loader.FileSystem {
	cfs := loader.NewCompositeFS()
	designs, _ := fs.Sub(root, DesignsMount)
	cfs.Mount("/"+DesignsMount+"/", loader.NewFSFileSystem(designs))
	cfs.Mount("/workspace/", loader.NewMemoryFS())

	stdlibFS := loader.NewMemoryFS()
	stdlibFS.PreloadFiles(stdlib.Files())
	cfs.Mount("@stdlib/", stdlibFS)

	urls := loader.NewHTTPFileSystem("", f)
	cfs.Mount("https://", urls)
	cfs.Mount("http://", urls)
	cfs.Mount("github.com/", loader.NewGitHubFS(f))
	return cfs
}
