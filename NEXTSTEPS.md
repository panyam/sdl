# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is at 13/17. #171 merged and closed #127: the wasm worker answers Connect by hand on goapplib v0.8.0's `wasmhost.Handler`, and links no connect or `net/http`. Exercise @ 203c692: every enginecheck check passes, wasm imports included. The worker is 3343 KiB gzipped, down from 5449 before #127. #131 part 3 is PR #172, from another session. Next ready: #135, then #141. #140 (protobuf out of the worker) waits on a choice between plain structs and a JS binding; the plan is on #140. #174 bumps the templar pin and tsappkit to 0.8.0.
- Mission #107 (mission_problems) is at 4/13; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. Its exercise, leetcoach's `make problems`, last ran 2026-12-03, and 30 sdl PRs have merged since: run it before the next #107 ticket. Next by the queue: #88, #150, #151, #152.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0. goapplib is at v0.8.0; the templar pin and tsappkit are still at 0.7.53 (#174). #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #171 merged, and its `connect-wire-127` branch is gone. Filed #174. `main` is protected: `test` and `dashcheck` must pass on an up-to-date branch. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
