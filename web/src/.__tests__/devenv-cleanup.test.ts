/**
 * DevEnv cleanup verification tests (#34 Phase 3).
 *
 * These tests verify that the old CanvasDashboardPage callback pattern has been
 * fully removed from active code. The WASM pipeline now uses DevEnvPage exclusively
 * for push updates from DevEnv to the browser.
 *
 * If any of these tests fail, it means dead CanvasDashboardPage code has been
 * reintroduced. The correct pattern is:
 * - DevEnv pushes via DevEnvPageHandler interface
 * - BrowserDevEnvPage (cmd/wasm/browser.go) forwards to DevEnvPageClient
 * - Browser registers as 'DevEnvPage' service, not 'CanvasDashboardPage'
 */

import * as fs from 'fs';
import * as path from 'path';

const WEB_DIR = path.join(__dirname, '..', '..');
const SRC_DIR = path.join(WEB_DIR, 'src');
const CMD_WASM_DIR = path.join(WEB_DIR, '..', 'cmd', 'wasm');

describe('DevEnv Cleanup: No CanvasDashboardPage in active code', () => {
  /**
   * Verifies that WorkspaceViewerPageBase does not import CanvasDashboardPageMethods.
   * The old interface is replaced by WorkspacePageMethods which uses CRUD-by-name
   * instead of bulk SetGeneratorList/SetMetricsList.
   */
  it('should not import CanvasDashboardPageMethods in WorkspaceViewerPageBase', () => {
    const basePath = path.join(SRC_DIR, 'pages/WorkspaceViewerPage/WorkspaceViewerPageBase.ts');
    const content = fs.readFileSync(basePath, 'utf-8');

    expect(content).not.toContain('CanvasDashboardPageMethods');
    expect(content).not.toContain('canvasDashboardPageClient');
  });

  /**
   * Verifies that WorkspaceViewerPageBase gets the presenter's updates from the
   * WatchWorkspace stream, through a Connect client over the worker (#53, #89).
   */
  it('should apply WatchWorkspace events in WorkspaceViewerPageBase', () => {
    const basePath = path.join(SRC_DIR, 'pages/WorkspaceViewerPage/WorkspaceViewerPageBase.ts');
    const workerPath = path.join(SRC_DIR, 'pages/WorkspaceViewerPage/SimulationWorker.ts');

    expect(fs.readFileSync(basePath, 'utf-8')).toContain('(event) => this.applyEvent(event)');
    expect(fs.readFileSync(workerPath, 'utf-8')).toContain('watchWorkspace(');
    expect(fs.readFileSync(workerPath, 'utf-8')).toContain('workerFetch(worker)');
  });

  /**
   * Verifies that WorkspaceViewerPageBase does not register as CanvasDashboardPage
   * browser service. Only DevEnvPage registration should exist.
   */
  it('should not register as CanvasDashboardPage browser service', () => {
    const basePath = path.join(SRC_DIR, 'pages/WorkspaceViewerPage/WorkspaceViewerPageBase.ts');
    const content = fs.readFileSync(basePath, 'utf-8');

    expect(content).not.toContain("registerBrowserService('CanvasDashboardPage'");
  });

  /**
   * Verifies that WorkspaceViewerPageBase does not use CanvasServiceClient.
   * All operations go through CanvasViewPresenterClient which delegates to DevEnv.
   */
  it('should not import CanvasServiceClient in WorkspaceViewerPageBase', () => {
    const basePath = path.join(SRC_DIR, 'pages/WorkspaceViewerPage/WorkspaceViewerPageBase.ts');
    const content = fs.readFileSync(basePath, 'utf-8');

    expect(content).not.toContain('CanvasServiceClient');
  });

  /**
   * Verifies that cmd/wasm/main.go does not create a CanvasDashboardPageClient.
   * The WASM pipeline uses DevEnvPageClient exclusively.
   */
  it('should not create CanvasDashboardPageClient in WASM main.go', () => {
    const mainPath = path.join(CMD_WASM_DIR, 'main.go');
    const content = fs.readFileSync(mainPath, 'utf-8');

    expect(content).not.toContain('CanvasDashboardPageClient');
    expect(content).not.toContain('CanvasDashboardPage');
  });

  /**
   * Verifies that the WASM main serves the presenter through goapplib's wasmhost,
   * and that the go-wasmjs browser forwarder is gone (#53).
   */
  it('should serve the presenter through wasmhost in main.go', () => {
    const content = fs.readFileSync(path.join(CMD_WASM_DIR, 'main.go'), 'utf-8');

    expect(content).toContain('wasmhost.New("sdl")');
    expect(content).toContain('h.Serve(presenterhost.Handler(h, ');
    expect(fs.existsSync(path.join(CMD_WASM_DIR, 'browser.go'))).toBe(false);
  });
});
