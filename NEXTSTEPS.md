# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is at 16/18. #176 closed #174 (templar and tsappkit at 0.8.0; CI now runs `make webtest`). #177 closed #140: `services` speaks the plain structs in `gen/go/sdl/v1/plain`, so the worker links no protobuf runtime. Exercise @ cc4171f: every enginecheck check passes; the worker is 2499 KiB gzipped, down from 5449 before #127. Left: #135 (cache lowered modules), then #141 (P3, profile the ir engine). #173 (P2, off-mission): `min` and `hr` durations aren't converted.
- Mission #107 (mission_problems) is at 7/13; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. `@patterns/` now has 36 patterns (#170, #175), which with the stdlib cover 82 of the 123 problems, so leetcoach's L4 can build them. Exercise @ f24a8a0: built 0/123, as expected until leetcoach models land. Next: #150 (flow analysis counts loops, weights `dist` branches and follows self-method calls; then `Fanout`, `PubSub`, `RelayTree` and `WorkflowEngine`), then #152 (quorum; then `Coordinator` and replicas) and #151 (`Batcher`). `ShardRouter` needs all three. Design and what's built: `docs/PATTERNS.md`.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- Open question: `wasm` at the repo root is a 10 MB binary committed in c85d3eb, and `go build ./cmd/wasm` without `-o` overwrites it. Delete it and ignore it? Waiting on the user.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #176 and #177 merged; the `sdl-174` and `sdl-140` worktrees and their branches are gone. `main` is protected: `test` and `dashcheck` must pass on an up-to-date branch. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
