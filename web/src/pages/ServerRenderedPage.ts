import { BasePage } from '@panyam/tsappkit';

/**
 * The page object for server-rendered pages (workspace listing, create workspace). These pages
 * have no components of their own; tsappkit's BasePage gives them the header's theme toggle,
 * modals and toasts (#84).
 */
export class ServerRenderedPage extends BasePage {}
