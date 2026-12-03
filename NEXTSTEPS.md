# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web) is active: 5/8. Next: #96, moving sdl's header onto goapplib's Header.html. goapplib#271 merged the `HeaderDrawerAuth` block sdl will override, but it needs a v0.7.52 release before sdl can bump. Then #53 (wasm fs fetch deadlock), which unblocks #89 (wasmhost worker).
- Exercise for #87 last ran at 45ec92f (#99 merge): `make wasmbin dash && make dashcheck` passes (13 tests), and so do `make exercise` and `make recipes`.
- #88 (jitter on `delay()`) waits for a design session.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: closed #86 (PR #97) and #85 (PR #99; #98 had merged into `page-spec-86`). Dropped the `page-spec-86` and `dock-85-main` branches.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
