import './style.css';
import { BasePage } from '@panyam/tsappkit';
import { WorkspaceViewerPageDockView } from './pages/WorkspaceViewerPage';
import { ServerRenderedPage } from './pages/ServerRenderedPage';

// Get page type from window.sdlPageData (set by server template)
const pageData = (window as any).sdlPageData || {};
const pageType = pageData.pageType;

console.log(`[SDL] Page type: ${pageType}`, pageData);

// Each page runs one tsappkit BasePage, which wires the theme toggle.
switch (pageType) {
  case 'workspace-dashboard':
    // Workspace IDE — uses LCMComponent lifecycle from tsappkit
    WorkspaceViewerPageDockView.loadAfterPageLoaded('workspaceViewerPage', WorkspaceViewerPageDockView, 'WorkspaceViewerPageDockView');
    break;

  default:
    // Server-rendered pages (workspace listing, create workspace)
    BasePage.loadAfterPageLoaded('sdlPage', ServerRenderedPage, 'ServerRenderedPage');
}
