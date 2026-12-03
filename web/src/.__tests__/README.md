# SDL Web Dashboard Unit Tests

Vitest unit tests for the dashboard. The directory name starts with a dot, and `vitest.config.ts` must say `.__tests__`, not `__tests__`.

## Running Tests

```bash
make webtest                        # from the repo root, runs vitest once

cd web
pnpm test                           # watch mode
pnpm test:unit:coverage             # coverage in the terminal and coverage/
pnpm test -- src/.__tests__/components/metrics-panel.test.ts
```

## Layout

```
.__tests__/
├── components/   # generators-panel, metrics-panel, tabbed-editor titles
├── pages/        # boot config, design switching on the workspace page
├── mocks/        # monaco-editor.ts, aliased in vitest.config.ts
├── *.test.ts     # checks that removed code stays removed
└── setup.ts      # global setup
```

## Mocks

- **Monaco Editor** resolves to `mocks/monaco-editor.ts` through an alias in `vitest.config.ts`.
- **Chart.js**, `ResizeObserver` and `IntersectionObserver` are mocked in `setup.ts`.
- `pages/workspace-system-switch.test.ts` drives the page with `WatchWorkspace` events through `apply(...)`, so it needs no worker.

## Common Issues

- **Monaco errors.** Check the alias in `vitest.config.ts` and `mocks/monaco-editor.ts`.
- **Slow async tests.** Pass a timeout as the third argument to `it(...)`.
