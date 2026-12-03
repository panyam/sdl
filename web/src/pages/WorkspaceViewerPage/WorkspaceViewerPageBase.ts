import { BasePage, LCMComponent } from '@panyam/tsappkit';
import { WorkspaceConfig } from '../../boot';
import { createClient, type Client } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { addFiles, startWorker, workerFetch } from '@panyam/tsappkit/wasmhost';
import { WorkspacePresenter } from '../../../gen/sdl/v1/services/presenter_pb';
import type { WorkspaceEvent } from '../../../gen/sdl/v1/models/presenter_pb';
import type { SystemDiagram, Generator, Metric } from '../../../gen/sdl/v1/models/models_pb';

/** The presenter's Connect client, answered by the simulation's Web Worker (#53). */
export type PresenterClient = Client<typeof WorkspacePresenter>;

/** The worker's files: goapplib's worker script, Go's loader, and sdl's wasm build. */
export const WORKER_ASSETS = { worker: '/wasmhost/worker.js', exec: '/wasm_exec.js', wasm: '/wasm/sdl.wasm', ns: 'sdl' };

/** The wasmhost mount that holds design sources, read by the presenter as /designs/<file>. */
export const DESIGNS_MOUNT = 'designs';

/**
 * Panel type identifiers for the workspace dashboard
 */
export type PanelId = 'diagram' | 'editor' | 'console' | 'generators' | 'metrics' | 'flow-rates';

/**
 * Abstract base class for Workspace Viewer Page implementations.
 *
 * This class contains all the core workspace/SDL logic (WASM, presenter, panels, events)
 * but delegates layout-specific concerns to child classes.
 *
 * The simulation runs in a goapplib wasmhost Web Worker. The page calls the
 * presenter over Connect and applies the updates it streams back from
 * WatchWorkspace (#53).
 */
export abstract class WorkspaceViewerPageBase extends BasePage implements LCMComponent {
    // =========================================================================
    // Protected Fields - Available to child classes
    // =========================================================================
    protected worker: Worker;
    protected workspacePresenterClient: PresenterClient;
    private watchAbort = new AbortController();
    protected readonly: boolean = false;
    protected currentWorkspaceId: string | null;

    /** The workspace island's config from the page spec (#86). */
    protected readonly config: WorkspaceConfig;

    constructor(componentId: string, config: WorkspaceConfig) {
        super(componentId);
        this.config = config;
    }

    // Current state
    protected currentDiagram: SystemDiagram | null = null;
    protected currentGenerators: Generator[] = [];
    protected currentMetrics: Metric[] = [];
    protected flowRates: Record<string, number> = {};

    // =========================================================================
    // Abstract Methods - Must be implemented by child classes
    // =========================================================================

    /**
     * Initialize the layout system (DockView, CSS Grid, etc.)
     * Called during performLocalInit before components are created
     */
    protected abstract initializeLayout(): Promise<void>;

    /**
     * Create all panel instances and attach them to the DOM.
     * @returns Array of LCMComponent panels for lifecycle management
     */
    protected abstract createPanels(): LCMComponent[];

    /**
     * Get the container element where the diagram should render.
     */
    protected abstract getDiagramContainer(): HTMLElement;

    /**
     * Get the container element where the code editor should render.
     */
    protected abstract getEditorContainer(): HTMLElement;

    /**
     * Show/focus a specific panel
     */
    protected abstract showPanel(panelId: PanelId): void;

    /**
     * Update the diagram display with new data
     */
    protected abstract renderDiagram(diagram: SystemDiagram): void;

    /**
     * Update the generators panel with new data
     */
    protected abstract renderGenerators(generators: Generator[]): void;

    /**
     * Update the metrics panel with new data
     */
    protected abstract renderMetrics(metrics: Metric[]): void;

    /**
     * Update the flow rates display
     */
    protected abstract renderFlowRates(rates: Record<string, number>): void;

    /**
     * Highlight components in the diagram
     */
    protected abstract highlightDiagramComponents(componentIds: string[]): void;

