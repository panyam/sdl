# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #66 (drive an SDL design with traffic and watch latency respond): 9/12 tickets closed. Next ready: #55, the goapplib/templar/tsappkit upgrade, which unblocks the dashboard check in #65. #80 (latency points stamped in the future; pick start-time stamps or dated `list` plus an end time on `query`) is the other one left.
- Exercise last ran at c91599e (#79 merge): `make exercise` and `make recipes` pass. CI runs both, plus `go vet` and `go test ./...`.
- No open branch threads.
- This run: closed #72 (PR #79: `ResourcePool.AcquireTimeout`, `sdl run` on dotted targets); filed #80.

## Across threads

- A half-done dependency bump for #55 sits in `git stash` on sri's main clone ("wip: dep bump toward #55", goapplib v0.6.8, templar v0.1.4). It breaks `web/server` on templar's `FSFolder` type. #55 targets goapplib v0.7.x.
- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
