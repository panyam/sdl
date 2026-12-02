# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web: run the dashboard on goapplib and tsappkit, remove sdl's duplicate web code) is active: 2/7. Next ready: #53 (wasm filesystems block on fetch from a synchronous export); #84, #85 and #86 are also ready. #89 (wasmhost worker) waits on #53.
- Exercise for #87 last ran at c1fa43a (#94 merge): `make wasmbin dash && make dashcheck` passes (7 tests), and so do `make exercise` and `make recipes`.
- Dead code is deleted now, not moved; `web/attic/` is gone (#94).
- #88 (jitter on `delay()`) waits for a design session.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past. They haven't been rescanned since 2026-09-02.
- No open branch threads.
- This run: closed #83 (PR #94).

## Across threads

- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
