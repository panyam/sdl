# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 12/16. Merged: #166 and #168 (#131 parts 1-2: the AST is read-only after parsing; `FileStatus.Facts` holds types, `uses` targets, resolved imports and system specs), #167 (#163 closed: unwired `uses` is a compile error, DevEnv's flow state is locked) and #169 (main fix after #167 and #168 broke it together). Next: #131 part 3 (`LiteralExpr` raw text, type constructors out of `decl`, enginecheck check that `lib/decl` imports no `lib/value`), then #135 and #141. #127 is in progress elsewhere; #140 follows it. Exercise @ a911166: everything passes except wasm imports, which waits on #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a; about 15 sdl PRs have merged since, so run it again before the next #107 work.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #166, #167, #168, #169 merged; the `ir-131` and `ir-163` worktrees and their branches are gone. Open question for the user: require up-to-date branches or a merge queue, since two PRs passing alone broke main three times (#129, #142, #169). `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
