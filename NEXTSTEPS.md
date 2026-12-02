# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #87 (lean_web: run the dashboard on goapplib and tsappkit, remove sdl's duplicate web code) is active: 1/7. Next ready: #83, remove unused web and wasm code. Move the stale `web/tests/` specs and old Playwright configs to the attic there (see the comment on #83).
- Exercise for #87 last ran at 451e7ca (#93 merge): `make wasmbin dash && make dashcheck` passes (7 tests), and so do `make exercise` and `make recipes`.
- Mission #66 closed at cded746 with all 13 tickets done.
- #88 (jitter on `delay()`) waits for a design session.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past. They haven't been rescanned since 2026-09-02.
- No open branch threads.
- This run: closed #82 (PR #93); closed mission #66; activated #87.

## Across threads

- PR bodies follow the start-pr format, and each merge on #66 gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
