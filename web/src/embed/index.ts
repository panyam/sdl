import './embed.css';
import { compileWasm } from '@panyam/tsappkit/wasmhost';
import type { WorkerAssets } from '../pages/WorkspaceViewerPage/SimulationWorker';
import { readBlockConfig, workerFiles } from './config';
import { SdlBlock } from './sdl-block';

export { SdlBlock };

declare global {
    interface Window {
        // The page's blocks, for e2e checks and the browser console.
        sdlBlocks?: SdlBlock[];
    }
}

export interface MountOptions {
    /** The folder, ending in /, that serves dist/'s wasm/, wasmhost/ and wasm_exec.js. Defaults to the bundle's parent folder. */
    assetsBase?: string | URL;
}

/**
 * Turns every `<sdl>` element under root into a live block (#133). Blocks share
 * one compile of the wasm, which starts when the first block scrolls into view.
 */
export function mountAll(root: ParentNode = document, opts: MountOptions = {}): SdlBlock[] {
    const base = opts.assetsBase ? new URL(opts.assetsBase, document.baseURI) : new URL(/* @vite-ignore */ '../', import.meta.url);
    const files = workerFiles(base);
    let wasm: Promise<WebAssembly.Module> | null = null;
    const assets = (): WorkerAssets => ({ ...files, wasm: (wasm ??= compileWasm(files.wasm)) });

    const blocks: SdlBlock[] = [];
    for (const el of root.querySelectorAll<HTMLElement>('sdl:not([data-state])')) {
        blocks.push(new SdlBlock(el, readBlockConfig(el, document.baseURI), assets));
    }
    window.sdlBlocks = [...(window.sdlBlocks ?? []), ...blocks];
    return blocks;
}

if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => mountAll());
} else {
    mountAll();
}
