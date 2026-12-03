# SDL Command Line Interface (CLI) Package Summary (`cmd/sdl`)

**Purpose:**

This package implements the `sdl` command-line tool. Some commands work on a local `.sdl` file. The rest talk to a running `sdl serve` over gRPC and drive its workspace: load a design, pick a system, start generators, change parameters.

**Core Structure & Files:**

*   **`main.go`**: The entry point. It calls `commands.Execute()`.
*   **`commands/` (sub-package):** The Cobra commands.
    *   **`root.go`**: The root `sdl` command. It sets the persistent flags `--grpcaddr`, `--gwaddr`, `--workspace` and `-f/--file`. The address flags default to `CANVAS_GRPC_SERVER_ADDRESS` and `CANVAS_GATEWAY_SERVER_ADDRESS`.
    *   **`serve.go`**: `sdl serve`. It starts the gRPC server on `:7070` and the web server on `:6060`. The web server hosts the dashboard and the grpc-gateway REST routes under `/api/v1/`. `--load` loads files at startup.
    *   **`grpc_client.go`**: The gRPC client for the workspace service. Every server-backed command goes through `withWorkspaceClient`.
    *   **`workspace.go`**, **`workspace_parent.go`**, **`workspace_create.go`**, **`workspace_list.go`**: `load`, `use`, `set`, `get`, `info`, and `workspace create/list`.
    *   **`generators.go`**: `gen add/list/start/stop/status/update/remove`.
    *   **`metrics.go`**: `metrics add/remove/list/query`.
    *   **`flows.go`**: `flows list/eval/apply/show`. `show` reads `GetFlowState`.
    *   **`utilization.go`**, **`paths.go`**, **`trace.go`**, **`workspace_diagram.go`**: server-backed `utilization`, `paths`, `trace` and `diagram` for the active system.
    *   **`validate.go`**, **`list.go`**, **`describe.go`**: local commands. They parse and check `.sdl` files with `loader.Loader`.
    *   **`run.go`**, **`plot.go`**, **`diagram.go`**, **`diagram_common.go`**: local simulation runs, plots and static diagrams.
    *   **`shared_types.go`**: Shared data structures, such as `RunResult`.
    *   **`version.go`**: `sdl version`.

**Server/Client Split:**

*   `sdl serve` holds the workspace state. Server-backed commands are thin gRPC calls, so shell scripts and recipes can drive a demo.
*   Many commands print `❌ Error` and still exit 0. Scripts must check output, not just exit codes (#58).

**Workflows:**

1.  **Server/Client Demo:**
    *   Terminal 1: `sdl serve`
    *   Terminal 2: `sdl load examples/contacts/contacts.sdl`
    *   Terminal 2: `sdl use ContactsSystem`
    *   Terminal 2: `sdl gen start` starts the generators the system declares.
    *   Terminal 2: `sdl gen update lookups 50 --apply-flows`
    *   The dashboard at http://localhost:6060 updates as the generators run.

2.  **Local Analysis:**
    *   `sdl run ...` runs a method many times and writes the results to JSON.
    *   `sdl plot ...` and `sdl diagram ...` turn the results and the design into images.

3.  **Scripted Demo:**
    *   `sdl serve &`
    *   `bash examples/uber/mvp.recipe` (recipes are bash scripts that call `sdl`)
