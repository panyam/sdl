import { GeneratorsPanel, GeneratorControls } from '../../components/generators-panel';
import { create } from '@bufbuild/protobuf';
import { GeneratorSchema, type Generator } from '../../../gen/sdl/v1/models/models_pb';

function gen(name: string, rate: number, enabled: boolean): Generator {
  return create(GeneratorSchema, { name, component: 'arch.webserver', method: 'RequestRide', rate, duration: 0, enabled });
}

function setup() {
  const container = document.createElement('div');
  const controls: GeneratorControls = {
    startAll: vi.fn(), stopAll: vi.fn(), start: vi.fn(), stop: vi.fn(), setRate: vi.fn(),
  };
  const panel = new GeneratorsPanel(container, controls);
  return { container, controls, panel };
}

function button(container: HTMLElement, action: string, name?: string): HTMLButtonElement {
  const sel = name ? `[data-action="${action}"][data-name="${name}"]` : `[data-action="${action}"]`;
  const el = container.querySelector(sel) as HTMLButtonElement | null;
  if (!el) throw new Error(`no ${sel}`);
  return el;
}

describe('GeneratorsPanel (#65)', () => {
  it('renders a row per generator with its rate and state', () => {
    const { container, panel } = setup();
    panel.render([gen('baseline', 5, false), gen('drivers', 10, true)]);

    const rows = container.querySelectorAll('[data-generator]');
    expect(rows).toHaveLength(2);
    expect((container.querySelector('input[data-name="baseline"]') as HTMLInputElement).value).toBe('5');
    expect(button(container, 'toggle', 'baseline').textContent).toBe('Start');
    expect(button(container, 'toggle', 'drivers').textContent).toBe('Stop');
  });

  it('starts and stops all generators', () => {
    const { container, controls, panel } = setup();
    panel.render([gen('baseline', 5, false)]);

    button(container, 'start-all').click();
    button(container, 'stop-all').click();

    expect(controls.startAll).toHaveBeenCalledTimes(1);
    expect(controls.stopAll).toHaveBeenCalledTimes(1);
  });

  it('toggles one generator according to its state', () => {
    const { container, controls, panel } = setup();
    panel.render([gen('baseline', 5, false), gen('drivers', 10, true)]);

    button(container, 'toggle', 'baseline').click();
    button(container, 'toggle', 'drivers').click();

    expect(controls.start).toHaveBeenCalledWith('baseline');
    expect(controls.stop).toHaveBeenCalledWith('drivers');
  });

  it('sets the rate when the input changes', () => {
    const { container, controls, panel } = setup();
    panel.render([gen('baseline', 5, false)]);

    const input = container.querySelector('input[data-name="baseline"]') as HTMLInputElement;
    input.value = '20';
    input.dispatchEvent(new Event('change', { bubbles: true }));

    expect(controls.setRate).toHaveBeenCalledWith('baseline', 20);
  });

  it('ignores a rate that is not a non-negative number', () => {
    const { container, controls, panel } = setup();
    panel.render([gen('baseline', 5, false)]);

    const input = container.querySelector('input[data-name="baseline"]') as HTMLInputElement;
    input.value = '-3';
    input.dispatchEvent(new Event('change', { bubbles: true }));

    expect(controls.setRate).not.toHaveBeenCalled();
  });

  it('renders names as text', () => {
    const { container, panel } = setup();
    panel.render([gen('<b>x</b>', 1, false)]);

    expect(container.querySelector('b')).toBeNull();
    expect(container.textContent).toContain('<b>x</b>');
  });
});
