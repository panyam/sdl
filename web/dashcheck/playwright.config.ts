import { defineConfig, devices } from '@playwright/test';

// Config for `make dashcheck` (#82). scripts/dashcheck.sh serves sdl and sets
// DASHCHECK_URL and DASHCHECK_SHOTS; run it through that script.
export default defineConfig({
  testDir: '.',
  timeout: 90_000,
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  reporter: 'list',
  use: {
    baseURL: process.env.DASHCHECK_URL || 'http://localhost:16061',
    viewport: { width: 1440, height: 900 },
    trace: 'retain-on-failure',
  },
  outputDir: process.env.DASHCHECK_SHOTS ? `${process.env.DASHCHECK_SHOTS}/results` : 'test-results',
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
});
