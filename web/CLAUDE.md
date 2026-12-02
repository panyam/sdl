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

## DockView Theming

- Container must have `dockview-theme-dark` or `dockview-theme-light` class
- Use MutationObserver on `document.documentElement` class changes to toggle theme
- CSS variables defined in `web/src/style.css` (not inline in templates)
- Panel content containers need explicit `bg-white dark:bg-gray-900` (dockview only themes chrome, not content)
- For pages with header: use flex fill pattern (`flex: 1 1 0%; min-height: 0`) not `position: absolute` — absolute covers the header
- See goapplib/tsappkit `BESTPRACTICES.md` for the canonical dockview pattern

## Monaco Editor Theming

- Monaco theme is global (`monaco.editor.setTheme()`), not per-editor
- Define light+dark variants for custom languages: `sdl-dark`/`sdl-light`, `recipe-dark`/`recipe-light`
- Don't hardcode `editor.background` in custom themes — inherit from `vs`/`vs-dark` base
- Known issue: theme toggle doesn't update Monaco editors (needs investigation)

## ScriptTagFS (SDL embedding in pages)

- Server embeds SDL files in hidden `<textarea class="sdl-design-source">` elements
- WASM `ScriptTagFS` (cmd/wasm/filesystem.go) reads from DOM via `querySelector`
- Mounted at `/designs/` in WASM CompositeFS
- Uses textareas not script tags — Go templates HTML-escape script tag content
- Flow: page load → discover textareas → `fileSelected("/designs/X.sdl")` → ScriptTagFS reads DOM → parser runs
