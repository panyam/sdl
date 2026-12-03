# SDL Web Dashboard

The dashboard lets you edit a design, run its traffic generators, and watch metrics and flow rates as the simulation runs. The simulation runs in your browser, in a Web Worker built from the same Go code as the CLI.

## Quick Start

1. **Build and start the server:**
   ```bash
   # Build the wasm worker and the dashboard bundle
   make wasmbin dash

   # Install the CLI and start the server
   make install
   sdl serve
   ```

2. **Open a workspace:**
   - Go to http://localhost:6060/workspaces/ and pick one, such as Uber Architecture Evolution.
   - A workspace holds one or more designs. Its manifest is `examples/<name>/sdl.json`.

## Layout

The toolbar has a **Design** selector and a **Panels** menu. The icon on the right of the header switches between light, dark and system themes.

The panels sit in a dock. You can drag a panel's tab to move it, split an area, or close it. The Panels menu brings a closed panel back. The browser saves the layout in `localStorage`, so it survives a reload.

| Panel | What it shows |
| --- | --- |
| **Editor** | The design's `.sdl` files in Monaco tabs, one per design you have opened. `.recipe` files get syntax checks. |
| **System Diagram** | The component graph for the active system, one node per `component:method`. |
| **Console** | Log messages from the simulation worker and from recipe runs. |
| **Generators** | One row per `generator(...)` the system declares, with its target, a rate in req/s, and Start/Stop. **Start all** and **Stop all** act on every row. |
| **Metrics** | One chart per `metric(...)` the system declares, with the latest value beside its name. Each chart polls the worker for new points. |
| **Flow Rates** | The rate each method receives, from flow analysis. It fills in when you change a generator's rate. |

## A Short Demo

1. Open the Uber workspace and pick **UberMVP** in the Design selector.
2. In **Generators**, press **Start all**. The **Metrics** charts start to move within a second or two.
3. Change `baseline` from 5 to 50 req/s and press Enter. Each change runs flow analysis, so **Flow Rates** shows how the load spreads across the components.
4. Watch `request_latency`. On the MVP its p90 sits around 240 ms at 5 req/s and reaches 1000 ms within a few seconds at 50 req/s, because the database pool has only 3 connections.
5. Switch to **UberIntermediate** or **UberModern** and run the same rates to compare.

The CLI drives the same scenarios from a script. See `examples/uber/README.md` and the `.recipe` files beside it.

## 🛠️ Technical Architecture

### **Backend (Go)**
- **Web Server** (`web/server/`): Dashboard pages from Go templates, and the REST gateway under `/api/v1/`
- **gRPC Server**: The workspace service on `:7070`, used by the CLI

### **Simulation Worker**
- The presenter runs in a Web Worker built from Go to WASM (`cmd/wasm/main.go`, `services/presenterhost`)
- The page calls it over Connect and applies the events it streams on `WatchWorkspace`

### **Frontend (TypeScript + Tailwind)**
- **Build System**: Vite
- **Type Safety**: TypeScript clients generated from the protos
- **Styling**: Tailwind CSS
- **Charting**: Chart.js; the Metrics panel polls `GetMetricPoints`

## 🔧 Development Workflow

### **Builds**
devloop rebuilds the dashboard, the wasm worker and the server as files change. By hand:
```bash
make wasmbin dash   # worker and bundle
make run            # go run cmd/sdl/main.go serve
```

### **Checks**
```bash
make webtest     # vitest unit tests
make dashcheck   # load the dashboard in Playwright, light and dark
```
