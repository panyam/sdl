import { LCMComponent } from '@panyam/tsappkit';
import { WorkspaceViewerPageBase, PanelId } from '../../pages/WorkspaceViewerPage/WorkspaceViewerPageBase';
import { SystemDiagram, Generator, Metric } from '../../../gen/wasmjs/sdl/v1/models/interfaces';

class RecordingPage extends WorkspaceViewerPageBase {
  generators: string[][] = [];
  metrics: string[][] = [];
  protected async initializeLayout(): Promise<void> {}
  protected createPanels(): LCMComponent[] { return []; }
  protected getDiagramContainer(): HTMLElement { return document.createElement('div'); }
  protected getEditorContainer(): HTMLElement { return document.createElement('div'); }
  protected showPanel(_panelId: PanelId): void {}
  protected renderDiagram(_diagram: SystemDiagram): void {}
  protected renderGenerators(generators: Generator[]): void { this.generators.push(generators.map(g => g.name)); }
  protected renderMetrics(metrics: Metric[]): void { this.metrics.push(metrics.map(m => m.name)); }
  protected renderFlowRates(_rates: Record<string, number>): void {}
  protected highlightDiagramComponents(_ids: string[]): void {}
  protected clearDiagramHighlights(): void {}
  protected logToConsole(_level: string, _message: string): void {}
  protected clearConsolePanel(): void {}
}

const gen = (name: string): Generator => ({ name, component: 'c', method: 'm', rate: 1, duration: 0, enabled: false });
const metric = (name: string): Metric => ({
  name, component: 'c', methods: [], enabled: true, metricType: 'latency', aggregation: 'p90',
  aggregationWindow: 1, matchResult: '', matchResultType: '', oldestTimestamp: 0, newestTimestamp: 0, numDataPoints: 0,
});

// DevEnv.Use pushes OnSystemChanged and then the new system's generators and
// metrics. The page drops the old system's lists on OnSystemChanged, the way
// ConsoleWorkspacePage does in Go (#65).
describe('WorkspaceViewerPageBase system switch (#65)', () => {
  it('drops the previous system generators and metrics', () => {
    const page = new RecordingPage('test-page');
    page.updateGenerator({ name: 'old_gen', generator: gen('old_gen') });
    page.updateMetric({ name: 'driver_query', metric: metric('driver_query') });

    page.onSystemChanged({ systemName: 'UberMVP', availableSystems: [] });
    page.updateGenerator({ name: 'baseline', generator: gen('baseline') });
    page.updateMetric({ name: 'request_latency', metric: metric('request_latency') });

    expect(page.generators[page.generators.length - 1]).toEqual(['baseline']);
    expect(page.metrics[page.metrics.length - 1]).toEqual(['request_latency']);
  });
});
