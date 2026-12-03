import './style.css';
import { BasePage, LifecycleController } from '@panyam/tsappkit';
import { WorkspaceViewerPageDockView } from './pages/WorkspaceViewerPage';
import { ServerRenderedPage } from './pages/ServerRenderedPage';
import { bootPage } from './boot';

declare global {
  interface Window {
    // The running page, for e2e checks and the browser console.
    workspaceViewerPage?: BasePage;
    sdlPage?: BasePage;
  }
}

// Runs a page through tsappkit's lifecycle. Each page runs one BasePage, which wires the theme toggle.
async function start(name: 'workspaceViewerPage' | 'sdlPage', page: BasePage): Promise<void> {
  window[name] = page;
  await new LifecycleController(page.eventBus, LifecycleController.DefaultConfig).initializeFromRoot(page);
}

document.addEventListener('DOMContentLoaded', () => {
  bootPage(document, {
    startWorkspace: (_el, config) => start('workspaceViewerPage', new WorkspaceViewerPageDockView('WorkspaceViewerPageDockView', config)),
    startPlain: () => start('sdlPage', new ServerRenderedPage('ServerRenderedPage')),
  });
});
