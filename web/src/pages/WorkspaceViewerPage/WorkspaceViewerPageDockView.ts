import { LCMComponent } from '@panyam/tsappkit';
import { createDock, Dock, PanelDef } from '@panyam/tsappkit-dock';
import { Graphviz } from "@hpcc-js/wasm-graphviz";
import { WorkspaceViewerPageBase, PanelId } from './WorkspaceViewerPageBase';
import { WorkspacePresenterClient } from '../../../gen/wasmjs/sdl/v1/services/workspacePresenterClient';
import { SystemDiagram, Generator, Metric } from '../../../gen/wasmjs/sdl/v1/models/interfaces';
import { TabbedEditor } from '../../components/tabbed-editor';
import { ConsolePanel } from '../../components/console-panel';
import { DesignSelector } from '../../components/design-selector';
import { GeneratorsPanel } from '../../components/generators-panel';
import { MetricsPanel } from '../../components/metrics-panel';
import { createChartJsMetricChart } from '../../components/metric-chart';

// The workspace's panels, in Panels-menu order (#85).
const PANELS: PanelDef[] = [
    { id: 'editor', title: 'Editor' },
    { id: 'diagram', title: 'System Diagram' },
    { id: 'console', title: 'Console' },
    { id: 'generators', title: 'Generators' },
    { id: 'metrics', title: 'Metrics' },
    { id: 'flow-rates', title: 'Flow Rates' },
];

// The arrangement before anything is saved: editor and diagram side by side, and below the
// editor the console tabs, with the metrics charts to their right so they show beside the
// generator controls (#90).
const DEFAULT_LAYOUT = [
    { id: 'editor', title: 'Editor' },
    { id: 'diagram', title: 'System Diagram', position: { direction: 'right' as const, referencePanel: 'editor' } },
    { id: 'console', title: 'Console', position: { direction: 'below' as const, referencePanel: 'editor' } },
    { id: 'generators', title: 'Generators', position: { direction: 'within' as const, referencePanel: 'console' } },
    { id: 'metrics', title: 'Metrics', position: { direction: 'right' as const, referencePanel: 'console' } },
    { id: 'flow-rates', title: 'Flow Rates', position: { direction: 'within' as const, referencePanel: 'console' } },
];

/** The saved dock layout's localStorage key. */
export const DOCK_LAYOUT_KEY = 'sdl.workspace.dock';

/**
 * DockView-based implementation of WorkspaceViewerPage
 *
 * The panels live in a tsappkit-dock dock, which saves the layout across reloads, offers a
 * Panels menu, and follows the document theme.
 */
export class WorkspaceViewerPageDockView extends WorkspaceViewerPageBase {
    private dock: Dock | null = null;
    private panelHosts = new Map<string, HTMLElement>();
    private metricsVisibility: { dispose(): void } | null = null;
    private graphviz: any = null;

    // Panel components
    private tabbedEditor: TabbedEditor | null = null;
    private consolePanel: ConsolePanel | null = null;
    private designSelector: DesignSelector | null = null;
    private generatorsPanel: GeneratorsPanel | null = null;
    private metricsPanel: MetricsPanel | null = null;

    // Panel containers
    private diagramContainer: HTMLElement | null = null;
    private editorContainer: HTMLElement | null = null;
    private flowRatesContainer: HTMLElement | null = null;

    // =========================================================================
    // Abstract Method Implementations
    // =========================================================================

    protected async initializeLayout(): Promise<void> {
        const appElement = document.getElementById('app');
        if (!appElement) {
            throw new Error('App container not found');
        }

        // Initialize Graphviz for diagram rendering
        try {
            this.graphviz = await Graphviz.load();
            console.log('[WorkspaceViewerPageDockView] Graphviz loaded');
        } catch (error) {
            console.error('[WorkspaceViewerPageDockView] Failed to load Graphviz:', error);
        }

        // Create workspace toolbar with design selector
        const toolbar = document.createElement('div');
        toolbar.className = 'flex items-center gap-3 px-4 py-2 bg-gray-100 dark:bg-gray-800 border-b border-gray-200 dark:border-gray-700';
        toolbar.id = 'workspace-toolbar';

        this.designSelector = new DesignSelector(toolbar, (systemName) => {
            this.onDesignSelected(systemName);
        });

        appElement.appendChild(toolbar);

        // The dock fills the rest of #app below the toolbar.
        const dockviewContainer = document.createElement('div');
        dockviewContainer.id = 'dockview-container';
        dockviewContainer.style.cssText = 'flex: 1 1 0%; min-height: 0; min-width: 0; overflow: hidden;';
        appElement.appendChild(dockviewContainer);

        this.dock = createDock({
            container: dockviewContainer,
            panels: PANELS,
            defaultLayout: DEFAULT_LAYOUT,
            hostFor: (id) => this.panelHost(id),
            storage: window.localStorage,
            key: DOCK_LAYOUT_KEY,
            moved: (id) => { if (id === 'metrics') this.watchMetrics(); },
            drawerChanged: (_edge, open, active) => {
                if (active === 'metrics') this.metricsPanel?.setActive(open);
            },
        });
        // The Panels menu's list drops down from a wrapper, below the toolbar.
        const panelsHost = document.createElement('div');
        panelsHost.className = 'dock-panels-host';
        toolbar.appendChild(panelsHost);
        this.dock.panelsMenu(panelsHost);
        this.buildPanels();
        this.watchMetrics();
    }

