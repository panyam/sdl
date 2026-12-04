# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 5/12. #134 merged (#115: per-file `ir.Module`s, lowering and `ir.Link`). Next ready: #116 (run the engine on lib/ir). #127, #120, #112 and #135 are ready too; #131 has the lowering acceptance case for recording the declaring module on types. Exercise @ cf78f04: goldens, ir imports, wasm build, wasm size (26757 KiB raw / 5515 KiB gzipped) and exercise pass; runtime imports fail until #116, wasm imports until #127.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25); leetcoach CI is on local-ci in `local` mode (leetcoach#27). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a.
- `sdl serve` is one port now (:6060, `CANVAS_GATEWAY_SERVER_ADDRESS`); `CANVAS_GRPC_SERVER_ADDRESS` and `--grpcaddr` are gone (#128).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53.
- #105 (Uber stages side by side) and #68 (declared-load preview) are waiting on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: #134 merged, `ir-115` branch deleted. Merged branches still on the remote: `golden-118`, `local-ci-56`, `wasm-cuts-111`, `stale-docs-108`, `remove-canvas-ws`.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
