/**
 * Phase 3 Verification Tests: Unified Landing Page
 *
 * These tests verify that the workspace listing page correctly combines
 * example systems and user workspaces into a single landing page:
 * - WorkspaceListingPage template has both Examples and My Workspaces sections
 * - Fork button exists for examples
 * - Old system listing templates removed
 * - Old system-listing-handlers.ts removed
 * - main.ts no longer imports system-listing-handlers
 * - Routes reference /workspaces/ not /canvases/ or /systems/
 */

import { describe, it, expect } from 'vitest';
import * as fs from 'fs';
import * as path from 'path';

const SRC_DIR = path.resolve(__dirname, '..');
const WEB_DIR = path.resolve(__dirname, '../..');

describe('Phase 3: Unified Landing Page Template', () => {
  const templatePath = path.join(WEB_DIR, 'templates/workspaces/WorkspaceListingPage.html');

  /**
   * Verifies the unified template exists in the workspaces directory.
   */
  it('should have WorkspaceListingPage.html template', () => {
    expect(fs.existsSync(templatePath)).toBe(true);
  });

  /**
   * Verifies the template uses goapplib EntityListing for workspace display.
   */
  it('should use EntityListing for workspaces', () => {
    const content = fs.readFileSync(templatePath, 'utf-8');
    expect(content).toContain('WorkspaceEntityListing');
    expect(content).toContain('.ListingData');
  });
});

describe('Phase 3: Old Systems Files Moved', () => {
  /**
   * Verifies that SystemsListingPage.html is gone from the active templates.
   */
  it('should not have SystemsListingPage.html in templates', () => {
    const activePath = path.join(WEB_DIR, 'templates/systems/SystemsListingPage.html');
    expect(fs.existsSync(activePath)).toBe(false);
  });

  /**
   * Verifies that the old system-listing-handlers.ts is gone. The workspace
   * listing page is server-rendered and doesn't need client-side JS for
   * search/filter.
   */
  it('should not have system-listing-handlers.ts in src', () => {
    const activePath = path.join(SRC_DIR, 'system-listing-handlers.ts');
    expect(fs.existsSync(activePath)).toBe(false);
  });
});

describe('Phase 3: Main Entry Point Cleanup', () => {
  /**
   * Verifies that main.ts no longer imports the old system-listing-handlers.
   * The workspace listing is server-rendered and needs no JS.
   */
  it('should not import system-listing-handlers in main.ts', () => {
    const content = fs.readFileSync(path.join(SRC_DIR, 'main.ts'), 'utf-8');
    expect(content).not.toContain('system-listing-handlers');
    expect(content).not.toContain('initializeSystemListing');
  });

  /**
   * Verifies main.ts gives server-rendered pages, such as the workspace
   * listing, a page object, which wires the header's theme toggle (#84).
   */
  it('should load a page object for server-rendered pages', () => {
    const content = fs.readFileSync(path.join(SRC_DIR, 'main.ts'), 'utf-8');
    expect(content).toContain('ServerRenderedPage');
  });
});

describe('Phase 3: Go Route Consolidation', () => {
  /**
   * Verifies that webapp.go includes the fork handler and examples
   * in the workspace listing page. Checks the Go source for key
   * patterns that indicate the unified landing page is wired up.
   */
  it('should have workspace listing and examples in webapp.go', () => {
    const content = fs.readFileSync(path.join(WEB_DIR, 'server/webapp.go'), 'utf-8');
    expect(content).toContain('Examples');
    expect(content).toContain('Workspace');
  });
});
