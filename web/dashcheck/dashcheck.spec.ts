import { test, expect, Page } from '@playwright/test';

// Loads each dashboard page in light and dark mode and fails on console errors (#82).
// Mission #87's exercise: `make wasmbin dash && make dashcheck`.

const SHOTS = process.env.DASHCHECK_SHOTS || 'test-results/shots';

// Console errors that are known and harmless. Anything else fails the check.
const ALLOWED_ERRORS: RegExp[] = [
  /favicon\.ico/,
  /Could not create web worker/i,
];

type Theme = 'light' | 'dark';

function collectErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      errors.push(`console: ${msg.text()} @ ${msg.location().url}`);
    }
  });
  page.on('pageerror', (err) => errors.push(`pageerror: ${err.message}`));
  return errors;
}

function unexpected(errors: string[]): string[] {
  return errors.filter((e) => !ALLOWED_ERRORS.some((re) => re.test(e)));
}

async function useTheme(page: Page, theme: Theme): Promise<void> {
  await page.emulateMedia({ colorScheme: theme });
  await page.addInitScript((t) => localStorage.setItem('theme', t), theme);
}

async function expectTheme(page: Page, theme: Theme): Promise<void> {
  await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
}

async function shot(page: Page, name: string): Promise<void> {
  // The splash fades out and is then removed; a shot taken mid-fade differs run to run.
  await expect(page.locator('#splash-screen')).toHaveCount(0, { timeout: 10_000 });
  const path = `${SHOTS}/${name}.png`;
  await page.screenshot({ path });
  console.log(`screenshot: ${path}`);
}

async function waitForWorkspace(page: Page): Promise<void> {
  await expect(page.locator('#dockview-container .dv-default-tab').first()).toBeVisible({ timeout: 30_000 });
  await expect(page.locator('.monaco-editor').first()).toBeVisible({ timeout: 30_000 });
  // The diagram is drawn from the WASM presenter's push, so this waits on WASM too.
  await expect(page.locator('.diagram-container svg g.node, #dockview-container svg g.node').first())
    .toBeVisible({ timeout: 30_000 });
  // The dock fills the space below the header and ends at the window's bottom edge (#84).
  const dock = await page.locator('#dockview-container').boundingBox();
  const viewport = page.viewportSize();
  expect(dock && viewport && Math.round(dock.y + dock.height)).toBe(viewport?.height);
}

for (const theme of ['light', 'dark'] as Theme[]) {
  test.describe(`${theme} mode`, () => {
    test.beforeEach(async ({ page }) => {
      await useTheme(page, theme);
    });

    test('workspace listing', async ({ page }) => {
      const errors = collectErrors(page);
      await page.goto('/workspaces/');
      await expectTheme(page, theme);
      await expect(page.locator('a[href^="/workspaces/uber"]').first()).toBeVisible();
      await shot(page, `listing-${theme}`);
      expect(unexpected(errors)).toEqual([]);
    });

    test('create workspace', async ({ page }) => {
      const errors = collectErrors(page);
      await page.goto('/workspaces/new');
      await expectTheme(page, theme);
      await expect(page.locator('form[action="/workspaces/new"] input#name')).toBeVisible();
      await shot(page, `create-${theme}`);
      expect(unexpected(errors)).toEqual([]);
    });

    test('uber workspace view', async ({ page }) => {
      const errors = collectErrors(page);
      await page.goto('/workspaces/uber/view');
      await expectTheme(page, theme);
      await waitForWorkspace(page);
      await shot(page, `workspace-${theme}`);
      expect(unexpected(errors)).toEqual([]);
    });

    // A static page with two <sdl> blocks, each running its own worker (#133).
    test('embedded sdl blocks', async ({ page }) => {
      const errors = collectErrors(page);
      await page.goto('/embed/demo.html');
      const html = expect(page.locator('html'));
      await (theme === 'dark' ? html.toHaveClass(/dark/) : html.not.toHaveClass(/dark/));
      const blocks = page.locator('sdl');
      await expect(blocks).toHaveCount(2);
      for (const block of await blocks.all()) {
        // A block starts when it scrolls into view, and polls metrics only while it shows.
        await block.scrollIntoViewIfNeeded();
        await expect(block).toHaveAttribute('data-state', 'running', { timeout: 30_000 });
        await expect(block.locator('svg g.node').first()).toBeVisible();
        await expect(block.locator('.sdl-block-placeholder')).toBeHidden();
        await expect(block.locator('[data-latest]').first()).not.toHaveText('–', { timeout: 15_000 });
      }
      await page.evaluate(() => window.scrollTo(0, 0));
      await page.screenshot({ path: `${SHOTS}/embed-${theme}.png`, fullPage: true });
      expect(unexpected(errors)).toEqual([]);
    });
  });
}

