# SDL WASM

The dashboard's simulation, built for the browser. It runs in a Web Worker on goapplib's `wasmhost` (#53): `main.go` serves the `WorkspacePresenter` Connect handler that `services/presenterhost` builds, and the page talks to it through tsappkit's `workerFetch`.

## Build

```bash
make wasmbin   # from the repo root: writes dist/wasm/sdl.wasm and dist/wasm_exec.js
```

`make dash` copies tsappkit's `wasmhost/worker.js` to `dist/wasmhost/worker.js`. The page needs all three files.

## Files

The presenter reads designs from the `designs` mount, which the page fills with `addFiles` before it asks for a design. `@stdlib/` is embedded, and imports by `http(s)://` or `github.com/` URL are fetched during the request. That is safe because wasmhost answers each request on its own goroutine.

`services/presenterhost` has no build tags, so its tests run with `go test`.
