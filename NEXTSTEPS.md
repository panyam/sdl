# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 4/10. Merged #121 (#118 goldens), #128 (#111 and #43: Connect-only server, grpc and test code out of wasm) and #124 (#114: `lib/value`). Next ready: #115 (`lib/ir`), which also takes `decl` down to the parse tree only (see its comment). #127 (connect and net/http out of the worker) and #120 are ready too. Exercise @ 26a2456: goldens, wasm size and exercise pass; check 2 fails on models, parser and loader (#116); check 3 on net/http and connect (#127); wasm 26461 KiB raw / 5457 KiB gzipped.
- Mission #107 (mission_problems) is active too; its content and its own mission issue (panyam/leetcoach#17) live in leetcoach. L1 is at 37/123 (leetcoach#25); leetcoach CI is on local-ci in `local` mode (leetcoach#27). Next: leetcoach#19 PR B, the 48 common problems. #102 (L3, P1) waits on leetcoach#20 for `problems/CATALOG.md`; #88 follows #102. Exercise: leetcoach's `make problems`, passed 2026-12-03 at leetcoach 6c4ea5a.
- `sdl serve` is one port now (:6060, `CANVAS_GATEWAY_SERVER_ADDRESS`); `CANVAS_GRPC_SERVER_ADDRESS` and `--grpcaddr` are gone (#128).
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53.
- #105 (Uber stages side by side) and #68 (declared-load preview) are waiting on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run (mission_problems): leetcoach#25 and #27 merged; filed panyam/ci-actions#34 (local-ci auto mode). Merged branches still on the remote: `golden-118`, `local-ci-56`, `wasm-cuts-111`, `stale-docs-108`, `remove-canvas-ws`.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
