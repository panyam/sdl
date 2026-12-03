# SDL Web Dashboard

The dashboard for `sdl serve`: workspace pages rendered by the Go server, plus a TypeScript app that runs the simulation in a WASM Web Worker. `web/SUMMARY.md` covers the architecture, and `web/CLAUDE.md` has the working notes (templates, dock, Monaco, worker).

## Setup

Prerequisites are Node.js with pnpm, and Go for the WASM build.

```bash
# From the repo root
make wasmbin dash   # dist/wasm/sdl.wasm, dist/wasm_exec.js and the Vite bundle in dist/
make install        # the sdl CLI
sdl serve           # http://localhost:6060
```

devloop rebuilds the bundle, the worker and the server as files change, so you rarely run these by hand.

## Tests

```bash
make webtest     # vitest, tests in web/src/.__tests__/
make dashcheck   # loads the dashboard pages in Playwright, light and dark, and fails on console errors
```

`make dashcheck` needs `make wasmbin dash` first, and `cd web && npx playwright install chromium` once per Playwright version.

## Generated code

`web/gen/` holds the TypeScript generated from `protos/` by `protoc-gen-es`. Don't edit it. Proto changes regenerate it (`make buf`).

## Troubleshooting

- **A page loads but nothing runs.** Check that `dist/wasm/sdl.wasm`, `dist/wasm_exec.js` and `dist/wasmhost/worker.js` all exist. The page needs all three.
- **Utility classes missing from server-rendered pages.** `tailwind.config.js` must scan `./templates/**/*.html`, relative to `web/`.
