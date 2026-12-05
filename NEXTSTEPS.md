# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) closed at 19/19 with `make enginecheck` passing @ b45ad29 (worker 2523 KiB gz). Reopen it when the next engine port starts. Off-mission: #179 (P2, engine hotspot fixes) and #173 (P2, `min` and `hr` durations aren't converted).
- Mission #107 (mission_problems) is at 11/16; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #195 closed #187 (`uses x = Foo()` owns, `uses x Foo` refers) and #196 closed #188 (interfaces for reference fields, natives as interfaces). Exercise @ 00378b5: leetcoach `make problems` exits 0, built 0/123, logged on #107. Next: #151 (`Batcher`, can type its downstream with an interface). Design: `designs/FIELDS.md`, `docs/PATTERNS.md`.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #196 merged (00378b5) after merging main for #187's syntax; removed the `../docs-188` worktree. The `../sdl-150` clone and the remote `quorum-152` branch outlive PR #190 and can be removed.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
