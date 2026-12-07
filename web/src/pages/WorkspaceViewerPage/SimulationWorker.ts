import { createClient, type Client } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import {
    addFiles, compileWasm, startWorker, workerFetch, workerStats,
    type Files, type StartWorkerOptions, type WorkerStats,
} from '@panyam/tsappkit/wasmhost';
import { WorkspacePresenter } from '../../../gen/sdl/v1/services/presenter_pb';
import type { WorkspaceEvent } from '../../../gen/sdl/v1/models/presenter_pb';
import { Watchdog } from './watchdog';

/** The presenter's Connect client, answered by the simulation's Web Worker (#53). */
export type PresenterClient = Client<typeof WorkspacePresenter>;

/**
 * The worker's files. The wasm is a URL, or a compiled module that several
 * workers share, as the embedded blocks on one page do (#133).
 */
export type WorkerAssets = Omit<StartWorkerOptions, 'wasm'> & { wasm: string | Promise<WebAssembly.Module> };

/**
 * The simulation's Web Worker, which the page can replace (#89).
 *
 * Wasm memory only grows, so the browser gets a run's memory back only when its
 * worker ends. restart() ends the worker and starts a fresh one. The client
 * stays the same object across restarts, and each call goes to the current
 * worker. The worker's state goes with it, so after a restart the page pushes
 * its designs in again and reloads them.
 *
 * While watched, a Watchdog pings the worker and reports when it stops
 * answering, as a load too heavy for its one thread makes it do (#226).
 */
export class SimulationWorker {
    readonly client: PresenterClient;
    private worker: Worker | null = null;
    // Aborted when the worker ends, which rejects every request still waiting on it.
    private run: AbortController | null = null;
    private readonly opts: StartWorkerOptions;
    private readonly watchdog: Watchdog;

    constructor(
        assets: WorkerAssets,
        private readonly workspaceId: string,
        private readonly onEvent: (event: WorkspaceEvent) => void,
        private readonly onStreamError: (err: unknown) => void,
        onStallChange: (stalled: boolean) => void = () => {},
    ) {
        this.watchdog = new Watchdog(async () => workerStats(this.current()), onStallChange);
        // One compile for every worker this page starts, so a restart only instantiates.
        this.opts = { ...assets, wasm: typeof assets.wasm === 'string' ? compileWasm(assets.wasm) : assets.wasm };
        this.client = createClient(WorkspacePresenter, createConnectTransport({
            baseUrl: location.origin,
            fetch: (input, init) => {
                const worker = this.current();
                const run = this.run!.signal;
                const signal = init?.signal ? AbortSignal.any([init.signal, run]) : run;
                return workerFetch(worker)(input, { ...init, signal });
            },
        }));
    }

    /** Starts a worker and opens its WatchWorkspace stream. */
    async start(): Promise<void> {
        this.worker = await startWorker(this.opts);
        this.run = new AbortController();
        this.watch(this.run.signal);
    }

    /** Ends the current worker, freeing its memory, and starts a fresh one. */
    async restart(): Promise<void> {
        this.stop();
        await this.start();
    }

    /**
     * Starts or stops watching the worker for stalls. Pages watch only while
     * traffic runs, since loading a large design can also keep it busy.
     */
    watchForStalls(on: boolean): void {
        if (on) this.watchdog.start();
        else this.watchdog.stop();
    }

    /** Ends the worker, rejecting the requests and the stream still open on it. Stops watching too. */
    stop(): void {
        this.watchdog.stop();
        this.run?.abort();
        this.run = null;
        this.worker?.terminate();
        this.worker = null;
    }

    /** Adds files to a mount of the current worker. */
    addFiles(mount: string, files: Files): Promise<void> {
        return addFiles(this.current(), mount, files);
    }

    /** The current worker's wasm memory and Go heap. */
    stats(gc = false): Promise<WorkerStats> {
        return workerStats(this.current(), { gc });
    }

    private current(): Worker {
        if (!this.worker) throw new Error('the simulation worker is not running');
        return this.worker;
    }

    private watch(run: AbortSignal): void {
        void (async () => {
            try {
                for await (const event of this.client.watchWorkspace({ workspaceId: this.workspaceId })) {
                    this.onEvent(event);
                }
            } catch (err) {
                if (!run.aborted) this.onStreamError(err);
            }
        })();
    }
}
