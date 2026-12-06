# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 21/28. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #221 (sample outcome distributions, PR #225, branch `gobatch-summary-221`) is in progress in another session. Next ready: #197 (faults), #226 (stall watchdog and restart, planning now), then #213 and #209. #224 (replicas) waits on #221, and #222 (guided tours) on #213. Exercise last ran @ 6d801ed (leetcoach `make problems` exits 0, built 0/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- #227 (a generator's achieved rate in the panel) waits on a design that falls behind in the worker without stalling it.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #228 merged (6d801ed, closes #216 with a dashcheck test; #218's cache fixed the stall). Dropped waitall-gobatch-203 (PR #220 merged).

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
