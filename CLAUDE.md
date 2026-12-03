
## Understand the Project First
- I am continuing with a previous project.  You will find the summaries in SUMMARY.md files located in the top level as various sub folders.  NEXTSTEPS.md is used to note what has been completed and what are next steps in our roadmap.  Thorougly understand it and give me a recap so we can continue where we left off.

## Coding Style and Conservativeness
- Be conservative on how many comments are you are adding or modifying unless it is absolutely necessary (for example a comment could be contradicting what is going on - in which case it is prudent to modify it).
- When modifying files just focus on areas where the change is required instead of diving into a full fledged refactor.
- Make sure you ignore 'gen' and 'node_modules' as it has a lot of files you wont need for most things and are either auto generated or just package dependencies
- When updating .md files and in commit messages use emojis and flowerly languages sparingly.  We dont want to be too grandios or overpromising.
- Make sure the playwright tool is setup so you can inspect the browser when we are implementing and testing the Dashboard features.
- Do not refer to claude or anthropic or gemini in your commit messages
- Do not rebuild the server - it will be continuosly be rebuilt and run by the air configs.  Output of the server will be written to /tmp/sdlserver.log.  Build errors will also be shown in this log file.
- Find the root cause of an issue before figuring out a solution.  Fix problems.
- Do not create workarounds for issues without asking.  Always find the root cause of an issue and fix it.
- Do not use `as any` casts to suppress TypeScript errors.  Find and fix the root cause.
- The web module automatically builds when files are changed - DO NOT run npm build or npm run build commands.
- Proto files are automatically regenerated when changed - DO NOT run buf generate commands.

## WASM Build Memory
- You can build the wasm binary by simply doing `make wasmbin` in the top level directory but this is being built as files are changed.

## Continuous Builds

Builds for frontend, wasm, backend are all running continuously and can be queried using the `devloop` cli tool.   You have the following devloop commands:
- `devloop config` - Get configuration from running devloop server
- `devloop paths` - List all file patterns being watched
- `devloop trigger <rulename>` - Trigger execution of a specific rule
- `devloop logs <rulename>`  - Stream logs from running devloop server
- `devloop status <rulename>` - Get status of rules from running devloop server

## Summary instructions

- When you are using compact, please focus on test output and code changes
- For the ROADMAP.md always use the top-level ./ROADMAP.md so we have a global view of the roadmap instead of being fragemented in various folders.

## SDL Demo Guidelines
- System definitions in `.sdl` files are the source of truth for simulations (generators, metrics)
- Recipe files (`.recipe`) are optional CLI demo scripts for dynamic scenarios (rate changes, failure injection, narration)
- Recipes are NOT needed for the dashboard — users interact with generators/metrics directly in the UI
- The CLI (`sdl gen update`, `sdl set`, etc.) remains useful for interactive/scripted control

## Session Workflow Memories
- When you checkpoint update all relevant .md files with our latest understanding, statuses and progress in the current session and then commit.

## SDL System Declaration Notes
- Systems declare typed parameters referencing component types. Components handle all composition via `uses`. The `use` keyword has been removed from the language.
- Example:
```
component TwitterArch {
    uses app AppServer(db = database)
    uses database Database()
}

system Twitter(arch TwitterArch) {
    generator("baseline", arch.app.GetTimeline, rate(100))
    metric("timeline_latency", arch.app.GetTimeline, "latency", "p95", 5s)
}
```
- Here `TwitterArch` is a component that composes `AppServer` and `Database`. The system takes it as a parameter.
- `uses x Foo()` (with empty parens) creates a default instance. `uses x Foo(dep = y)` wires dependencies.
- `uses x Foo` (no parens) means the dependency must be provided by a parent component.
- System body only accepts function-call expressions: `generator(...)` and `metric(...)`.
- `generator("name", target.Method, rate(count [, interval]) [, duration])` — declares traffic generators
- `metric("name", target.Method, "type", "aggregation", window)` — declares metrics
- `rate(100)` = 100/s, `rate(1, 5s)` = 1 every 5s. Metric types: "latency", "count", "utilization"
- Both are regular function calls (not keywords) — validated at compile time during inference

## Available commands