    /**
     * Clear highlights from the diagram
     */
    protected abstract clearDiagramHighlights(): void;

    /**
     * Log a message to the console panel
     */
    protected abstract logToConsole(level: string, message: string): void;

    /**
     * Clear the console panel
     */
    protected abstract clearConsolePanel(): void;

    // =========================================================================
    // LCMComponent Interface Implementation
    // =========================================================================

    /**
     * Phase 1: Initialize DOM and discover child components
     */
    async performLocalInit(): Promise<LCMComponent[]> {
        this.currentWorkspaceId = this.config.workspaceId;
        this.readonly = this.config.readonly;

        console.log(`[WorkspaceViewerPage] Initializing: ${this.currentWorkspaceId} (readonly: ${this.readonly})`);

        // Initialize layout system (DockView/Grid)
        await this.initializeLayout();

        // Create panels (implementation-specific)
        const panels = this.createPanels();

        // Kick off WASM loading
        await this.loadWASM();

        // Return child components for lifecycle management
        return panels.filter(c => c != null);
    }

    /**
     * Phase 2: Inject dependencies
     */
    setupDependencies(): void {
        // Child classes can override to inject dependencies into panels
    }

    /**
     * Phase 3: Activate component when all dependencies are ready
     */
    async activate(): Promise<void> {
        this.bindWorkspaceEvents();

        void this.watchWorkspace();

        // Initialize the presenter
        await this.initializePresenter();

        console.log('[WorkspaceViewerPage] Activated and ready');
    }

    // =========================================================================
    // Protected Helper Methods
    // =========================================================================

    /**
     * Start the simulation's worker and the presenter client that talks to it.
     */
    protected async loadWASM(): Promise<void> {
        this.worker = await startWorker(WORKER_ASSETS);
        this.workspacePresenterClient = createClient(WorkspacePresenter, createConnectTransport({
            baseUrl: location.origin,
            fetch: workerFetch(this.worker),
        }));
        console.log('[WorkspaceViewerPage] Simulation worker started');
    }

    /**
     * Apply the presenter's updates as the worker streams them, until the page goes away.
     */
    private async watchWorkspace(): Promise<void> {
        try {
            const events = this.workspacePresenterClient.watchWorkspace(
                { workspaceId: this.currentWorkspaceId || '' },
                { signal: this.watchAbort.signal },
            );
            for await (const event of events) {
                this.applyEvent(event);
            }
        } catch (err) {
            if (!this.watchAbort.signal.aborted) {
                console.error('[WorkspaceViewerPage] Workspace updates stopped:', err);
                this.logToConsole('error', `Workspace updates stopped: ${err}`);
            }
        }
    }

    /** Applies one streamed update to the page. */
    protected applyEvent(event: WorkspaceEvent): void {
        const e = event.event;
        switch (e.case) {
            case 'systemChanged': return this.onSystemChanged(e.value.systemName);
            case 'availableSystemsChanged': return console.log('[WorkspaceViewerPage] available systems:', e.value.systemNames);
            case 'updateDiagram': return this.updateDiagram(e.value.diagram);
            case 'updateGenerator': return this.updateGenerator(e.value.name, e.value.generator);
            case 'removeGenerator': return this.removeGenerator(e.value.name);
            case 'updateMetric': return this.updateMetric(e.value.name, e.value.metric);
            case 'removeMetric': return this.removeMetric(e.value.name);
            case 'updateFlowRates': return this.updateFlowRates(e.value.rates);
            case 'logMessage': return this.logToConsole(e.value.level || 'info', e.value.message);
        }
    }

    /**
     * Push a design's source into the worker, which reads it as /designs/<file>.
     * Files go in before the presenter is asked to load them (#53).
     */
    protected async putDesign(file: string, content: string): Promise<string> {
        await addFiles(this.worker, DESIGNS_MOUNT, { [file]: new TextEncoder().encode(content) });
        return `/${DESIGNS_MOUNT}/${file}`;
    }