    protected createPanels(): LCMComponent[] {
        const panels: LCMComponent[] = [];

        // Panels are created lazily by DockView when added
        // We'll initialize them in createDockviewComponent

        return panels;
    }

    protected getDiagramContainer(): HTMLElement {
        if (!this.diagramContainer) {
            this.diagramContainer = document.createElement('div');
            this.diagramContainer.className = 'diagram-container h-full w-full overflow-auto bg-gray-100 dark:bg-gray-800';
        }
        return this.diagramContainer;
    }

    protected getEditorContainer(): HTMLElement {
        if (!this.editorContainer) {
            this.editorContainer = document.createElement('div');
            this.editorContainer.className = 'editor-container h-full w-full';
        }
        return this.editorContainer;
    }

    protected showPanel(panelId: PanelId): void {
        this.dock?.show(panelId);
    }

    protected renderDiagram(diagram: SystemDiagram): void {
        if (!this.graphviz || !this.diagramContainer) return;

        try {
            // Convert diagram to DOT format
            const dot = this.diagramToDot(diagram);

            // Render with Graphviz
            const svg = this.graphviz.dot(dot, 'svg');
            this.diagramContainer.innerHTML = svg;

            // Add click handlers to nodes
            this.attachDiagramClickHandlers();
        } catch (error) {
            console.error('[WorkspaceViewerPageDockView] Failed to render diagram:', error);
            this.diagramContainer.innerHTML = `<div class="p-4 text-red-500">Failed to render diagram: ${error}</div>`;
        }
    }

    protected renderGenerators(generators: Generator[]): void {
        this.generatorsPanel?.render(generators);
    }

    protected renderMetrics(metrics: Metric[]): void {
        this.metricsPanel?.setMetrics(metrics);
    }

    protected renderFlowRates(rates: Record<string, number>): void {
        if (!this.flowRatesContainer) return;

        const entries = Object.entries(rates);
        const html = entries.length === 0
            ? '<div class="p-4 text-gray-500">No flow rates calculated</div>'
            : entries.map(([component, rate]) => `
                <div class="flow-rate-item p-2 border-b border-gray-200 dark:border-gray-700 flex justify-between">
                    <span>${component}</span>
                    <span class="font-mono">${rate.toFixed(2)} req/s</span>
                </div>
            `).join('');

        this.flowRatesContainer.innerHTML = html;
    }

    protected highlightDiagramComponents(componentIds: string[]): void {
        if (!this.diagramContainer) return;

        // Clear existing highlights
        this.clearDiagramHighlights();

        // Highlight specified components
        componentIds.forEach(id => {
            const node = this.diagramContainer!.querySelector(`#${CSS.escape(id)}`);
            if (node) {
                node.classList.add('highlighted');
                // Add visual highlight style
                const ellipse = node.querySelector('ellipse, polygon');
                if (ellipse) {
                    (ellipse as SVGElement).style.stroke = '#3b82f6';
                    (ellipse as SVGElement).style.strokeWidth = '3';
                }
            }
        });
    }

    protected clearDiagramHighlights(): void {
        if (!this.diagramContainer) return;

        const highlighted = this.diagramContainer.querySelectorAll('.highlighted');
        highlighted.forEach(node => {
            node.classList.remove('highlighted');
            const ellipse = node.querySelector('ellipse, polygon');
            if (ellipse) {
                (ellipse as SVGElement).style.stroke = '';
                (ellipse as SVGElement).style.strokeWidth = '';
            }
        });
    }

