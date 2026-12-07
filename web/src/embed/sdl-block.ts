import type { WorkspaceEvent } from '../../gen/sdl/v1/models/presenter_pb';
import type { Generator, Metric } from '../../gen/sdl/v1/models/models_pb';
import { SimulationWorker, type PresenterClient, type WorkerAssets } from '../pages/WorkspaceViewerPage/SimulationWorker';
import { SystemDiagramView } from '../components/system-diagram';
import { GeneratorsPanel } from '../components/generators-panel';
import { MetricsPanel } from '../components/metrics-panel';
import { createChartJsMetricChart } from '../components/metric-chart';
import { StallBanner } from '../components/stall-banner';
import type { BlockConfig } from './config';

const DESIGNS_MOUNT = 'designs';

/**
 * One live simulation inside an `<sdl>` element (#133).
 *
 * Each block runs its own worker, since a worker runs one system at a time.
 * The worker starts when the block first scrolls into view, and metrics poll
 * only while it shows. A block has no editor, console or dock: it loads one
 * design, runs one system, and shows the panels its `show` attribute names.
 */
export class SdlBlock {
    readonly root: HTMLElement;
    private status: HTMLElement;
    private placeholder: HTMLElement;
    private stallBanner: StallBanner;
    private source = '';
    private body: HTMLElement;
    private diagram: SystemDiagramView | null = null;
    private generatorsPanel: GeneratorsPanel | null = null;
    private metricsPanel: MetricsPanel | null = null;
    private generators = new Map<string, Generator>();
    private metrics = new Map<string, Metric>();
    private simulation: SimulationWorker | null = null;
    private started = false;
    // Bumped by each start and restart, so a run that a restart replaced drops its errors.
    private run = 0;
    private visible = false;

    constructor(
        private el: HTMLElement,
        private config: BlockConfig,
        private assets: () => WorkerAssets,
    ) {
        this.root = div('sdl-block border border-gray-200 dark:border-gray-700 rounded-lg overflow-hidden bg-white dark:bg-gray-900 text-gray-900 dark:text-gray-100 text-sm');
        this.placeholder = this.buildPlaceholder();
        this.body = div('sdl-block-body');
        this.body.hidden = true;
        this.status = div('sdl-block-status px-3 py-1 text-xs text-gray-500');
        this.buildPanels();
        this.stallBanner = new StallBanner(() => this.restart());
        this.root.append(this.stallBanner.el, this.placeholder, this.body, this.status);
        if (config.caption) {
            this.root.append(div('sdl-block-caption px-3 py-2 border-t border-gray-200 dark:border-gray-700 text-gray-600 dark:text-gray-300', config.caption));
        }
        el.replaceChildren(this.root);
        el.dataset.state = 'waiting';

        new IntersectionObserver((entries) => {
            this.visible = entries.some(e => e.isIntersecting);
            if (this.visible && !this.started) void this.start();
            this.metricsPanel?.setActive(this.visible && this.started);
        }).observe(el);
    }

    /** The presenter client of the block's worker, once it runs. */
    get client(): PresenterClient | null {
        return this.simulation?.client ?? null;
    }

    private async start(): Promise<void> {
        this.started = true;
        this.setState('loading', 'Loading simulation…');
        const run = ++this.run;
        try {
            this.source = this.config.src ? await fetchText(this.config.src) : this.config.inline;
            if (this.config.show.has('source')) this.showSource(this.source);

            this.simulation = new SimulationWorker(this.assets(), 'embed', (e) => this.apply(e), (err) => this.fail(err),
                (stalled) => this.showStall(stalled));
            await this.simulation.start();
            await this.load(this.config.autostart);

            this.metricsPanel?.setActive(this.visible);
            this.setState('running', '');
        } catch (err) {
            if (run === this.run) this.fail(err);
        }
    }

    /** Loads the design and its system into the current worker. */
    private async load(startGenerators: boolean): Promise<void> {
        const sim = this.simulation!;
        const c = sim.client;
        await c.initialize({ workspaceId: 'embed' });
        const file = designFileName(this.config.src);
        await sim.addFiles(DESIGNS_MOUNT, { [file]: new TextEncoder().encode(this.source) });
        await c.fileSelected({ workspaceId: 'embed', filePath: `/${DESIGNS_MOUNT}/${file}` });
        if (this.config.system) await c.useSystem({ workspaceId: 'embed', systemName: this.config.system });
        if (startGenerators) {
            sim.watchForStalls(true);
            await c.startAllGenerators({ workspaceId: 'embed' });
        }
    }

    /**
     * Replaces a worker that stopped answering and loads the design again with
     * every generator stopped, keeping the rates the reader set (#226).
     */
    private async restart(): Promise<void> {
        const sim = this.simulation;
        if (!sim) return;
        const rates = [...this.generators.values()];
        const run = ++this.run;
        this.setState('loading', 'Restarting simulation…');
        try {
            await sim.restart();
            await this.load(false);
            for (const g of rates) {
                await sim.client.updateGenerator({ workspaceId: 'embed', generator: { ...g, enabled: false }, applyFlows: false });
            }
            this.metricsPanel?.setActive(this.visible);
            this.setState('running', '');
        } catch (err) {
            if (run === this.run) this.fail(err);
        }
    }