// The header's theme toggle works on every page (#84).
for (const [name, path] of [
  ['workspace listing', '/workspaces/'],
  ['create workspace', '/workspaces/new'],
  ['uber workspace view', '/workspaces/uber/view'],
] as const) {
  test(`theme toggle on ${name}`, async ({ page }) => {
    const errors = collectErrors(page);
    await useTheme(page, 'light');
    await page.goto(path);
    if (path.endsWith('/view')) await waitForWorkspace(page);
    await expectTheme(page, 'light');
    await page.locator('#theme-toggle-button').click();
    await expectTheme(page, 'dark');
    // The dock follows the document theme (#85).
    if (path.endsWith('/view')) await expect(page.locator('#dockview-container .dockview-theme-dark')).toHaveCount(1);
    expect(unexpected(errors)).toEqual([]);
  });
}

// On a phone the header's menu button opens a drawer with the nav, and sdl has no logins to offer (#96).
test('header drawer on a narrow screen', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.setViewportSize({ width: 375, height: 700 });
  await page.goto('/workspaces/');
  const workspacesLink = page.locator('#header-actions-drawer a[href="/workspaces/"]');
  await expect(workspacesLink).toBeHidden();

  await page.locator('#header-actions-menu-btn').click();
  await expect(workspacesLink).toBeVisible();
  // The drawer slides down over 300ms and stops right under the header.
  const headerBottom = await page.locator('header').evaluate((h) => h.parentElement!.getBoundingClientRect().bottom);
  const drawer = page.locator('#header-actions-drawer .header-drawer-container');
  await expect.poll(async () => (await drawer.boundingBox())?.y).toBe(headerBottom);
  await expect(page.locator('a[href="/login"], a[href="/profile"], a[href="/auth/logout"]')).toHaveCount(0);
  await shot(page, 'header-drawer-narrow');
  expect(unexpected(errors)).toEqual([]);
});

// On a desktop the nav sits centred in the header (#96).
test('header nav is centred in the header', async ({ page }) => {
  await useTheme(page, 'light');
  await page.goto('/workspaces/');
  const header = (await page.locator('header').boundingBox())!;
  const tab = (await page.locator('#header-actions-drawer .navigation-tab').first().boundingBox())!;
  expect(Math.abs((tab.y + tab.height / 2) - (header.y + header.height / 2))).toBeLessThanOrEqual(1);
});

// A design that imports another by URL loads, and the simulation runs off the page's main
// thread. Before #53 the import's fetch waited inside a synchronous wasm export and hung the page.
test('a design importing by URL loads in the worker', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.route('**/workspaces/uber/view', async (route) => {
    const res = await route.fetch();
    const origin = new URL(route.request().url()).origin;
    const design = [
      `import UberMVPArch from "${origin}/examples/uber/mvp.sdl"`,
      'system UberMVP(arch UberMVPArch) {',
      '    generator("url_import", arch.webserver.RequestRide, rate(5))',
      '}',
    ].join('\n').replace(/"/g, '&#34;');
    const html = (await res.text()).replace(
      /(<textarea class="sdl-design-source" data-design="UberMVP"[^>]*>)[\s\S]*?(<\/textarea>)/,
      (_m, open, close) => open + design + close);
    await route.fulfill({ response: res, body: html });
  });
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);
  await page.locator('#workspace-toolbar select').selectOption('UberMVP');
  await expect(page.locator('button[data-name="url_import"]')).toHaveCount(1, { timeout: 15_000 });
  await expect(page.locator('button[data-name="drivers"]')).toHaveCount(0);
  expect(await page.evaluate(() => 'sdl' in window)).toBe(false);
  expect(unexpected(errors)).toEqual([]);
});

async function startUberMVP(page: Page, rate: string): Promise<void> {
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);
  await page.locator('#workspace-toolbar select').selectOption('UberMVP');
  await expect(page.locator('[data-metric="request_latency"]')).toBeVisible({ timeout: 15_000 });
  await page.locator('.dv-default-tab-content', { hasText: /^Generators$/ }).click();
  const input = page.locator('input[data-name="baseline"]');
  await input.fill(rate);
  await input.dispatchEvent('change');
  await page.locator('[data-action="start-all"]').click();
}

