# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 13/16. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #199 closed #151: `Batcher.Wait()` from SDL, with flow analysis running the work after it once per batch; `ModelServer`, `ShardRouter.Route` and `Batched` use it, so no catalog component waits on sdl. Next ready: #88 (jitter in `delay()`). Exercise @ 353562f: leetcoach `make problems` exits 0, built 0/123, so it doesn't run `sdl validate` until the first `examples/<slug>/` lands. Design: `designs/FIELDS.md`, `docs/PATTERNS.md`.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts. Off-mission: #173 (P2, `min` and `hr` durations aren't converted) and #110 (P2, editor errors; now has structured `decl.SourceError` to read).
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- #197 (scenario-level fault injection) has no priority or mission yet.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #199 merged (353562f); its branch is gone. Earlier: #195 and #198 merged. Remote branches `quorum-152` and `validate-errors-194` are merged but not deleted.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
