# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is at 14/17. #172 merged and closed #131: `lib/decl` is only the parse tree and imports only `lib/core`; literals keep their text, and the loader builds values (`loader.LiteralValue`). Exercise @ bfd023b: every enginecheck check passes, "decl imports" included; the worker is 3337 KiB gzipped. Left: #135 (cache lowered modules), #174 (templar pin and tsappkit to 0.8.0), #141 (P3, profile the ir engine). #140 (protobuf out of the worker) waits on a choice between plain structs and a JS binding; the plan is on #140. #173 (P2, off-mission): `min` and `hr` durations aren't converted.
- Mission #107 (mission_problems) is at 4/13; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. Its exercise, leetcoach's `make problems`, last ran 2026-12-03, and 30 sdl PRs have merged since: run it before the next #107 ticket. Next by the queue: #88, #150, #151, #152.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0. goapplib is at v0.8.0; the templar pin and tsappkit are still at 0.7.53 (#174). #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #172 merged (auto-merge after two branch updates); `decl-parse-tree-131` and its worktree are gone. Filed #173. Another thread lives on `patterns-156`. `main` is protected: `test` and `dashcheck` must pass on an up-to-date branch. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
