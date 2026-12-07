import { readBlockConfig, workerFiles } from '../../embed/config';

const PAGE = 'https://example.com/problems/shortener/index.html';

function sdl(html: string): Element {
  const host = document.createElement('div');
  host.innerHTML = html;
  return host.firstElementChild!;
}

describe('readBlockConfig', () => {
  it('resolves src and placeholder against the page', () => {
    const c = readBlockConfig(sdl('<sdl src="v2.sdl" placeholder="/img/v2.svg"></sdl>'), PAGE);
    expect(c.src).toBe('https://example.com/problems/shortener/v2.sdl');
    expect(c.placeholder).toBe('https://example.com/img/v2.svg');
  });

  it('shows the diagram, metrics and controls by default and autostarts', () => {
    const c = readBlockConfig(sdl('<sdl src="v2.sdl"></sdl>'), PAGE);
    expect([...c.show]).toEqual(['diagram', 'metrics', 'controls']);
    expect(c.autostart).toBe(true);
    expect(c.system).toBe('');
    expect(c.placeholder).toBeNull();
  });

  it('keeps the known panels of show and drops the rest', () => {
    const c = readBlockConfig(sdl('<sdl show="metrics, source,bogus"></sdl>'), PAGE);
    expect([...c.show]).toEqual(['metrics', 'source']);
  });

  it('reads inline source when there is no src', () => {
    const c = readBlockConfig(sdl('<sdl system="Tiny">system Tiny(a A) {}</sdl>'), PAGE);
    expect(c.src).toBeNull();
    expect(c.inline).toBe('system Tiny(a A) {}');
    expect(c.system).toBe('Tiny');
  });

  it('autostarts unless autostart is "false"', () => {
    expect(readBlockConfig(sdl('<sdl autostart="false"></sdl>'), PAGE).autostart).toBe(false);
    expect(readBlockConfig(sdl('<sdl autostart="true"></sdl>'), PAGE).autostart).toBe(true);
  });
});

describe('workerFiles', () => {
  it('finds the worker files beside the embed folder', () => {
    const f = workerFiles(new URL('https://cdn.example.com/sdl/'));
    expect(f).toEqual({
      worker: 'https://cdn.example.com/sdl/wasmhost/worker.js',
      exec: 'https://cdn.example.com/sdl/wasm_exec.js',
      wasm: 'https://cdn.example.com/sdl/wasm/sdl.wasm',
      ns: 'sdl',
    });
  });
});
