# Constraints

> Architectural rules for this project. Validated by `/stack-audit`.

## Constraints

### Panel/Page Interfaces Over WASM Types
**Rule**: Service-layer code must reference pages via Go interfaces (WorkspacePage), never via generated client types. The browser's implementation is `services.WorkspaceEvents`, which the presenter streams to the page over `WatchWorkspace` (#53). This enables alternative implementations (ConsoleWorkspacePage, test mocks) without WASM build tags.
**Why**: Coupling services to WASM types makes them untestable with `go test` and prevents reuse in non-browser contexts (CLI, server-side). The lilbattle project uses the same pattern.
**Verify**: `grep -rn 'wasmservices\.\|WorkspacePageClient\|DashboardPageClient' services/ --include='*.go' | grep -v '_test.go'`
**Scope**: services/

### No Canvas Types in Active Code
**Rule**: Canvas, CanvasService, CanvasViewPresenter are removed. All active code uses WorkspaceService, WorkspacePresenter, DevEnv. Canvas files are in `web/attic/`.
**Why**: Canvas was a pass-through to SystemInstance. DevEnv replaced it (#34). WorkspaceService is the unified service interface (#40).
**Verify**: `grep -rn 'CanvasService\|NewCanvas\b' services/ cmd/ web/server/ --include='*.go' | grep -v attic | grep -v gen/`
**Scope**: project-wide

### Service Backends Follow Lilbattle Pattern
**Rule**: Service backends live in sub-packages named by storage type: `devenvbe/` (local DevEnv), `connectclient/` (remote, over Connect), `inmem/` (in-memory CRUD). All use proto request/response types.
**Why**: Consistent with lilbattle's `fsbe/`, `gormbe/`, `connectclient/` pattern. Enables shared CLI lib extraction.
**Verify**: manual
**Scope**: services/

### No Workarounds Without Root Cause
**Rule**: Always find the root cause of an issue before proposing a fix. Never create workarounds without asking.
**Why**: Workarounds accumulate and hide the real problem.
**Verify**: manual
**Scope**: project-wide

### @stdlib Comes From the Loader
**Rule**: `@stdlib/` resolves inside `loader.NewLoader` from the embedded `lib/stdlib`. Callers don't mount it or keep their own copy of `common.sdl`. The one exception is WASM's file-explorer mount, which reads `stdlib.Files()`.
**Why**: three hand-made mounts from three copies left the CLI with none, and `serve` worked only inside the repo (#35).
**Verify**: `grep -rn 'Mount("@stdlib/"' --include='*.go' . | grep -v -e _test.go -e cmd/wasm/ -e attic/` returns nothing, and `find . -name common.sdl -not -path '*/node_modules/*'` lists only `lib/stdlib/common.sdl`
**Scope**: project-wide
