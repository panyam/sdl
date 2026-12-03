import { readSpec, mountIslands, SPEC_ELEMENT_ID, Registry } from '@panyam/tsappkit';

/** The workspace island's config, as goapplib's page spec carries it (#86). */
export interface WorkspaceConfig {
    workspaceId: string;
    workspaceName: string;
    readonly: boolean;
}

/** Reads the workspace island's config, filling defaults for anything missing or of the wrong type. */
export function workspaceConfig(raw: Record<string, unknown>): WorkspaceConfig {
    return {
        workspaceId: typeof raw.workspaceId === 'string' && raw.workspaceId ? raw.workspaceId : 'default',
        workspaceName: typeof raw.workspaceName === 'string' ? raw.workspaceName : '',
        readonly: raw.readonly === true,
    };
}

export interface PageStarters {
    /** Starts the workspace page in its slot. */
    startWorkspace: (el: HTMLElement, config: WorkspaceConfig) => void;
    /** Starts a server-rendered page, one with no page spec. */
    startPlain: () => void;
}

/**
 * Starts the page: mounts the islands the server's page spec names, or starts a plain page
 * when there's no spec. Slots are element ids, since #app comes from goapplib's BorderLayout.
 */
export function bootPage(doc: Document, starters: PageStarters): void {
    const spec = readSpec(doc.getElementById(SPEC_ELEMENT_ID)?.textContent);
    if (!spec || spec.islands.length === 0) {
        starters.startPlain();
        return;
    }
    const registry: Registry<null, HTMLElement, void, null> = {
        workspace: (el, island) => starters.startWorkspace(el, workspaceConfig(island.config)),
    };
    mountIslands(spec, registry, (slot) => doc.getElementById(slot), () => null, null, (m) => console.error(m));
}