    private showStall(stalled: boolean): void {
        this.stallBanner.show(stalled);
        if (stalled) this.el.dataset.state = 'stalled';
        else if (this.el.dataset.state === 'stalled') this.el.dataset.state = 'running';
    }

    private apply(event: WorkspaceEvent): void {
        const e = event.event;
        switch (e.case) {
            case 'systemChanged':
                this.generators.clear();
                this.metrics.clear();
                this.renderGenerators();
                this.metricsPanel?.setMetrics([]);
                return;
            case 'updateDiagram':
                if (e.value.diagram) {
                    this.reveal();
                    void this.diagram?.render(e.value.diagram);
                }
                return;
            case 'updateGenerator':
                if (e.value.generator) this.generators.set(e.value.name, e.value.generator);
                return this.renderGenerators();
            case 'removeGenerator':
                this.generators.delete(e.value.name);
                return this.renderGenerators();
            case 'updateMetric':
                if (e.value.metric) this.metrics.set(e.value.name, e.value.metric);
                this.metricsPanel?.setMetrics([...this.metrics.values()]);
                return;
            case 'removeMetric':
                this.metrics.delete(e.value.name);
                this.metricsPanel?.setMetrics([...this.metrics.values()]);
                return;
            case 'logMessage':
                if (e.value.level === 'error') this.status.textContent = e.value.message;
                return;
        }
    }

    private buildPlaceholder(): HTMLElement {
        const box = div('sdl-block-placeholder relative flex items-center justify-center min-h-[12rem] bg-gray-50 dark:bg-gray-800');
        if (this.config.placeholder) {
            const img = document.createElement('img');
            img.src = this.config.placeholder;
            img.alt = this.config.caption || 'System diagram';
            img.className = 'block max-w-full max-h-96';
            box.append(img);
        }
        return box;
    }

    private buildPanels(): void {
        const show = this.config.show;
        if (show.has('diagram')) {
            const host = div('sdl-block-diagram overflow-auto max-h-96 p-2 bg-gray-50 dark:bg-gray-800');
            this.diagram = new SystemDiagramView(host);
            this.body.append(host);
        }
        if (show.has('metrics')) {
            const host = div('sdl-block-metrics');
            this.metricsPanel = new MetricsPanel(host, async (name, after) => {
                const c = this.client;
                if (!c) return [];
                return (await c.getMetricPoints({ workspaceId: 'embed', metricName: name, after, limit: 0 })).points;
            }, createChartJsMetricChart);
            this.body.append(host);
        }
        if (show.has('controls')) {
            const host = div('sdl-block-controls border-t border-gray-200 dark:border-gray-700');
            this.generatorsPanel = new GeneratorsPanel(host, {
                startAll: () => this.startTraffic(c => c.startAllGenerators({ workspaceId: 'embed' })),
                stopAll: () => this.call(c => c.stopAllGenerators({ workspaceId: 'embed' })),
                start: (name) => this.startTraffic(c => c.startGenerator({ workspaceId: 'embed', generatorName: name })),
                stop: (name) => this.call(c => c.stopGenerator({ workspaceId: 'embed', generatorName: name })),
                setRate: (name, rate) => {
                    const g = this.generators.get(name);
                    return g && this.call(c => c.updateGenerator({ workspaceId: 'embed', generator: { ...g, rate }, applyFlows: true }));
                },
            });
            this.body.append(host);
        }
        if (show.has('source')) {
            this.body.append(div('sdl-block-source border-t border-gray-200 dark:border-gray-700'));
        }
    }

    private showSource(source: string): void {
        const pre = document.createElement('pre');
        pre.className = 'm-0 p-3 overflow-auto max-h-96 font-mono text-xs bg-gray-50 dark:bg-gray-800';
        pre.textContent = source;
        this.body.querySelector('.sdl-block-source')?.replaceChildren(pre);
    }

    private renderGenerators(): void {
        const generators = [...this.generators.values()];
        this.generatorsPanel?.render(generators);
        this.simulation?.watchForStalls(generators.some(g => g.enabled));
    }

    private startTraffic(fn: (c: PresenterClient) => Promise<unknown>): Promise<void> {
        this.simulation?.watchForStalls(true);
        return this.call(fn);
    }

    private reveal(): void {
        this.placeholder.hidden = true;
        this.body.hidden = false;
    }

    private async call(fn: (c: PresenterClient) => Promise<unknown>): Promise<void> {
        const c = this.client;
        if (!c) return;
        try {
            await fn(c);
        } catch (err) {
            this.status.textContent = `${err}`;
        }
    }

    private fail(err: unknown): void {
        console.error('[sdl] simulation failed:', err);
        this.setState('failed', `Simulation failed: ${err}`);
    }

    private setState(state: string, message: string): void {
        this.el.dataset.state = state;
        this.status.textContent = message;
    }
}

/** The design's file name in the worker, taken from its URL so error messages name it. */
function designFileName(src: string | null): string {
    const name = src ? new URL(src).pathname.split('/').pop() : '';
    return name && name.endsWith('.sdl') ? name : 'inline.sdl';
}

async function fetchText(url: string): Promise<string> {
    const resp = await fetch(url);
    if (!resp.ok) throw new Error(`fetching ${url}: ${resp.status} ${resp.statusText}`);
    return resp.text();
}

function div(className: string, text?: string): HTMLElement {
    const el = document.createElement('div');
    el.className = className;
    if (text !== undefined) el.textContent = text;
    return el;
}
