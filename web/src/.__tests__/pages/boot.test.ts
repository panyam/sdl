import { bootPage, workspaceConfig } from '../../boot';

function pageWith(spec: unknown | null): Document {
  document.body.innerHTML = '<div id="app"></div>';
  if (spec !== null) {
    const s = document.createElement('script');
    s.type = 'application/json';
    s.id = 'page-spec';
    s.textContent = JSON.stringify(spec);
    document.body.appendChild(s);
  }
  return document;
}

const workspaceSpec = {
  layout: 'workspace',
  islands: [{ name: 'workspace', slot: 'app', config: { workspaceId: 'uber', workspaceName: 'Uber', readonly: true } }],
};

describe('bootPage (#86)', () => {
  it('mounts the workspace island in #app with its config', () => {
    const startWorkspace = vi.fn();
    const startPlain = vi.fn();
    bootPage(pageWith(workspaceSpec), { startWorkspace, startPlain });

    expect(startWorkspace).toHaveBeenCalledTimes(1);
    const [el, cfg] = startWorkspace.mock.calls[0];
    expect((el as HTMLElement).id).toBe('app');
    expect(cfg).toEqual({ workspaceId: 'uber', workspaceName: 'Uber', readonly: true });
    expect(startPlain).not.toHaveBeenCalled();
  });

  it('starts a plain page when there is no spec', () => {
    const startWorkspace = vi.fn();
    const startPlain = vi.fn();
    bootPage(pageWith(null), { startWorkspace, startPlain });

    expect(startPlain).toHaveBeenCalledTimes(1);
    expect(startWorkspace).not.toHaveBeenCalled();
  });
});

describe('workspaceConfig (#86)', () => {
  it('fills defaults for missing or mistyped fields', () => {
    expect(workspaceConfig({ workspaceId: 7, readonly: 'yes' })).toEqual({ workspaceId: 'default', workspaceName: '', readonly: false });
  });
});
