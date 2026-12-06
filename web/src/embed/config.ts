import type { WorkerAssets } from '../pages/WorkspaceViewerPage/SimulationWorker';

/** The parts a block can show, in the order it lays them out. */
export const PANELS = ['diagram', 'metrics', 'controls', 'source'] as const;
export type Panel = typeof PANELS[number];

const DEFAULT_SHOW: Panel[] = ['diagram', 'metrics', 'controls'];

/** What an `<sdl>` element asks for, read from its attributes and body. */
export interface BlockConfig {
    /** The design's URL, resolved against the page. Null when the source is inline. */
    src: string | null;
    /** The element's body text, used when there's no src. */
    inline: string;
    /** The system to run. Empty means the design's first system. */
    system: string;
    show: Set<Panel>;
    caption: string;
    /** An image shown until the simulation draws its diagram. */
    placeholder: string | null;
    /** Whether the generators start once the system loads. */
    autostart: boolean;
}

/** Reads an `<sdl>` element. Unknown names in `show` are dropped. */
export function readBlockConfig(el: Element, baseURI: string): BlockConfig {
    const attr = (name: string) => el.getAttribute(name)?.trim() ?? '';
    const resolve = (url: string) => (url ? new URL(url, baseURI).href : null);

    const show = new Set<Panel>();
    const listed = attr('show');
    const names = listed ? listed.split(',').map(s => s.trim()) : DEFAULT_SHOW;
    for (const name of names) {
        if ((PANELS as readonly string[]).includes(name)) show.add(name as Panel);
    }

    return {
        src: resolve(attr('src')),
        inline: el.textContent ?? '',
        system: attr('system'),
        show,
        caption: attr('caption'),
        placeholder: resolve(attr('placeholder')),
        autostart: attr('autostart') !== 'false',
    };
}

/**
 * The worker's files under `base`, laid out as `make wasmbin dash` writes them
 * to dist/: the bundle sits in embed/, beside wasm/, wasmhost/ and wasm_exec.js.
 */
export function workerFiles(base: URL): Omit<WorkerAssets, 'wasm'> & { wasm: string } {
    return {
        worker: new URL('wasmhost/worker.js', base).href,
        exec: new URL('wasm_exec.js', base).href,
        wasm: new URL('wasm/sdl.wasm', base).href,
        ns: 'sdl',
    };
}
