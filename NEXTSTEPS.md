# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 8/15. Merged: #157 (#117 part 1: an override of an undeclared field is a compile error) and #153 (#146 closed: the path traversal and the diagram walk every ir node). Next ready: #148 (P1, `Binary` evaluation and `wait` args by name; unblocks 6), then #117 part 2 (slots, `go` capture, a `make benchcmp` table against #141's baseline). #117 part 2 waits on one decision: copy the frame at `go` time (recommended, matches Go 1.22 and JS `let`) or share it. #160 (P3) holds the components SDL can't use and the component reference's drift. #127 is in progress elsewhere; #140 follows it. Exercise @ a143017: everything passes except wasm imports, which waits on #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a; about 15 sdl PRs have merged since, so run it again before the next #107 work.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #157 and #153 merged; the `ir-117` and `ir-146` worktrees and branches are gone. Other threads live on `patterns-102` (PR #161) and `return-types-120`. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
