# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #66 (drive an SDL design with traffic and watch latency respond): 11/12 tickets closed. Next and last: #80, latency points stamped in the future. It needs a design choice first: stamp points at call start, or print dates in `metrics list` and give `metrics query` an end time.
- Mission #87 (lean_web: run the dashboard on goapplib and tsappkit) is filed and not active. Its first ticket is #82, `make dashcheck`. #89 (simulation in a goapplib wasmhost worker) joined it, after #53.
- #88 (jitter on `delay()`) waits for a design session after #66 closes.
- Exercise last ran at 4507c53 (#90 merge): `make exercise` and `make recipes` pass.
- No open branch threads.
- This run: closed #65 (PR #90); filed #88 and #89.

## Across threads

- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
