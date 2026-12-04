# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 10/16. #117 closed: the engine runs on slots (#164), and a `go` body captures its frame when it runs (`capture_test.go`). #120 closed (#162). PR #165 (#148 and #149, from another session) touches `simpleeval.go` and `component.go` and must adopt #164's slot frames (`frame`, `ComponentInstance.fields`, `Get`/`Set`). Next ready: #131, #135, #163, then #141. #160 (P3) holds the components SDL can't use. #127 is in progress elsewhere; #140 follows it. Exercise @ 16abe9e: everything passes except wasm imports, which waits on #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a; about 15 sdl PRs have merged since, so run it again before the next #107 work.
- Design open on #130: value vs reference fields, plus interface types for `uses` (structural, with `Disk & Log` intersections).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #164 merged (#117 closed by hand: a 502 during the merge kept GitHub from closing it); `slots-117` and `ir-117b` are gone. The other open thread is `ops-148-149` (PR #165). `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
