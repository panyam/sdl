# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web) has all 8 tickets closed. Its exercise passed at e592e84 (#104 merge): `make wasmbin dash && make dashcheck` (18 tests), `make exercise`, `make recipes`. Next: decide whether to close #87 and which mission comes next; `queue.sh` has nothing ready.
- sdl's first tag is v0.1.0 (2026-12-03); notes in `docs/releases/v0.1.0.md`. goapplib and tsappkit are at 0.7.53.
- #88 (jitter on `delay()`) waits for a design session. #105 (Uber stages side by side, one worker each) waits on demo prep.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: closed #53 and #89 (PR #104; #106 merged into it). Dropped the `wasmhost-53` and `worker-run-89` branches.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
