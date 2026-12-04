//go:build js && wasm

// The dashboard's simulation, run in a Web Worker by goapplib's wasmhost. The
// page reaches the WorkspacePresenter over Connect through tsappkit's
// workerFetch and gets its updates from the WatchWorkspace stream (#53).
package main

import (
	"github.com/panyam/goapplib/wasmhost"
	"github.com/panyam/sdl/services/presenterhost"
)

func main() {
	h := wasmhost.New("sdl")
	h.Serve(presenterhost.Handler(h, jsFetcher{}))
}
