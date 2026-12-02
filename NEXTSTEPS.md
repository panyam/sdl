# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #66 (drive an SDL design with traffic and watch latency respond): 13/13 tickets closed, and its done-when holds at cded746. Next: close #66 and make #87 the active mission.
- Mission #87 (lean_web: run the dashboard on goapplib and tsappkit) is filed and not active. Its first ticket is #82, `make dashcheck`. #89 (simulation in a goapplib wasmhost worker) follows #53.
- #88 (jitter on `delay()`) waits for a design session now that #66 is done.
- Exercise last ran at cded746 (#92 merge), on a fresh clone: `make exercise` and `make recipes` pass.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past. They haven't been rescanned since 2026-09-02.
- No open branch threads.
- This run: closed #80 and #91 (PR #92); closed Dependabot PR #51 as superseded; deleted 8 old remote branches.

## Across threads

- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
