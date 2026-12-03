import type { Metric, MetricPoint } from '../../gen/sdl/v1/models/models_pb';

/** Returns a metric's points newer than `after` (Unix seconds), oldest first. */
/** The fields of a MetricPoint the panel charts. */
export type ChartPoint = Pick<MetricPoint, 'timestamp' | 'value'>;

export type MetricPointsFetcher = (metricName: string, after: number) => ChartPoint[] | Promise<ChartPoint[]>;

/** A line chart for one metric. x is seconds since the metric's first point. */
export interface MetricChart {
    setData(xs: number[], ys: number[]): void;
    destroy(): void;
}

export type MetricChartFactory = (canvas: HTMLCanvasElement, label: string, unit: string) => MetricChart;

interface Series {
    metric: Metric;
    cursor: number;
    points: ChartPoint[];
    chart: MetricChart;
    card: HTMLElement;
    latest: HTMLElement;
}

/**
 * Charts each metric of the active system (#65). While active it polls every
 * second for points newer than the last one it holds, so each poll moves only
 * the new windows. Points come from the WASM metric store, which keeps the full
 * history; this panel keeps the newest maxPoints per metric for drawing.
 */
export class MetricsPanel {
    private series = new Map<string, Series>();
    private timer: ReturnType<typeof setInterval> | null = null;
    private polling = false;
    private empty: HTMLElement;

    constructor(
        private container: HTMLElement,
        private fetchPoints: MetricPointsFetcher,
        private createChart: MetricChartFactory,
        private maxPoints = 300,
    ) {
        container.classList.add('metrics-grid');
        this.empty = document.createElement('div');
        this.empty.className = 'p-4 text-gray-500';
        this.empty.textContent = 'No metrics configured';
        container.replaceChildren(this.empty);
    }

    /** Matches the charts to the given metrics. Metrics that stay keep their data. */
    setMetrics(metrics: Metric[]): void {
        const names = new Set(metrics.map(m => m.name));
        for (const [name, s] of this.series) {
            if (!names.has(name)) {
                s.chart.destroy();
                s.card.remove();
                this.series.delete(name);
            }
        }
        for (const m of metrics) {
            const existing = this.series.get(m.name);
            if (existing) {
                existing.metric = m;
            } else {
                this.series.set(m.name, this.addSeries(m));
            }
        }
        this.empty.hidden = this.series.size > 0;
    }

    setActive(active: boolean): void {
        if (active && this.timer === null) {
            this.timer = setInterval(() => { void this.poll(); }, 1000);
        } else if (!active && this.timer !== null) {
            clearInterval(this.timer);
            this.timer = null;
        }
    }

    /** Fetches new points for every metric and redraws the ones that changed. */
    async poll(): Promise<void> {
        if (this.polling) return;
        this.polling = true;
        try {
            for (const [name, s] of this.series) {
                let fresh: ChartPoint[];
                try {
                    fresh = await this.fetchPoints(name, s.cursor);
                } catch (err) {
                    console.warn(`[MetricsPanel] Failed to fetch ${name}:`, err);
                    continue;
                }
                // The metric may have been removed while the fetch was in flight.
                if (this.series.get(name) !== s || fresh.length === 0) continue;
                s.points.push(...fresh);
                if (s.points.length > this.maxPoints) {
                    s.points.splice(0, s.points.length - this.maxPoints);
                }
                s.cursor = fresh[fresh.length - 1].timestamp;
                this.draw(s);
            }
        } finally {
            this.polling = false;
        }
    }

    private addSeries(m: Metric): Series {
        const card = document.createElement('div');
        card.className = 'metric-card p-2 border-b border-gray-200 dark:border-gray-700';
        card.dataset.metric = m.name;

        const header = document.createElement('div');
        header.className = 'flex justify-between items-baseline text-sm';
        const title = document.createElement('span');
        title.className = 'font-medium';
        title.textContent = `${m.name}${m.aggregation ? ` (${m.aggregation})` : ''}`;
        const latest = document.createElement('span');
        latest.className = 'font-mono text-gray-600 dark:text-gray-300';
        latest.dataset.latest = '';
        latest.textContent = '–';
        header.append(title, latest);

        const box = document.createElement('div');
        box.className = 'relative h-32';
        const canvas = document.createElement('canvas');
        box.append(canvas);

        card.append(header, box);
        this.container.append(card);

        const unit = isLatency(m) ? 'ms' : '';
        return { metric: m, cursor: 0, points: [], chart: this.createChart(canvas, m.name, unit), card, latest };
    }

    private draw(s: Series): void {
        const scale = isLatency(s.metric) ? 1000 : 1;
        const t0 = s.points[0].timestamp;
        const xs = s.points.map(p => round(p.timestamp - t0));
        const ys = s.points.map(p => round(p.value * scale));
        s.chart.setData(xs, ys);
        const last = ys[ys.length - 1];
        s.latest.textContent = isLatency(s.metric) ? `${last} ms` : String(last);
    }
}

function isLatency(m: Metric): boolean {
    return m.metricType === 'latency';
}

function round(v: number): number {
    return Math.round(v * 1000) / 1000;
}
