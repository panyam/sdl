import { Graphviz } from '@hpcc-js/wasm-graphviz';
import type { SystemDiagram } from '../../gen/sdl/v1/models/models_pb';

// One Graphviz for the page, shared by the workspace and every embedded block.
let graphviz: Promise<Graphviz> | null = null;

function loadGraphviz(): Promise<Graphviz> {
    graphviz ??= Graphviz.load();
    return graphviz;
}

/** Draws a system's diagram with Graphviz into a container. */
export class SystemDiagramView {
    constructor(
        private container: HTMLElement,
        private onNodeClicked?: (nodeId: string) => void,
    ) {}

    async render(diagram: SystemDiagram): Promise<void> {
        try {
            const gv = await loadGraphviz();
            this.container.innerHTML = gv.dot(diagramToDot(diagram), 'svg');
            this.attachNodeHandlers();
        } catch (error) {
            console.error('[SystemDiagramView] Failed to render diagram:', error);
            this.container.innerHTML = `<div class="p-4 text-red-500">Failed to render diagram: ${error}</div>`;
        }
    }

    highlight(componentIds: string[]): void {
        this.clearHighlights();
        for (const id of componentIds) {
            const node = this.container.querySelector(`#${CSS.escape(id)}`);
            if (!node) continue;
            node.classList.add('highlighted');
            const shape = node.querySelector<SVGElement>('ellipse, polygon');
            if (shape) {
                shape.style.stroke = '#3b82f6';
                shape.style.strokeWidth = '3';
            }
        }
    }

    clearHighlights(): void {
        for (const node of this.container.querySelectorAll('.highlighted')) {
            node.classList.remove('highlighted');
            const shape = node.querySelector<SVGElement>('ellipse, polygon');
            if (shape) {
                shape.style.stroke = '';
                shape.style.strokeWidth = '';
            }
        }
    }

    private attachNodeHandlers(): void {
        for (const node of this.container.querySelectorAll('.node')) {
            if (this.onNodeClicked) {
                node.addEventListener('click', () => {
                    if (node.id) this.onNodeClicked!(node.id);
                });
            }
            node.addEventListener('mouseenter', () => node.classList.add('hover'));
            node.addEventListener('mouseleave', () => node.classList.remove('hover'));
        }
    }
}

function diagramToDot(diagram: SystemDiagram): string {
    const lines: string[] = ['digraph G {'];
    lines.push('  rankdir=TB;');
    lines.push('  node [shape=box, style=filled, fillcolor="#e5e7eb"];');
    lines.push('  edge [color="#6b7280"];');

    for (const node of diagram.nodes ?? []) {
        const label = node.name || node.id || 'Unknown';
        const color = node.type === 'service' ? '#dbeafe' : '#e5e7eb';
        lines.push(`  "${node.id}" [label="${label}", fillcolor="${color}"];`);
    }

    for (const edge of diagram.edges ?? []) {
        const label = edge.label ? ` [label="${edge.label}"]` : '';
        lines.push(`  "${edge.fromId}" -> "${edge.toId}"${label};`);
    }

    lines.push('}');
    return lines.join('\n');
}