// Each run gets a fresh worker, so the browser gets the last run's memory back. The last run's
// charts stay up after Stop all, and the next Start all replaces the worker, keeping the page's
// generator rates (#89).
test('a new run starts on a fresh worker', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await startUberMVP(page, '50');
  const latest = page.locator('[data-metric="request_latency"] [data-latest]');
  await expect(latest).toHaveText(/\d+(\.\d+)? ms/, { timeout: 30_000 });

  await page.locator('[data-action="stop-all"]').click();
  await page.waitForTimeout(1500);
  await expect(latest).toHaveText(/\d+(\.\d+)? ms/);
  await page.evaluate("window.firstWorker = window.workspaceViewerPage.simulation.worker");

  await page.locator('[data-action="start-all"]').click();
  await expect.poll(() => page.evaluate("window.workspaceViewerPage.simulation.worker !== window.firstWorker")).toBe(true);
  await expect(page.locator('input[data-name="baseline"]')).toHaveValue('50');
  await expect(latest).toHaveText(/\d+(\.\d+)? ms/, { timeout: 30_000 });
  await page.locator('[data-action="stop-all"]').click();
  expect(unexpected(errors)).toEqual([]);
});

// The simulation runs in a worker, so heavy traffic leaves the page's main thread mostly idle.
// With the simulation on the main thread, 2000 req/s kept it busy 31% of the time (#89).
test('heavy traffic leaves the main thread idle', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await startUberMVP(page, '2000');
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  const busy = async () => (await cdp.send('Performance.getMetrics')).metrics.find((m) => m.name === 'TaskDuration')!.value;
  await page.waitForTimeout(2000);
  const before = await busy();
  await page.waitForTimeout(10_000);
  expect(await busy() - before).toBeLessThan(1.5);
  await page.locator('[data-action="stop-all"]').click();
  expect(unexpected(errors)).toEqual([]);
});

// A million calls a second keeps the worker's one thread busy, so no request gets an answer,
// Stop all included. The page notices and offers a restart with generators stopped (#226).
test('a stalled worker offers a restart', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await startUberMVP(page, '1000000');
  const banner = page.locator('.stall-banner');
  await expect(banner).toBeVisible({ timeout: 10_000 });
  await shot(page, 'stall-banner');

  await banner.locator('[data-action="restart-stalled"]').click();
  await expect(banner).toBeHidden({ timeout: 15_000 });
  await expect(page.locator('button[data-name="baseline"]')).toHaveAttribute('data-enabled', 'false');
  await expect(page.locator('input[data-name="baseline"]')).toHaveValue('1000000');
  const ms = await page.evaluate(`(async () => {
    const t = performance.now();
    await window.workspaceViewerPage.simulation.stats();
    return performance.now() - t;
  })()`);
  expect(ms).toBeLessThan(1000);
  expect(unexpected(errors)).toEqual([]);
});

test('a stalled embedded block offers a restart', async ({ page }) => {
  const errors = collectErrors(page);
  await page.goto('/embed/demo.html');
  const block = page.locator('sdl').first();
  await expect(block).toHaveAttribute('data-state', 'running', { timeout: 30_000 });
  const input = block.locator('input[data-name="baseline"]');
  await input.fill('1000000');
  await input.dispatchEvent('change');
  await expect(block).toHaveAttribute('data-state', 'stalled', { timeout: 10_000 });
  const banner = block.locator('.stall-banner');
  await expect(banner).toBeVisible();

  await banner.locator('[data-action="restart-stalled"]').click();
  await expect(block).toHaveAttribute('data-state', 'running', { timeout: 15_000 });
  await expect(banner).toBeHidden();
  await expect(block.locator('button[data-name="baseline"]')).toHaveAttribute('data-enabled', 'false');
  await expect(input).toHaveValue('1000000');
  expect(unexpected(errors)).toEqual([]);
});

// UberModern asks for 100 and 1000 req/s. Before #214's outcome cache, the worker spent its
// time in GC. getMetricPoints took 1 to 10s to answer every few calls (#216).
test('uber modern traffic keeps the worker answering', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);

  await page.locator('#workspace-toolbar select').selectOption('UberModern');
  await expect(page.locator('[data-metric="location_lookup"]')).toBeVisible({ timeout: 15_000 });
  await page.locator('.dv-default-tab-content', { hasText: /^Generators$/ }).click();
  await page.locator('[data-action="start-all"]').click();

  const replyTimes: number[] = [];
  for (let i = 0; i < 20; i++) {
    replyTimes.push(await page.evaluate(`(async () => {
      const t = performance.now();
      await Promise.race([
        window.workspaceViewerPage.simulation.client.getMetricPoints({
          workspaceId: 'uber', metricName: 'request_latency', after: 0, limit: 0,
        }),
        new Promise((resolve) => setTimeout(resolve, 5000)),
      ]);
      return Math.round(performance.now() - t);
    })()`));
    await page.waitForTimeout(1000);
  }
  // The worker's GC and tick-gap numbers, so a failure says whether GC or a frozen thread held
  // the replies (#245). Read after the loop, since a frozen worker can't answer either.
  const stats = (await Promise.all(page.workers().map((w) => w.evaluate('globalThis.sdlRuntimeStats?.()'))))
    .find(Boolean);
  expect(Math.max(...replyTimes), `reply times in ms: ${replyTimes}; worker: ${stats}`).toBeLessThan(1000);
  for (const metric of ['request_latency', 'location_lookup']) {
    await expect(page.locator(`[data-metric="${metric}"] [data-latest]`)).toHaveText(/\d+(\.\d+)? ms/);
  }

  await page.locator('[data-action="stop-all"]').click();
  expect(unexpected(errors)).toEqual([]);
});

