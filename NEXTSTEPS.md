# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- Mission #113 (mission_engine_boundary) is active at 1/8. #121 merged (#118: goldens, error corpus, `make enginecheck`). Next: #114 (values into `lib/value`) and #111 (wasm import cut), planned in parallel. Exercise `make enginecheck` @ 26c7792: goldens and exercise pass, both import checks fail as expected, wasm 32100 KiB raw / 6615 KiB gzipped.
- Mission #107 (mission_problems) is active too. Its first ticket, #102 (L3, P1), waits on panyam/leetcoach#20 (L2) for `problems/CATALOG.md`; #88 (jitter) follows #102. Exercise: leetcoach's `make problems`, last run 2026-12-03 after #109. #118 now rejects generator targets that name no method, so its next run may show problems that stopped loading.
- CI is on local-ci (#119 merged, #56). `make hooks` is installed in this clone.
- sdl's first tag is v0.1.0; goapplib and tsappkit are at 0.7.53.
- #105 (Uber stages side by side), #68 (declared-load preview) and #108 (stale console/REST docs, PR #123 open) are waiting on their triggers.
- GitHub lists 4 Go Dependabot alerts (grpc, x/net) for versions go.mod is already past; not rescanned since 2026-09-02.
- This run: merged #119 and #121; filed #120 (return-type check, runtime eval panics); commented on #110. Merged branches `golden-118`, `local-ci-56` and `remove-canvas-ws` are still on the remote.

## Across threads

- PR bodies follow the start-pr format, and each merge on the active mission gets a mission log comment (see `~/.claude/skills/retriage/CONVENTIONS.md`).
