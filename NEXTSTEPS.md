# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #66 (drive an SDL design with traffic and watch latency respond): 5/11 tickets closed. Next ready: #55, the goapplib/templar/tsappkit upgrade, which unblocks the dashboard check in #65.
- Exercise last ran at 4d1659d (#75 merge): `make exercise` passes, with peak utilization going from 33.3% to 83.3% after `gen update baseline 20`. CI runs it on every PR.
- No open branch threads.
- This run: replaced the old TODO-list NEXTSTEPS.MD with this format (history is in git). Closed out #67, #70, #71, #73, #74, #75.

## Across threads

- A half-done dependency bump for #55 sits in `git stash` on sri's main clone ("wip: dep bump toward #55", goapplib v0.6.8, templar v0.1.4). It breaks `web/server` on templar's `FSFolder` type. #55 targets goapplib v0.7.x.
- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
