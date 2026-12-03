import { MetricsPanel, MetricChart, ChartPoint } from '../../components/metrics-panel';
import { create } from '@bufbuild/protobuf';
import { MetricSchema, type Metric } from '../../../gen/sdl/v1/models/models_pb';

function metric(name: string, metricType = 'latency'): Metric {
  return create(MetricSchema, {
    name, component: 'arch.webserver', methods: ['RequestRide'], enabled: true, metricType,
    aggregation: 'p90', aggregationWindow: 1, matchResult: '', matchResultType: '',
    oldestTimestamp: 0, newestTimestamp: 0, numDataPoints: 0,
  });
}

class FakeChart implements MetricChart {
  xs: number[] = [];
  ys: number[] = [];
  destroyed = false;
  constructor(public label: string, public unit: string) {}
  setData(xs: number[], ys: number[]) { this.xs = xs; this.ys = ys; }
  destroy() { this.destroyed = true; }
}

function setup(store: Record<string, ChartPoint[]>) {
  const container = document.createElement('div');
  const charts: FakeChart[] = [];
  const calls: Array<[string, number]> = [];
  const fetchPoints = vi.fn((name: string, after: number) => {
    calls.push([name, after]);
    return (store[name] || []).filter(p => p.timestamp > after);
  });
  const panel = new MetricsPanel(container, fetchPoints, (_canvas, label, unit) => {
    const c = new FakeChart(label, unit);
    charts.push(c);
    return c;
  });
  return { container, charts, calls, panel, fetchPoints };
}

describe('MetricsPanel (#65)', () => {
  it('draws one chart per metric', () => {
    const { container, charts, panel } = setup({});
    panel.setMetrics([metric('request_latency'), metric('throughput', 'count')]);

    expect(container.querySelectorAll('canvas')).toHaveLength(2);
    expect(charts.map(c => c.unit)).toEqual(['ms', '']);
  });

  it('fetches only points newer than the last one it has', async () => {
    const store: Record<string, ChartPoint[]> = {
      request_latency: [{ timestamp: 100, value: 0.2 }, { timestamp: 101, value: 0.25 }],
    };
    const { charts, calls, panel } = setup(store);
    panel.setMetrics([metric('request_latency')]);

    await panel.poll();
    store.request_latency.push({ timestamp: 102, value: 0.5 });
    await panel.poll();

    expect(calls).toEqual([['request_latency', 0], ['request_latency', 101]]);
    expect(charts[0].xs).toEqual([0, 1, 2]);
    expect(charts[0].ys).toEqual([200, 250, 500]);
  });

  it('shows the latest value', async () => {
    const { container, panel } = setup({ request_latency: [{ timestamp: 100, value: 0.234 }] });
    panel.setMetrics([metric('request_latency')]);

    await panel.poll();

    expect(container.textContent).toContain('234 ms');
  });

  it('drops charts for metrics that went away', () => {
    const { container, charts, panel } = setup({});
    panel.setMetrics([metric('request_latency'), metric('db_query')]);

    panel.setMetrics([metric('db_query')]);

    expect(charts[0].destroyed).toBe(true);
    expect(charts[1].destroyed).toBe(false);
    expect(container.querySelectorAll('canvas')).toHaveLength(1);
  });

  it('starts a metric that comes back after removal from scratch', async () => {
    const store = { request_latency: [{ timestamp: 100, value: 0.2 }] };
    const { calls, panel } = setup(store);
    panel.setMetrics([metric('request_latency')]);
    await panel.poll();

    panel.setMetrics([]);
    panel.setMetrics([metric('request_latency')]);
    await panel.poll();

    expect(calls).toEqual([['request_latency', 0], ['request_latency', 0]]);
  });

  it('keeps at most maxPoints per metric', async () => {
    const store = { m: Array.from({ length: 5 }, (_, i) => ({ timestamp: 100 + i, value: i })) };
    const container = document.createElement('div');
    let chart: FakeChart | null = null;
    const panel = new MetricsPanel(container, (_n, after) => store.m.filter(p => p.timestamp > after),
      (_c, l, u) => (chart = new FakeChart(l, u)), 3);
    panel.setMetrics([metric('m', 'count')]);

    await panel.poll();

    expect(chart!.ys).toEqual([2, 3, 4]);
  });

  it('polls every second only while active', async () => {
    vi.useFakeTimers();
    try {
      const { fetchPoints, panel } = setup({});
      panel.setMetrics([metric('request_latency')]);

      panel.setActive(true);
      await vi.advanceTimersByTimeAsync(3000);
      const whileActive = fetchPoints.mock.calls.length;
      panel.setActive(false);
      await vi.advanceTimersByTimeAsync(3000);

      expect(whileActive).toBe(3);
      expect(fetchPoints.mock.calls.length).toBe(3);
    } finally {
      vi.useRealTimers();
    }
  });
});
