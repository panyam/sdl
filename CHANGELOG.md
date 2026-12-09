# Changelog

All notable changes to SDL will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [v0.3.1] - 2026-12-09

A dependency-only release that picks up new versions of its dependencies.

Dependencies
- github.com/panyam/goapplib v0.8.6 -> v0.8.22
- github.com/panyam/gocurrent v0.1.4 -> v0.1.5
- github.com/panyam/servicekit v0.2.9 -> v0.2.10
- github.com/panyam/templar v0.1.5 -> v0.1.7
- @panyam/tsappkit ^0.8.6 -> v0.8.22
- @panyam/tsappkit-dock ^0.8.6 -> v0.8.22

Full notes: [docs/releases/v0.3.1.md](docs/releases/v0.3.1.md)

## [v0.3.0] - 2026-12-08

This release adds lists of components to SDL. Flow analysis now follows sampled values through ifs and calls, and it counts calls inside expressions. Embedded metrics now follow simulated time, and batches run faster under the metric tracer. It is a minor release for the new language features, and its 14 counted commits would make it minor anyway.

### Breaking

- `using` takes only a name, optionally dotted, with positional, named or no arguments. Forms like `f(x)(y)` after `using` no longer parse, and `wait f using self.WaitAll(true)` gives a type error instead of crashing the parser. Inference rejects a qualified name until SDL has namespaces.

### Added

- Lists of components: `uses boxes = List[Box](self.N, ...)` holds N instances, and `uses boxes List[Box]` takes a list a parent wires. `sample xs`, `for x in xs`, `gobatch x in xs` and `len(xs)` work on them. Flow analysis splits calls across the items, and changing the param that sets the count updates the count live (issue 224).
- A `uses` field accepts any type, so a wrong shape such as `List[List[Disk]]` gets an inference error at its position instead of a syntax error (issue 224).

### Changed

- Flow analysis follows a value from `sample` on a dist, a param or an Int range. `x == k` gets k's chance, each if branch sees x narrowed to its values, and a call on a sampled component charges each choice its share. A router written with `if r == US` chains now splits 60/30/10 instead of 50/50/100 (issue 224).
- Flow analysis counts calls in if conditions, operands and arguments, so a guarded tier no longer reads as idle. The right side of `&&` or `||` gets only the rate that passes the left (issue 231).
- Embedded count and latency windows are spans of simulated time, and generators work out calls from elapsed time, so a throttled browser worker no longer runs charts at a tenth of real time (PR 234).
- Under the metric tracer, a wait samples a batch in one draw when the batch calls no method a metric watches. A metric on a method inside a batch still counts every call (issue 221, PR 242).

### Fixed

- A `for` over an Int count of 0 runs no passes. It used to run until something returned (issue 224).
- `DevEnv.GetSimulationTime` returns the time since the simulation started instead of 0, so utilization polls see new points (PR 234).
- The embed's diagram shrinks to its block's width instead of scrolling behind a hidden macOS scrollbar (PR 234).

### Dependencies

- github.com/panyam/goapplib v0.8.1 -> v0.8.6
- @panyam/tsappkit and @panyam/tsappkit-dock ^0.8.1 -> 0.8.6

Full notes: [docs/releases/v0.3.0.md](docs/releases/v0.3.0.md)

## [v0.2.0] - 2026-12-06

This is sdl's first release since v0.1.0. It carries over 150 commits, so it is a minor release by count as well as by content. The language gains ranges, interfaces, owned and reference fields, batching and a library of `@patterns`. The engine now runs on a resolved IR, the server speaks Connect on one port, and the editor marks errors as you type.

### Breaking

- The workspace service is served over Connect on a single port. gRPC and the gateway are gone, so point clients and scripts at the Connect port (issue 43).
- CLI commands that called HTTP routes the server doesn't serve are removed (issue 64).
- A field is either owned (`uses x = Foo()`) or a reference. Rewiring an owned field is now an error (issue 187).
- An unwired `uses` dependency, an override that names no declared field, and a generator or metric target that names no method now fail at compile time (issues 163, 117, 118).
- `ResourcePool` takes `Instances`, and each instance queues on its own `Size` slots. Patterns put per-server concurrency in `Size` and the server count in `Instances`, so a design that set `Size` to servers times concurrency now waits more, and closer to real servers behind a load balancer (issue 224).

### Added

