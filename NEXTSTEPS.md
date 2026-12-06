# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 23/29. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. Next ready: the rest of #224 (capacity readout, skew and hotspots, a coordinator that stops scaling; design notes in its comments, leaning to a built-in `Instances` on every component), #221 steps 2 and 3, #197 (faults), then #213 and #209. Open question from #231: file a ticket for counts read from a call's result (Twitter's `gobatch followerCount` reads as 1 in the flow solver), blocked by #221 step 2, with an Int `for` bound read once. #221 stays open for steps 2 (whole-method summaries) and 3 (calls with arguments). #222 (guided tours) waits on #213. Exercise last ran @ daea7a9 (leetcoach `make problems` exits 0, built 0/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- #227 (a generator's achieved rate in the panel) waits on a design that falls behind in the worker without stalling it.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl is at v0.2.0; goapplib is at 0.8.1. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #232 merged (daea7a9, closes #231: flow counts calls in conditions and nested expressions). Earlier: #230 (part of #224), #229 (#226), #225 (#221 step 1).

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
