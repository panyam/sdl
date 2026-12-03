# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web) is active: 6/8. Next: #53 (wasm fs fetch deadlock), which unblocks #89 (wasmhost worker).
- Exercise for #87 last ran at d174a81 (#101 merge): `make wasmbin dash && make dashcheck` passes (15 tests), and so do `make exercise` and `make recipes`.
- sdl's first tag is v0.1.0 (2026-12-03); notes in `docs/releases/v0.1.0.md`. goapplib and tsappkit are at 0.7.53.
- #88 (jitter on `delay()`) waits for a design session.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: closed #96 (PR #101, with goapplib PR 272 for the drawer). Dropped the `header-96` branch.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
