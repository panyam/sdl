# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #107 (mission_problems) is at 19/24. Its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. #197 (faults) is in progress in another session, and #203 has a thread below. Next ready after them: #216 (high-rate designs starve the wasm worker), then #209 (thrown failures) and #213 (live estimates, starting state and editable source around `<sdl>` blocks). Exercise last ran @ 0060a09 (leetcoach `make problems` exits 0, built 0/123). Design: `designs/FIELDS.md`, `designs/JITTER.md`, `designs/FAULTS.md` (#207), `docs/PATTERNS.md`, `docs/EMBED.md`.
- inject-design-197 — PR #207 — next: review and merge. Its design was reworked from an `inject` system call to faults as component values, with #209's thrown failures decided in the same doc. File its three tickets after it merges.
- Mission #113 (mission_engine_boundary) is closed at 19/19. Reopen it when the next engine port starts.
- #130 follow-ups left: #192 (`&` intersections, waiting), #193 (path traces through the wired instance, P3), #189 (moves, waits on dynamic topology). #200 (natives that own `uses` and call SDL) waits on a second native needing it.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.8.0. #105 and #68 wait on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- waitall-gobatch-203 — #203 — next: update onto main, which now has #214's native cache, then resize `examples/twitter`'s `followerCount` dist (see thread).
- This run: #218 and #219 merged (0060a09, close #214, the native outcome cache); `docs-214` worktree gone. Earlier: #217 (#133), #211 (#202), #210 (#110).

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).

## waitall-gobatch-203

- **Last touched**: 2026-12-05 (local worktree `/Users/sri/projects/sdl/docs-203`, branch not pushed, changes uncommitted)
- **Ticket**: #203
- **Why**: `WaitAll` over `gobatch n` should take the slowest of n draws, as `WaitQuorum` does.
- **Where it stopped**: `lib/runtime/aggregator.go` runs every iteration with no cap and traces only the first (Q2 decided: a). `lib/runtime/waitall_test.go` has 3 tests (mean 9.18ms, 65% failure, trace shape). All of `lib` passes except `twitter_services.trace`.
- **Next action**: merge main into the branch, then time `sdl run Twitter arch.tls GetTimeline` again with #214's cache in place.
- **Open questions**: no cap for now, and we decided large buckets (1M, 100M) aren't worth simulating. So `examples/twitter`'s `followerCount` dist needs new sizes. Every call also fails because one `ListTweets` in 1000 fails (via `BTreeIndex.Range`); decide whether the example keeps that failure rate.
