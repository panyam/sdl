import { LCMComponent } from '@panyam/tsappkit';
import { WorkspaceViewerPageBase, PanelId } from '../../pages/WorkspaceViewerPage/WorkspaceViewerPageBase';
import { create } from '@bufbuild/protobuf';
import { GeneratorSchema, MetricSchema, type SystemDiagram, type Generator, type Metric } from '../../../gen/sdl/v1/models/models_pb';
import { WorkspaceEventSchema, type WorkspaceEvent } from '../../../gen/sdl/v1/models/presenter_pb';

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
  protected showStall(_stalled: boolean): void {}
  apply(event: WorkspaceEvent['event']): void { this.applyEvent(create(WorkspaceEventSchema, { event })); }
}

const gen = (name: string): Generator => create(GeneratorSchema, { name, component: 'c', method: 'm', rate: 1 });
const metric = (name: string): Metric => create(MetricSchema, {
  name, component: 'c', enabled: true, metricType: 'latency', aggregation: 'p90', aggregationWindow: 1,
});

// DevEnv.Use pushes OnSystemChanged and then the new system's generators and
// metrics. The page drops the old system's lists on OnSystemChanged, the way
// ConsoleWorkspacePage does in Go (#65).
describe('WorkspaceViewerPageBase system switch (#65)', () => {
  it('drops the previous system generators and metrics', () => {
    const page = new RecordingPage('test-page');
    page.apply({ case: 'updateGenerator', value: { $typeName: 'sdl.v1.DevEnvUpdateGeneratorRequest', name: 'old_gen', generator: gen('old_gen') } });
    page.apply({ case: 'updateMetric', value: { $typeName: 'sdl.v1.DevEnvUpdateMetricRequest', name: 'driver_query', metric: metric('driver_query') } });

    page.apply({ case: 'systemChanged', value: { $typeName: 'sdl.v1.DevEnvSystemChangedRequest', systemName: 'UberMVP', availableSystems: [] } });
    page.apply({ case: 'updateGenerator', value: { $typeName: 'sdl.v1.DevEnvUpdateGeneratorRequest', name: 'baseline', generator: gen('baseline') } });
    page.apply({ case: 'updateMetric', value: { $typeName: 'sdl.v1.DevEnvUpdateMetricRequest', name: 'request_latency', metric: metric('request_latency') } });

    expect(page.generators[page.generators.length - 1]).toEqual(['baseline']);
    expect(page.metrics[page.metrics.length - 1]).toEqual(['request_latency']);
  });
});