- `cd protos && make buf` - To generate protos (or `make buf` from top level)
- `make` or `make all` - Build everything (order: parser -> WASM -> dash -> binary -> run)
- `make dash` - To rebuild the web dashboard
- `make run` - To start the server (go run cmd/sdl/main.go serve)
- `make install` - Install the `sdl` CLI into GOBIN (or GOPATH/bin); `make setup` is the first-time deps + full build
- `make webtest` - Run web unit tests (vitest)
- `make enginecheck` - Engine boundary exercise (#113): goldens, import checks, wasm size, `make exercise`. Its import checks fail until #116 and #111 land
- `make exercise` - End-to-end check of the simulation loop (`scripts/exercise.sh`: serve, load Uber MVP, drive traffic, check metrics and that utilization rises)
- `make recipes` - Run every demo recipe non-interactively against a fresh server (`scripts/check-recipes.sh`)
- `make dashcheck` - Load the dashboard pages in Playwright, light and dark, and fail on console errors (`scripts/dashcheck.sh`). Needs `make wasmbin dash` and, once per Playwright version, `cd web && npx playwright install chromium` (#82)
- `make wasmbin` - Build WASM binaries
- `templar get` - Fetch vendored template dependencies (run from web/templates/)

## Build System Gotchas

- **Build order matters**: `make all` runs parser -> wasmbin -> dash -> binary -> run. `make wasmbin` writes `dist/wasm/sdl.wasm` and `dist/wasm_exec.js`, and `make dash` copies tsappkit's `wasmhost/worker.js` beside the bundle; the page needs all three.
- **Unified dist/**: All build outputs go to `<project>/dist/` (not `web/dist/`). Vite outputs to `../dist`, WASM builds to `dist/wasm/`, server serves from `./dist/`.
- **Asset cache busting**: Vite generates `.vite/manifest.json` in dist/. The Go server reads it at startup and provides `viteJS`/`viteCSS` template functions. No post-build script needed — templates use `{{ viteJS "index.html" }}` and `{{ viteCSS "index.html" }}`.
- **Tailwind content paths**: `web/tailwind.config.js` must scan `./templates/**/*.html` (not `../templates/`). Wrong paths cause Tailwind to purge all utility classes used in Go templates.
- **Test directory**: Tests live in `web/src/.__tests__/` (with dot prefix). Vitest config must reference `.__tests__` not `__tests__`.
- **`make buf`** deletes `gen/` and `web/gen/` before it checks for `protos/buf.yaml` and `buf.gen.yaml`, which are gitignored symlinks to the `.dev` files. Link them first, and install the local plugins `buf.gen.yaml` names at the versions in the committed `gen/` headers. `git checkout -- gen web/gen` undoes a failed run (#65).
- **CI** runs on local-ci (#56). `make ci` runs `scripts/ci.sh`: `ci-go` (workflow check, parser regen check, vet, `go test ./...`, `make exercise`, `make recipes`, #74) and `ci-dash` (wasm, dashboard, `make dashcheck`, #82). Workflows only set up tools and call `make ci-<group>`; new CI commands go in `scripts/ci.sh`. `make hooks` installs the pre-push hook. After a merge, check main's run (`gh run list --branch main -L 1`): two PRs that pass alone can break main together (#129).

## CLI Gotchas

- Many `sdl` commands print `❌ Error` and still exit 0. Scripts must check output, not just exit codes (see `scripts/exercise.sh`, #58).
- `sdl serve` serves the dashboard and the Connect RPCs on one port, :6060. Set `CANVAS_GATEWAY_SERVER_ADDRESS` to run a second server; the CLI reads the same var (#43).

## Dead Code

- Delete dead code; git history keeps it. `web/attic/` was removed in #83, so don't add one back.
- WASM-only Go files (`syscall/js`) need a `js && wasm` build tag, since they can't compile on native platforms.

## Issues and missions

- `~/.claude/skills/retriage/queue.sh` shows the active mission and what's next; conventions are in `~/.claude/skills/retriage/CONVENTIONS.md`.
- A new issue gets a priority (P0–P3) and a `mission_<slug>` link, or `waiting` with its trigger.
- Two missions are active, one per worktree: #107 (`mission_problems`) and #113 (`mission_engine_boundary`). Narrow the queue with `MISSION=mission_<slug> queue.sh`.

## Where to Find Things

- Architecture and patterns: SUMMARY.md
- Roadmap and planning: ROADMAP.md
- Current work and TODOs: NEXTSTEPS.md
- Architectural rules: CONSTRAINTS.md
- Service backends: `services/devenvbe/` (local), `services/connectclient/` (remote), `services/inmem/` (in-memory)
- WASM simulation worker: `cmd/wasm/main.go`, `services/presenterhost/`, `web/src/pages/WorkspaceViewerPage/SimulationWorker.ts` (#53, #89)
- Page/presenter: `services/workspace_presenter.go`, `services/panels.go`
- Workspace manifests: `examples/*/sdl.json`
- Subsystem notes: `web/CLAUDE.md` (templates, dockview, Monaco, simulation worker), `lib/CLAUDE.md` (value types, loader, runtime)

## Imports and @stdlib

- SDL files import the standard library as `@stdlib/common.sdl`, never by relative path. It lives in `lib/stdlib/` and is embedded; the loader resolves `@stdlib/` itself, so don't add mounts for it (#35).
- Named source prefixes (`@name/`) preferred over relative imports.

## Conference Demos

- Uber architecture evolution: `examples/uber/{mvp,intermediate,modern}.{sdl,recipe}`
- Recipes run from the repo root; side by side needs one `sdl serve` per stage (see `examples/uber/README.md`)
- Three terminals + three browser tabs for side-by-side comparison