// The dock saves its layout: a panel closed before a reload stays closed (#85).
test('dock layout survives a reload', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);
  const flowTab = page.locator('.dv-default-tab-content', { hasText: /^Flow Rates$/ });
  await expect(flowTab).toHaveCount(1);

  await page.evaluate("window.workspaceViewerPage.dock.toggle('flow-rates')");
  await expect(flowTab).toHaveCount(0);

  await page.reload();
  await waitForWorkspace(page);
  await expect(page.locator('.dv-default-tab-content', { hasText: /^Console$/ })).toHaveCount(1);
  await expect(flowTab).toHaveCount(0);
  expect(unexpected(errors)).toEqual([]);
});

// The dock's Panels and ⋯ menus open as dropdowns, one item per row, over the page (#85).
test('dock menus open as dropdowns', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);

  const tops = (sel: string) => page.locator(sel).evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
  const toolbar = await page.locator('#workspace-toolbar').boundingBox();

  await page.locator('.dock-panels-btn').click();
  const panelTops = await tops('.dock-panels-list .dock-panels-item');
  expect(new Set(panelTops).size).toBe(panelTops.length);
  // The list drops below the toolbar rather than widening it.
  expect(await page.locator('#workspace-toolbar').boundingBox()).toEqual(toolbar);
  await shot(page, 'panels-menu');
  await page.keyboard.press('Escape');

  await page.locator('.dock-move-btn').first().click();
  const moveTops = await tops('.dock-menu .dock-menu-item');
  expect(moveTops.length).toBeGreaterThan(1);
  expect(new Set(moveTops).size).toBe(moveTops.length);
  await shot(page, 'move-menu');
  expect(unexpected(errors)).toEqual([]);
});

// The editor panel's tab names the open design (#85).
test('editor tab title follows the open design', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);
  await page.locator('#workspace-toolbar select').selectOption('UberMVP');
  await expect(page.locator('.dv-default-tab-content', { hasText: /^UberMVP:UberMVP\.sdl$/ })).toHaveCount(1);
  expect(unexpected(errors)).toEqual([]);
});

// An error typed into the open design is underlined, and fixing it clears the marker (#110).
test('editor marks SDL errors as you type', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/edit');
  await waitForWorkspace(page);
  await page.locator('#workspace-toolbar select').selectOption('UberMVP');
  const editor = page.locator('.monaco-editor').filter({ visible: true }).first();
  const squiggles = editor.locator('.squiggly-error');
  await expect(squiggles).toHaveCount(0);

  // The typo goes at the very start of the design, where the parser reports it (1:1) on a line
  // the editor has drawn. Typed mid-file, the error lands further down, often out of view, where
  // Monaco draws no squiggle. Only plain keys: in Playwright's Chromium on macOS, Cmd shortcuts
  // (Cmd+End, Cmd+Down, Cmd+A) don't reliably reach the editor (#245).
  await editor.locator('.view-lines').click({ position: { x: 2, y: 2 } });
  await page.keyboard.press('Home');
  const typo = 'bogus ';
  await page.keyboard.type(typo);
  await expect(squiggles.first()).toBeVisible({ timeout: 5_000 });

  for (let i = 0; i < typo.length; i++) await page.keyboard.press('Backspace');
  await expect(squiggles).toHaveCount(0, { timeout: 5_000 });
  expect(unexpected(errors)).toEqual([]);
});

// The flow from #65: start the MVP's traffic and see a latency chart get a value.
test('uber MVP traffic reaches the metrics chart', async ({ page }) => {
  const errors = collectErrors(page);
  await useTheme(page, 'light');
  await page.goto('/workspaces/uber/view');
  await waitForWorkspace(page);

  await page.locator('#workspace-toolbar select').selectOption('UberMVP');
  await expect(page.locator('[data-metric="request_latency"]')).toBeVisible({ timeout: 15_000 });
  await page.locator('.dv-default-tab-content', { hasText: /^Generators$/ }).click();
  await page.locator('[data-action="start-all"]').click();

  const latest = page.locator('[data-metric="request_latency"] [data-latest]');
  await expect(latest).toHaveText(/\d+(\.\d+)? ms/, { timeout: 30_000 });
  await shot(page, 'workspace-traffic');

  await page.locator('[data-action="stop-all"]').click();
  expect(unexpected(errors)).toEqual([]);
});
