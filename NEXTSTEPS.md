# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is at 19/19, and its blocked-by list is closed. #184 closed #181: saving a design reloads the designs that import it, and an importer that no longer type-checks stops with a page warning. #181's pinned URL imports moved to #183 (`waiting`), and the pre-lowered stdlib was dropped (0.21 ms per worker). Exercise @ 468a16f: every enginecheck check passes, worker 2511 KiB gz. Next: decide whether #113 closes (its done-when holds; the output needs the user's eye). Off-mission: #179 (P2, engine hotspot fixes) and #173 (P2, `min` and `hr` durations aren't converted).
- Mission #107 (mission_problems) is at 9/15; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #186 closed #150 (flow analysis counts loops, `go` bodies, `dist` branches, returns and self calls), and #190 closed #152 (`WaitQuorum`, replicas, `Coordinator`, `ShardRouter`), so `@patterns/` covers all 123 problems. Exercise @ 76837e2: built 0/123, as expected until leetcoach models land; no mission log comment records it yet. Next: #188 (interfaces), which unblocks #151 (`Batcher`). Design and what's built: `docs/PATTERNS.md`.
- #130's fields design merged in #185 (`designs/FIELDS.md`), with the wrong-type dependency wiring check. Its follow-ups on #107 are #187 (`uses x = Foo()`, reject rewiring an owned field) and #188 (interfaces). #189 (moves) waits on dynamic topology.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #190 merged (b02f709); branch `quorum-152` is gone, and the `../sdl-150` clone can be removed. Earlier: #186 and #185 merged.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
