# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 23/28. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. Next ready: the rest of #224 (capacity readout, skew and hotspots, a coordinator that stops scaling; design notes in its comments, leaning to a built-in `Instances` on every component), #221 steps 2 and 3, #197 (faults), #231 (flow analysis misses calls in an `if` condition), then #213 and #209. #221 stays open for steps 2 (whole-method summaries) and 3 (calls with arguments). #222 (guided tours) waits on #213. Exercise last ran @ ae5d046 (leetcoach `make problems` exits 0, built 0/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- #227 (a generator's achieved rate in the panel) waits on a design that falls behind in the worker without stalling it.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #230 merged (ae5d046, part of #224: pools queue per instance, `sdl set` refreshes derived values); filed #231. Earlier: #229 (#226) and #225 (#221 step 1).

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
