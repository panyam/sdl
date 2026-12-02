import { Generator } from '../../gen/wasmjs/sdl/v1/models/interfaces';

/** What the generators panel asks the page to do. Each call goes to the presenter. */
export interface GeneratorControls {
    startAll(): unknown;
    stopAll(): unknown;
    start(name: string): unknown;
    stop(name: string): unknown;
    setRate(name: string, rate: number): unknown;
}

/**
 * Lists the active system's traffic generators with start/stop and rate controls (#65).
 * It only renders and forwards clicks; the presenter pushes the new state back,
 * which arrives here as another render().
 */
export class GeneratorsPanel {
    constructor(private container: HTMLElement, private controls: GeneratorControls) {
        container.addEventListener('click', (e) => this.onClick(e));
        container.addEventListener('change', (e) => this.onChange(e));
    }

    render(generators: Generator[]): void {
        this.container.replaceChildren();

        const toolbar = el('div', 'flex gap-2 p-2 border-b border-gray-200 dark:border-gray-700');
        toolbar.append(
            actionButton('Start all', 'start-all', 'bg-green-600 hover:bg-green-700 text-white'),
            actionButton('Stop all', 'stop-all', 'bg-gray-500 hover:bg-gray-600 text-white'),
        );
        this.container.append(toolbar);

        if (generators.length === 0) {
            this.container.append(el('div', 'p-4 text-gray-500', 'No generators configured'));
            return;
        }

        for (const g of generators) {
            const row = el('div', 'p-2 border-b border-gray-200 dark:border-gray-700 flex items-center gap-3');
            row.dataset.generator = g.name;

            const label = el('div', 'flex-1 min-w-0');
            label.append(
                el('div', 'font-medium truncate', g.name),
                el('div', 'text-xs text-gray-500 truncate', `${g.component}.${g.method}`),
            );

            const rate = document.createElement('input');
            rate.type = 'number';
            rate.min = '0';
            rate.step = 'any';
            rate.value = String(g.rate || 0);
            rate.dataset.name = g.name;
            rate.className = 'w-20 px-1 py-0.5 text-right rounded border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-800';
            rate.title = 'Requests per second';

            const toggle = actionButton(
                g.enabled ? 'Stop' : 'Start',
                'toggle',
                g.enabled ? 'bg-gray-500 hover:bg-gray-600 text-white' : 'bg-green-600 hover:bg-green-700 text-white',
            );
            toggle.dataset.name = g.name;
            toggle.dataset.enabled = String(!!g.enabled);

            row.append(label, rate, el('span', 'text-sm text-gray-500', 'req/s'), toggle);
            this.container.append(row);
        }
    }

    private onClick(e: Event): void {
        const target = (e.target as HTMLElement).closest('button[data-action]') as HTMLButtonElement | null;
        if (!target) return;
        const name = target.dataset.name || '';
        switch (target.dataset.action) {
            case 'start-all':
                this.controls.startAll();
                break;
            case 'stop-all':
                this.controls.stopAll();
                break;
            case 'toggle':
                if (target.dataset.enabled === 'true') {
                    this.controls.stop(name);
                } else {
                    this.controls.start(name);
                }
                break;
        }
    }

    private onChange(e: Event): void {
        const input = e.target as HTMLInputElement;
        if (input.tagName !== 'INPUT' || !input.dataset.name) return;
        const rate = Number(input.value);
        if (input.value.trim() === '' || !Number.isFinite(rate) || rate < 0) return;
        this.controls.setRate(input.dataset.name, rate);
    }
}

function el(tag: string, className: string, text?: string): HTMLElement {
    const node = document.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
}

function actionButton(text: string, action: string, colors: string): HTMLButtonElement {
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = text;
    b.dataset.action = action;
    b.className = `px-2 py-1 text-xs rounded ${colors}`;
    return b;
}
