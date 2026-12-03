# Web Dashboard Summary (`web/`)

## Purpose

The browser side of SDL. You edit a design, run its traffic generators, and watch metrics, flow rates and the system diagram change as the simulation runs.

## Pages

The Go server (`web/server/webapp.go`) renders every page from templates in `web/templates/`. Those templates extend goapplib's base page through templar (`@goapplib/...`).

- `/workspaces/` lists the workspaces (`WorkspaceListingPage.html`). Each one comes from an `examples/<name>/sdl.json` manifest.
- `/workspaces/<id>/view` is the workspace page (`WorkspacePage.html`). It embeds each design's source in a hidden `<textarea class="sdl-design-source">`.
- `/systems` and `/system/<id>` redirect to the workspace pages.

`src/main.ts` starts the right page object through tsappkit's `LifecycleController`. `src/boot.ts` reads the workspace config that the server puts in the page. `ServerRenderedPage` covers the listing and create pages, which need only the header's theme toggle, modals and toasts.

## Workspace page

- `WorkspaceViewerPageBase` holds the page state and applies `WatchWorkspace` events (`applyEvent`).
- `WorkspaceViewerPageDockView` lays out the panels with `@panyam/tsappkit-dock` over dockview. The panels are Editor, System Diagram, Console, Generators, Metrics and Flow Rates. The layout is saved in `localStorage` under `sdl.workspace.dock`.
- `SimulationWorker` starts the WASM presenter in a Web Worker and restarts it to get memory back after a run (#89).

Components in `src/components/`:

| File | Does |
| --- | --- |
| `tabbed-editor.ts` | Monaco tabs for `.sdl` and `.recipe` files, with SDL syntax highlighting and recipe syntax checks |
| `design-selector.ts` | The toolbar's Design dropdown |
| `generators-panel.ts` | Generator rows with rate inputs, Start/Stop, Start all and Stop all |
| `metrics-panel.ts`, `metric-chart.ts` | One Chart.js chart per metric, polling `GetMetricPoints` |
| `console-panel.ts` | Log messages from the worker and the page |

## Data flow

### Initialization
1. The page starts the worker (`cmd/wasm/main.go`, `services/presenterhost`).
2. It adds each embedded design to the worker's `designs` mount, then calls `fileSelected`.
3. It opens the `WatchWorkspace` stream.

### Changes
1. A rate change, Start/Stop, or a design switch calls the presenter in the worker over Connect.
2. The presenter updates `DevEnv`. A rate change from the Generators panel also runs flow analysis (`applyFlows`).
3. Diagram, generator, metric and flow-rate changes come back on `WatchWorkspace`.
4. Each metric chart polls `GetMetricPoints` for points newer than its last one.

## Build and tests

- Vite builds into `<repo>/dist/`. The Go server reads `dist/.vite/manifest.json` at startup for the `viteJS`/`viteCSS` template functions.
- `make wasmbin` writes `dist/wasm/sdl.wasm` and `dist/wasm_exec.js`. `make dash` copies tsappkit's `wasmhost/worker.js` beside the bundle.
- Unit tests are vitest, in `src/.__tests__/` (the dot prefix matters). `make dashcheck` loads the pages in Playwright.
