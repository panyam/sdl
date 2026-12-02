import { Chart, LineController, LineElement, PointElement, LinearScale, Tooltip, Point } from 'chart.js';
import { MetricChart } from './metrics-panel';

Chart.register(LineController, LineElement, PointElement, LinearScale, Tooltip);

/** Creates a Chart.js line chart for MetricsPanel. */
export function createChartJsMetricChart(canvas: HTMLCanvasElement, label: string, unit: string): MetricChart {
    const chart = new Chart<'line', Point[]>(canvas, {
        type: 'line',
        data: { datasets: [{ label, data: [], borderColor: '#3b82f6', borderWidth: 1.5, pointRadius: 0, tension: 0.2 }] },
        options: {
            animation: false,
            maintainAspectRatio: false,
            parsing: false,
            scales: {
                x: { type: 'linear', title: { display: true, text: 'seconds' }, ticks: { color: '#9ca3af' }, grid: { color: 'rgba(156,163,175,0.2)' } },
                y: { beginAtZero: true, title: { display: !!unit, text: unit }, ticks: { color: '#9ca3af' }, grid: { color: 'rgba(156,163,175,0.2)' } },
            },
            plugins: { legend: { display: false } },
        },
    });
    return {
        setData(xs: number[], ys: number[]) {
            chart.data.datasets[0].data = xs.map((x, i) => ({ x, y: ys[i] }));
            chart.update();
        },
        destroy() {
            chart.destroy();
        },
    };
}
