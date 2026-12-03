import { DockviewApi } from 'dockview-core';
import { TabbedEditor } from '../../components/tabbed-editor';

// The dock registers the editor panel as 'editor'; opening a file names it after the file (#85).
describe('TabbedEditor panel title (#85)', () => {
  it('sets the editor panel title to the open file', async () => {
    const setTitle = vi.fn();
    const panels: Record<string, { api: { setTitle: typeof setTitle } }> = { editor: { api: { setTitle } } };
    const api = { getPanel: (id: string) => panels[id] } as unknown as DockviewApi;
    const container = document.createElement('div');
    document.body.appendChild(container);

    const editor = new TabbedEditor(container, api);
    await editor.openFile('UberMVP.sdl', 'system UberMVP {}', true, 'designs', 'UberMVP');

    expect(setTitle).toHaveBeenCalledWith('UberMVP:UberMVP.sdl');
  });
});
