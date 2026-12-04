# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is at 19/19, and its blocked-by list is closed. #184 closed #181: saving a design reloads the designs that import it, and an importer that no longer type-checks stops with a page warning. #181's pinned URL imports moved to #183 (`waiting`), and the pre-lowered stdlib was dropped (0.21 ms per worker). Exercise @ 468a16f: every enginecheck check passes, worker 2511 KiB gz. Next: decide whether #113 closes (its done-when holds; the output needs the user's eye). Off-mission: #179 (P2, engine hotspot fixes) and #173 (P2, `min` and `hr` durations aren't converted).
- Mission #107 (mission_problems) is at 7/15; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. `@patterns/` now has 36 patterns (#170, #175), which with the stdlib cover 82 of the 123 problems, so leetcoach's L4 can build them. Exercise @ f24a8a0: built 0/123, as expected until leetcoach models land. Next: #150 (flow analysis counts loops, weights `dist` branches and follows self-method calls; then `Fanout`, `PubSub`, `RelayTree` and `WorkflowEngine`), then #152 (quorum; then `Coordinator` and replicas) and #151 (`Batcher`). `ShardRouter` needs all three. Design and what's built: `docs/PATTERNS.md`.
- #130's fields design merged in #185 (`designs/FIELDS.md`), with the wrong-type dependency wiring check. Mission #107 picked up #187 (`uses x = Foo()`, reject rewiring an owned field) and #188 (interfaces), both P2, so it's at 7/15. #189 (moves) waits on dynamic topology.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #185 merged; its branch is gone. Earlier: #184 merged. `main` is protected: `test` and `dashcheck` must pass on an up-to-date branch. `pr-assets` holds screenshots for PR bodies.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
