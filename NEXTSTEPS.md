# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web) is active: 3/7. #86 is in progress in worktree `../sdl-86` (branch `page-spec-86`, no commits yet). Open question: goapplib's Header.html always shows Login/Profile and sdl has no auth. Options: add a `ShowAuth`-style flag in goapplib and release v0.7.52 (recommended), or override in sdl. Leaning to split #86 into the page spec now and the header after the goapplib release. #85 (tsappkit-dock) follows.
- Exercise for #87 last ran at 5d5ae76 (#95 merge): `make wasmbin dash && make dashcheck` passes (10 tests), and so do `make exercise` and `make recipes`.
- #88 (jitter on `delay()`) waits for a design session.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: closed #84 (PR #95).

## Across threads

- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