    protected logToConsole(level: string, message: string): void {
        if (!this.consolePanel) return;

        switch (level.toLowerCase()) {
            case 'error':
                this.consolePanel.error(message);
                break;
            case 'warn':
            case 'warning':
                this.consolePanel.warning(message);
                break;
            case 'success':
                this.consolePanel.success(message);
                break;
            default:
                this.consolePanel.log(message);
        }
    }

    protected clearConsolePanel(): void {
        if (this.consolePanel) {
            this.consolePanel.clear();
        }
    }

    // =========================================================================
    // Design Selector
    // =========================================================================

    /** Override activate to load embedded SDL designs and populate selector */
    async activate(): Promise<void> {
        await super.activate();

        // Discover embedded SDL designs from hidden textareas.
        // The WASM runtime's ScriptTagFS (mounted at /designs/) reads these
        // directly from the DOM — no manual filesystem writes needed.
        const sdlScripts = document.querySelectorAll('textarea.sdl-design-source');
        const loadedDesigns: string[] = [];

        for (const script of sdlScripts) {
            const designName = (script as HTMLElement).dataset.design || '';
            if (!designName) continue;

            // Tell presenter to load via /designs/ mount → ScriptTagFS reads the DOM
            try {
                await this.workspacePresenterClient.fileSelected({
                    workspaceId: this.currentWorkspaceId || 'default',
                    filePath: `/designs/${designName}.sdl`,
                });
                loadedDesigns.push(designName);
                console.log(`[WorkspaceViewerPageDockView] Loaded design: ${designName}`);
            } catch (err) {
                console.warn(`[WorkspaceViewerPageDockView] Failed to load ${designName}:`, err);
            }
        }

        // Populate design selector and auto-select first
        if (this.designSelector && loadedDesigns.length > 0) {
            this.designSelector.setDesigns(loadedDesigns);
            await this.onDesignSelected(loadedDesigns[0]);
        }
    }

    /** Called when user selects a different design from the dropdown */
    private async onDesignSelected(systemName: string): Promise<void> {
        console.log(`[WorkspaceViewerPageDockView] Switching to design: ${systemName}`);

        // Open the SDL source in the editor
        const textarea = document.querySelector(`textarea.sdl-design-source[data-design="${systemName}"]`) as HTMLTextAreaElement;
        if (textarea && this.tabbedEditor) {
            const content = textarea.value || '';
            const filePath = `${systemName}.sdl`;
            await this.tabbedEditor.openFile(filePath, content, this.readonly, 'designs', systemName);
        }

        // Tell presenter to switch system — pushes diagram + generator updates
        try {
            await this.workspacePresenterClient.useSystem({
                workspaceId: this.currentWorkspaceId || 'default',
                systemName: systemName,
            });
        } catch (err) {
            console.error(`[WorkspaceViewerPageDockView] Failed to switch design:`, err);
        }
    }

    // =========================================================================
    // Generator Controls
    // =========================================================================

    private workspaceId(): string {
        return this.currentWorkspaceId || 'default';
    }

    private async callPresenter(what: string, call: (client: WorkspacePresenterClient) => unknown): Promise<void> {
        try {
            await call(this.workspacePresenterClient);
        } catch (err) {
            this.logToConsole('error', `Failed to ${what}: ${err}`);
        }
    }

    private setGeneratorRate(name: string, rate: number): Promise<void> {
        const current = this.currentGenerators.find(g => g.name === name);
        if (!current) return Promise.resolve();
        return this.callPresenter(`set the rate of ${name}`, c => c.updateGenerator({
            workspaceId: this.workspaceId(),
            generator: { ...current, rate },
            applyFlows: true,
        }));
    }

    // =========================================================================
    // DockView Helpers
    // =========================================================================

    /** The element a panel shows. Each panel keeps one element, so its content survives moves and closes. */
    private panelHost(id: string): HTMLElement {
        let host = this.panelHosts.get(id);
        if (!host) {
            host = document.createElement('div');
            host.className = 'h-full w-full overflow-auto bg-white dark:bg-gray-900 text-gray-900 dark:text-gray-100';
            this.panelHosts.set(id, host);
        }
        return host;
    }

