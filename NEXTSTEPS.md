# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 14/19. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #204 closed #88 with `designs/JITTER.md`: `low .. high` ranges, typed `Range[int]` or `Range[float]` and sampled like a `dist`, plus `using family(params)`. Next ready: #201 (ranges), then #202 (families, blocked by #201) and #203 (`WaitAll` over `gobatch n`). Exercise @ 4d72e97: leetcoach `make problems` exits 0, built 0/123, so it doesn't run `sdl validate` until the first `examples/<slug>/` lands. Design: `designs/FIELDS.md`, `designs/JITTER.md`, `docs/PATTERNS.md`.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts. Off-mission: #173 (P2, `min` and `hr` durations aren't converted) and #110 (P2, editor errors; now has structured `decl.SourceError` to read).
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- #197 (scenario-level fault injection) has no priority or mission yet.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #204 merged (4d72e97); its branch and worktree are gone. Earlier: #195, #198 and #199 merged.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