- `low .. high` and `low .. mode .. high` ranges as sampled values, with range families such as a cut-off lognormal (issues 201, 202).
- Interfaces for reference fields, with calls dispatched on the wired instance (issue 188).
- `Batcher` in SDL, a `Batched` pattern, and batched ModelServer and ShardRouter (issue 151).
- `@patterns`, embedded: compute, messaging, storage, edge and coordination patterns, plus Fanout, PubSub, RelayTree, WorkflowEngine, WaitQuorum, replicated KVStore and StorageNode, Coordinator and ShardRouter (issues 152, 154, 155, 156, 158, 159).
- The `<sdl>` element puts live simulation blocks in static pages (issue 133).
- The ValidateFile RPC and `DevEnv.ValidateFile` check an edited buffer, and the editor marks errors as you type (issue 110).
- The dashboard detects a stalled simulation worker and offers a restart (issue 226).
- Dist weights and totals can use params, and a parent's arguments apply before a component's defaults (issue 149).
- `min` and `hr` duration literals (issue 173).
- New examples: jitter, pastebin, orders and an inference service. The twitter timeline waits for 95% of followees (issues 103, 154, 201, 203).
- `make install` for the sdl CLI (issue 64).

### Changed

- Files lower to `lib/ir` modules and link into a Program, and evaluation, the flow solver, path traversal and the diagram all run on it (issues 115, 116, 146).
- A native method reuses its outcomes until a param or arrival rate changes (issue 214).
- The dashboard runs its simulation in a Web Worker over Connect, with no protobuf, connect or net/http linked into the wasm (issues 53, 127, 140).
- Inference reports every error, and import errors carry a position (issue 110).

### Fixed

- `WaitAll` over a gobatch runs every iteration, takes the slowest, and fails if any fails. Before, a 1000-way batch took one call's latency (issue 203).
- A gobatch wait samples from its body's outcome distribution (issue 221).
- `sdl set` on a param now updates the defaults and overrides derived from it, so setting `Instances` moves the pool's `Size` (issue 224).
- `==`, operator precedence and `wait`'s positional arguments (issue 148).
- Evaluation errors return at the server's entry points instead of crashing, and division by zero fails (issue 120).
- Validation errors print as file:line:col instead of a panic (issue 194).
- Data races in batch runs, generators and queue models (issue 125).
- `sdl get` reads what `sdl set` wrote (issue 125).
- arm64 no longer fuses the uniform draw into a multiply-add, so seeded runs match across platforms (issue 201).
- A missing workspace or design returns NotFound (issue 122).

### Dependencies

- github.com/panyam/servicekit v0.0.11 -> v0.2.9 and github.com/panyam/gocurrent v0.0.13 -> v0.1.4. Both cross pre-1.0 minors.
- github.com/panyam/goapplib v0.8.1, templar v0.1.5, goutils v0.1.17, and @panyam/tsappkit and tsappkit-dock to goapplib's new release

Full notes: [docs/releases/v0.2.0.md](docs/releases/v0.2.0.md)

## [Unreleased]

## [0.1.0] - 2026-12-03

SDL's first tagged release. The full notes are in [docs/releases/v0.1.0.md](docs/releases/v0.1.0.md).

### Added
- Declarative `generator(...)` and `metric(...)` calls in system bodies, and an embedded `@stdlib`.
- `sdl gen start` drives load from a design's generators; `sdl metrics query` works again; utilization per resource path.
- A dashboard that runs a design's traffic and charts its metrics, built on goapplib and tsappkit 0.7.53, with a dock that saves its layout.
- `make exercise`, `make recipes` and `make dashcheck`, all run in CI on every PR.

### Changed
- Systems take typed parameters and components compose through `uses`.
- Workspaces replace the canvas and systems services.
- Metric windows are stamped at the start of each call.

### Removed
- Unused web code, the web attic and the canvas WebSocket handler.

## Before 0.1.0

The entries below predate tagged releases. None of them, 0.9.0 included, was tagged.

### Unreleased at the time

### Added
- Comprehensive documentation suite
  - SDL Language Reference with complete syntax guide
  - Component Library documentation for all built-in components
  - Contributing guidelines with code style and PR process
- Installation improvements
  - Makefile-based installation with prerequisite checking
  - Automated dependency installation
  - Version management system
- Release infrastructure
  - Version embedding in binary
  - Semantic versioning support
  - Release automation via Makefile

### Changed
- Removed hardcoded paths from .air.toml configuration
- Updated README with complete prerequisites including goyacc
- Improved installation process to be more user-friendly

### Fixed
- Configuration files now use environment variables instead of hardcoded paths

## [0.9.0] - 2025-06-24

This pre-release represents a major architectural overhaul. See RELEASE_NOTES.md for detailed changes.

### Major Features
- gRPC architecture migration with HTTP gateway
- Enhanced simulation engine with virtual time
- Interactive web dashboard with real-time visualization
- Flow analysis system with automatic rate calculation
- High-throughput traffic generation (1000+ RPS)
- Comprehensive example systems (Uber, Netflix, etc.)

### Technical Improvements
- Pluggable tracer interface design
- Ring buffer-based metric storage
- Method-level system visualization
- Multi-canvas support
- Hot reload development workflow