# SDL Metrics System Testing Guide

This guide shows how to try the metrics system from the command line against a running `sdl serve`.

## Prerequisites

1. Start the server:
   ```bash
   make install
   sdl serve
   ```
   It listens on `:7070` (gRPC, used by the CLI) and `:6060` (dashboard and REST). Set `CANVAS_GRPC_SERVER_ADDRESS` and `CANVAS_GATEWAY_SERVER_ADDRESS` to run a second server; the CLI reads the same variables.

2. Load a system in another terminal:
   ```bash
   sdl load examples/contacts/contacts.sdl
   sdl use ContactsSystem
   ```
   `ContactsSystem` declares its own metric, `lookup_latency`, with `metric(...)`. `sdl use` registers it.

## With the CLI

### List metrics

```bash
sdl metrics list
```

```
ID                        Target                                             Type     Aggregation Window     Points       Oldest       Newest
---------------------------------------------------------------------------------------------------------
lookup_latency            arch.server.(Lookup)                               latency  p95        1s              3     15:13:53     15:13:55
```

### Add a metric

```bash
sdl metrics add <id> <component> [methods...] --type <type> --aggregation <agg> --window <seconds>
```

- `--type` is `latency` (default), `count` or `utilization`.
- `--aggregation` is `sum`, `avg` (default), `min`, `max`, `count`, `p50`, `p90`, `p95` or `p99`.
- `--window` is the aggregation window in seconds (default 10).

```bash
sdl metrics add lookup_p99 arch.server Lookup --type latency --aggregation p99 --window 5
sdl metrics add lookup_qps arch.server Lookup --type count --aggregation sum --window 1
```

The component path starts at the system's parameter, here `arch`.

### Generate traffic

```bash
sdl gen start                 # starts the generators the system declares
sdl gen update lookups 50     # change one generator's rate
```

### Query points

```bash
sdl metrics query lookup_p99 --duration 1m --limit 10
sdl metrics query lookup_p99 --json
```

Each point is already aggregated. A p99 metric with a 5s window returns one p99 value per 5 seconds, and nothing until the first window closes.

### Remove a metric

```bash
sdl metrics remove lookup_qps
```

## With curl

The REST gateway serves the same workspace service under `/api/v1/`. The CLI's workspace is `default`, set with `--workspace` or `SDL_WORKSPACE_ID`.

```bash
curl -s localhost:6060/api/v1/workspaces/default/metrics
# start_time and end_time are Unix seconds; without them the window is empty
curl -s "localhost:6060/api/v1/workspaces/default/metrics/lookup_p99/query?start_time=$(($(date +%s)-60))&end_time=$(date +%s)&limit=10"
curl -s -X DELETE localhost:6060/api/v1/workspaces/default/metrics/lookup_p99
```

## Troubleshooting

- **No points yet.** Check that a generator is running (`sdl gen list`) and wait one window.
- **Component not found.** Paths start at the system parameter, such as `arch.server`, not `server`.
- **A command printed `❌ Error` but exited 0.** Many `sdl` commands do that, so scripts must check output (#58).
