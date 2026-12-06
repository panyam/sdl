# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 19/24. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #197 (faults) and #203 (`WaitAll` over `gobatch n`) are in progress in other sessions. Next ready after them: #216 (high-rate designs starve the wasm worker), then #209 (thrown failures) and #213 (live estimates, starting state and editable source around `<sdl>` blocks). Exercise last ran @ f955c81 (leetcoach `make problems` exits 0, built 0/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #217 merged (f955c81, closes #133, the `<sdl>` embed); filed #213, #215 (`sdl diagram static` prints an empty graph) and #216. Earlier: #218 (#214), #211 (#202), #210 (#110).

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
