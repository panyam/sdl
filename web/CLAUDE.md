# web/ notes

Loaded when a session works in `web/`. The root CLAUDE.md covers builds and repo-wide rules.

## Template System (Templar)

- Templates use templar vendoring with `@source/` prefix syntax for external dependencies
- Config: `web/templates/templar.yaml` defines sources (currently goapplib)
- Vendored templates: `web/templates/templar_modules/` (checked into git, like go vendor/)
- To update vendored templates: `cd web/templates && go run github.com/panyam/templar/cmd/templar@v0.1.4 get`
- Template references must use `@goapplib/...` prefix (not bare `goapplib/...`)
- Go server uses `tmplr.NewSourceLoaderFromConfig()` to resolve `@source/` paths
- SDL BasePage.html extends GoalBase:BasePage — all pages must define `PostBodySection` block (even if empty)

## Template Block Names (SDL BasePage)

The SDL BasePage extends goapplib BasePage with these mappings:
- `GoalBase:CSSSection` -> `SDLCSSSection`
- `GoalBase:HeaderSection` -> `SDLHeaderSection`
- `GoalBase:BodySection` -> `BodySection`
- `GoalBase:AppContainerSection` -> `SDLAppContainerSection`
- `GoalBase:AppScriptSection` -> `SDLAppScriptSection`
- `GoalBase:PostScriptsSection` -> `PostBodySection`

Pages that include BasePage.html must define: `BodySection`, `PostBodySection`, optionally `ExtraHeadSection`.

## tsappkit (TypeScript dependency)

- `@panyam/tsappkit` comes from npm. Keep its version in step with goapplib in go.mod and the `ref:` in `web/templates/templar.yaml` (#55)
- `web/pnpm-workspace.yaml` allows esbuild's install script and exempts fresh tsappkit releases from pnpm's minimum release age
- Provides: EventBus, BasePage, LCMComponent, ThemeManager, LifecycleController

## EntityListingData URL Formats

- goapplib EntityListingData uses `fmt.Sprintf(ViewUrlFormat, id)` for links
- URL format strings must contain `%s` placeholder for the entity ID
- Example: `/canvases/%s/view` not `/canvases`

## Dock

- The workspace dock is `@panyam/tsappkit-dock`'s `createDock` over dockview-core 8 (#85). Panels are the `PANELS` registry in `WorkspaceViewerPageDockView.ts`; each panel keeps one host element, so its content survives moves and closes.
- The layout is saved in `localStorage` under `sdl.workspace.dock`. Renaming a panel id drops it from saved layouts.
- The dock follows `<html data-theme>` itself and applies `dockview-theme-dark`/`-light`; sdl's overrides of those classes are in `web/src/style.css`. dockview 8's stylesheet comes from the `dockview` package.
- Panel content needs explicit `bg-white dark:bg-gray-900` (dockview themes chrome, not content).

## Monaco Editor Theming

- Monaco theme is global (`monaco.editor.setTheme()`), not per-editor
- Define light+dark variants for custom languages: `sdl-dark`/`sdl-light`, `recipe-dark`/`recipe-light`
- Don't hardcode `editor.background` in custom themes — inherit from `vs`/`vs-dark` base
- Known issue: theme toggle doesn't update Monaco editors (needs investigation)
- Error markers: `TabbedEditor.setValidator` sends a design's buffer to the `ValidateFile` RPC 400ms after typing stops, and drops replies for an older model version (#110).
- `/workspaces/<id>/view` opens designs read-only, so a test that types into the editor uses `/edit`. The page has a hidden zero-size `.monaco-editor` too, so filter on `{ visible: true }`.

## Simulation worker (#53)

- The simulation runs in a goapplib `wasmhost` Web Worker (`cmd/wasm/main.go`, `services/presenterhost`). The page starts it with tsappkit's `startWorker` and calls the presenter over Connect through `workerFetch`.
- Presenter updates arrive on the `WatchWorkspace` stream; `WorkspaceViewerPageBase.applyEvent` applies them.
- The worker answers Connect by hand (`services/presenterhost/connect.go`), so it links no connect or `net/http`. Each presenter RPC needs a line in `presenterRoutes`, which a test enforces. `services` is linked into the worker, so it must not import connect, `net/http` or the protos either. Map error codes with `services.ErrorCode` (#127).
- `services` speaks the plain structs in `gen/go/sdl/v1/plain`, whose JSON matches protojson's, so the worker links no protobuf runtime. Server code converts with `plain/protoconv`. `tools/plaingen` writes both after `buf generate` (`make buf` and devloop run it), and CI fails if they're stale (#140).
- `SimulationWorker` owns the worker. Start all after an earlier run replaces it, so the browser gets that run's memory back, and the page pushes its designs and generator rates into the new one (#89). Its Connect client stays the same object across restarts.
- The build serves three files: `dist/wasm/sdl.wasm`, `dist/wasm_exec.js` (from `make wasmbin`) and `dist/wasmhost/worker.js` (copied from tsappkit by `vite.config.ts`). The worker script must come from the same tsappkit version as the page.
- `SimulationWorker.watchForStalls` pings the worker with `workerStats` while generators run. Both pages show `StallBanner` when a ping goes 3s without a reply, and restart with generators stopped (#226).
- The server embeds designs in hidden `<textarea class="sdl-design-source">` elements (textareas, since Go templates escape script tag content). The page pushes each into the worker's `designs` mount with `addFiles` before it calls `fileSelected("/designs/X.sdl")`. A worker has no DOM, and `fs.FS` reads can't wait on the page.

## Embed (#133)

- `src/embed/` builds `dist/embed/sdl-embed.{js,css}` through `vite.embed.config.ts`, a second vite build that `pnpm build` runs. Usage is in `docs/EMBED.md`.
- An `SdlBlock` stands alone: it shares `SimulationWorker`, the panels and `SystemDiagramView` with the workspace, and nothing from the workspace page.
- The embed CSS skips Tailwind's preflight so host pages keep their styles. `embed.css` restores the parts the panels need, scoped to `.sdl-block`.
- `make dashcheck` loads `/embed/demo.html` (copied from `web/embed/demo.html`).
