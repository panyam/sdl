# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 8/14. #116 closed: the engine runs on `lib/ir`, and enginecheck bans `lib/decl`, the loader, the parser and the proto models from `lib/runtime` (#137, #138, #144, #147). Next ready: #117 (slots, the undeclared-override error, and a `make benchcmp` table against #141's baseline), then #120, #131, #135 and #141. #146 (P3) is the path traversal's panics, now pinned by `testdata/golden/paths/`. #127 is in progress elsewhere; #140 follows it. Exercise @ 6c3a1b0: everything passes except wasm imports, which waits on #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a; about 15 sdl PRs have merged since, so run it again before the next #107 work.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #116's four stacked PRs merged; their branches and the `ir-116` worktree are gone. Starting #117 and #146 next. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
