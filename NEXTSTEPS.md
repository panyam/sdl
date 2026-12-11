# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 24/31. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach; url-shortener is the first problem built (leetcoach #53 finishes its write-up). Next ready: #221 step 2's second half (cached whole-method summaries, so a call below the watched methods draws one outcome; #242 did the first half) and step 3, #224 step 2 PR 2 (Maps keyed by an enum, with a `default` key filling the rest; `==`/`!=` narrowing only), then #213 (#222 guided tours wait on it), #197 and #209. #224 step 3 moves the patterns from `ResourcePool.Instances` to lists and adds `Cluster`/`Sharded` and a capacity readout. #235 holds the step 1 follow-ups (item 1 fixed by #241). #233 (counts read from a call's result) waits on #221. Exercise last ran @ 594c854 (leetcoach `make problems` exits 0, built 1/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- #227 (a generator's achieved rate in the panel) waits on a design that falls behind in the worker without stalling it.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl is at v0.2.0; goapplib is at 0.8.1. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- local-ci: sdl runs `CI_MODE=local` on ci-actions v0.6.1 (#243), and devci watches main. `make tag-next` fails on every merge until dagbump defers sdl's direct npm publish (`sdl-web-dashboard`, 0.3.0 on npm) to `dagbump publish`. Until then sdl stays at v0.3.1. #245: two dashcheck tests fail on a loaded Mac.
- This run: #244 merged (unseeded evaluators never share a seed); #243 merged (local-ci v0.6.1, tag-next).
- Earlier: #242 merged (#221 step 2, first half: a wait samples a `gobatch` in one draw under the metric tracer unless a metric watches a call inside it; Twitter's timeline under metrics 35ms → 2µs). Dropped metric-fast-path-221.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
