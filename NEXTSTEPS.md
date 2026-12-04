# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 7/14. Merged this session: #139 (#136, native params declared in the stdlib), #142 (fix for main after #138 and #139 broke it together) and #143 (#112, benchmarks with `make profile` and `make benchcmp`). In progress elsewhere: #116 (PR #144, step 3) and #127 (PR #145). Next ready here: #120, then #135. #117, #131 and #141 wait on #116; #141 holds the baseline from before #116. Exercise @ 426af27: everything passes except wasm imports, which waits on #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a; about 15 sdl PRs have merged since, so run it again before the next #107 work.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: no open threads. Merged branches still on the remote: `golden-118`, `local-ci-56`, `remove-canvas-ws`, `stale-docs-108`, `wasm-cuts-111`.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