    /**
     * Initialize presenter with workspace data
     */
    protected async initializePresenter(): Promise<void> {
        const response = await this.workspacePresenterClient.initialize({
            workspaceId: this.currentWorkspaceId || 'default',
        });

        if (!response.success) {
            throw new Error(`Presenter initialization failed: ${response.error}`);
        }

        console.log('[WorkspaceViewerPage] Presenter initialized:', response);
    }

    /**
     * Bind DOM events
     */
    protected bindWorkspaceEvents(): void {
        // File save shortcut (Ctrl+S / Cmd+S)
        document.addEventListener('keydown', (e) => {
            if ((e.ctrlKey || e.metaKey) && e.key === 's') {
                e.preventDefault();
                this.handleSave();
            }
        });

        // Evaluate flows button
        const evalFlowsBtn = document.getElementById('evaluate-flows-btn');
        if (evalFlowsBtn) {
            evalFlowsBtn.addEventListener('click', () => {
                this.workspacePresenterClient.evaluateFlows({
                    workspaceId: this.currentWorkspaceId || '',
                    strategy: 'runtime',
                });
            });
        }
    }

    /**
     * Handle file save
     */
    protected async handleSave(): Promise<void> {
        console.log('[WorkspaceViewerPage] Save requested');
    }

    /**
     * Notify presenter that a file was selected
     */
    protected async onFileSelected(filePath: string): Promise<void> {
        await this.workspacePresenterClient.fileSelected({
            workspaceId: this.currentWorkspaceId || '',
            filePath,
        });
    }

    /**
     * Notify presenter that a file was saved
     */
    protected async onFileSaved(file: string, content: string): Promise<void> {
        await this.workspacePresenterClient.fileSaved({
            workspaceId: this.currentWorkspaceId || '',
            filePath: await this.putDesign(file, content),
            content,
        });
    }

    /**
     * Notify presenter that a diagram component was clicked
     */
    protected async onDiagramComponentClicked(componentName: string, methodName?: string): Promise<void> {
        await this.workspacePresenterClient.diagramComponentClicked({
            workspaceId: this.currentWorkspaceId || '',
            componentName,
            methodName: methodName || '',
        });
    }

    // =========================================================================
    // Streamed updates from the presenter (see applyEvent)
    // =========================================================================

    protected onSystemChanged(systemName: string): void {
        console.log('[WorkspaceViewerPage] onSystemChanged:', systemName);
        // The new system's generators and metrics are pushed right after this.
        this.currentGenerators = [];
        this.currentMetrics = [];
        this.renderGenerators(this.currentGenerators);
        this.renderMetrics(this.currentMetrics);
    }

    protected updateDiagram(diagram: SystemDiagram | undefined): void {
        if (diagram) {
            this.currentDiagram = diagram;
            this.renderDiagram(diagram);
        }
    }

    protected updateGenerator(name: string, generator: Generator | undefined): void {
        if (!generator) return;
        const idx = this.currentGenerators.findIndex(g => g.name === name);
        if (idx >= 0) {
            this.currentGenerators[idx] = generator;
        } else {
            this.currentGenerators.push(generator);
        }
        this.renderGenerators(this.currentGenerators);
    }

    protected removeGenerator(name: string): void {
        this.currentGenerators = this.currentGenerators.filter(g => g.name !== name);
        this.renderGenerators(this.currentGenerators);
    }

    protected updateMetric(name: string, metric: Metric | undefined): void {
        if (!metric) return;
        const idx = this.currentMetrics.findIndex(m => m.name === name);
        if (idx >= 0) {
            this.currentMetrics[idx] = metric;
        } else {
            this.currentMetrics.push(metric);
        }
        this.renderMetrics(this.currentMetrics);
    }

    protected removeMetric(name: string): void {
        this.currentMetrics = this.currentMetrics.filter(m => m.name !== name);
        this.renderMetrics(this.currentMetrics);
    }

    protected updateFlowRates(rates: Record<string, number>): void {
        this.flowRates = rates;
        this.renderFlowRates(this.flowRates);
    }
}