    /** Builds each panel's content into its host, once the dock (and its api) exists. */
    private buildPanels(): void {
        const editor = this.panelHost('editor');
        this.editorContainer = editor;
        this.tabbedEditor = new TabbedEditor(editor, this.dock!.api);

        this.diagramContainer = this.panelHost('diagram');
        this.diagramContainer.innerHTML = '<div class="p-4 text-gray-500">Load an SDL file to see the system diagram</div>';

        this.consolePanel = new ConsolePanel(this.panelHost('console'));

        this.generatorsPanel = new GeneratorsPanel(this.panelHost('generators'), {
            startAll: () => this.callPresenter('start all generators', c => c.startAllGenerators({ workspaceId: this.workspaceId() })),
            stopAll: () => this.callPresenter('stop all generators', c => c.stopAllGenerators({ workspaceId: this.workspaceId() })),
            start: (name) => this.callPresenter(`start ${name}`, c => c.startGenerator({ workspaceId: this.workspaceId(), generatorName: name })),
            stop: (name) => this.callPresenter(`stop ${name}`, c => c.stopGenerator({ workspaceId: this.workspaceId(), generatorName: name })),
            setRate: (name, rate) => this.setGeneratorRate(name, rate),
        });
        this.generatorsPanel.render(this.currentGenerators);

        this.metricsPanel = new MetricsPanel(
            this.panelHost('metrics'),
            (name, after) => this.workspacePresenterClient.getMetricPoints({
                workspaceId: this.workspaceId(), metricName: name, after, limit: 0,
            }).points || [],
            createChartJsMetricChart,
        );
        this.metricsPanel.setMetrics(this.currentMetrics);

        this.flowRatesContainer = this.panelHost('flow-rates');
        this.flowRatesContainer.innerHTML = '<div class="p-4 text-gray-500">No flow rates calculated</div>';
    }

    /** Polls metrics only while their panel shows: dockview reports it in the grid or a float, drawerChanged in a drawer. */
    private watchMetrics(): void {
        this.metricsVisibility?.dispose();
        this.metricsVisibility = null;
        const panel = this.dock?.api.getPanel('metrics');
        if (!panel) {
            this.metricsPanel?.setActive(false);
            return;
        }
        this.metricsVisibility = panel.api.onDidVisibilityChange((e) => this.metricsPanel?.setActive(e.isVisible));
        this.metricsPanel?.setActive(panel.api.isVisible);
    }

    // =========================================================================
    // Diagram Helpers
    // =========================================================================

    private diagramToDot(diagram: SystemDiagram): string {
        const lines: string[] = ['digraph G {'];
        lines.push('  rankdir=TB;');
        lines.push('  node [shape=box, style=filled, fillcolor="#e5e7eb"];');
        lines.push('  edge [color="#6b7280"];');

        // Add nodes
        if (diagram.nodes) {
            for (const node of diagram.nodes) {
                const label = node.name || node.id || 'Unknown';
                const color = node.type === 'service' ? '#dbeafe' : '#e5e7eb';
                lines.push(`  "${node.id}" [label="${label}", fillcolor="${color}"];`);
            }
        }

        // Add edges
        if (diagram.edges) {
            for (const edge of diagram.edges) {
                const label = edge.label ? ` [label="${edge.label}"]` : '';
                lines.push(`  "${edge.fromId}" -> "${edge.toId}"${label};`);
            }
        }

        lines.push('}');
        return lines.join('\n');
    }

    private attachDiagramClickHandlers(): void {
        if (!this.diagramContainer) return;

        const nodes = this.diagramContainer.querySelectorAll('.node');
        nodes.forEach(node => {
            node.addEventListener('click', () => {
                const nodeId = node.id;
                if (nodeId) {
                    this.onDiagramComponentClicked(nodeId);
                }
            });

            // Add hover effect
            node.addEventListener('mouseenter', () => {
                node.classList.add('hover');
            });
            node.addEventListener('mouseleave', () => {
                node.classList.remove('hover');
            });
        });
    }

    // =========================================================================
    // Override for file operations
    // =========================================================================

    protected async handleSave(): Promise<void> {
        if (!this.tabbedEditor || this.readonly) return;

        const activeTabKey = this.tabbedEditor.getActiveTab();
        const content = this.tabbedEditor.getActiveContent();

        if (!activeTabKey || !content) return;

        // Extract path from tabKey (format is "fsId:path")
        const colonIndex = activeTabKey.indexOf(':');
        const filePath = colonIndex > 0 ? activeTabKey.substring(colonIndex + 1) : activeTabKey;

        try {
            // Notify presenter about the save
            await this.onFileSaved(filePath, content);
            this.tabbedEditor.saveTab(activeTabKey);
            this.logToConsole('success', `Saved: ${filePath}`);
        } catch (error) {
            this.logToConsole('error', `Failed to save: ${error}`);
        }
    }
}
