// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { useLabelMode } from '../lib/labelModes';
import { setHidden, useHidden } from '../lib/sidebarPrefs';
import { ToastProvider } from '../lib/toast';
import { SettingsPage } from './Settings';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let stored: Record<string, unknown>;
let modules: Record<string, unknown>[];
let signedIn: boolean;
let phone: boolean;
const sockets: { onmessage?: (e: { data: string }) => void }[] = [];

beforeEach(() => {
  stored = { instanceName: 'nas', buttonLabels: 'both', sidebarLabels: 'both', tabLabels: 'both' };
  modules = [];
  signedIn = false;
  phone = false;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      const path = url.split('?')[0];
      if (path.startsWith('/api/features/') && init?.method === 'PUT') {
        const { enabled } = JSON.parse(String(init.body)) as { enabled: boolean };
        modules = modules.map((m) => (path.endsWith(`/${m.id}`) ? { ...m, enabled } : m));
      }
      if (path === '/api/settings' && init?.method === 'PATCH') stored = { ...stored, ...JSON.parse(String(init.body)) };
      // The Instances page is on offer once a test has its module.
      const pages = modules.length > 0 ? [{ id: 'instances', modules: ['federation'] }] : [{ id: 'look', modules: [] }];
      const lists = ['/api/instances'];
      const body =
        path === '/api/settings'
          ? stored
          : path.startsWith('/api/features')
            ? { modules, pages }
            : lists.includes(path)
              ? []
              : path === '/api/signin/v1/options'
                ? { open: !signedIn, signedIn }
              : path === '/api/system/backups'
                ? { files: [], running: false, nextRunAt: null, last: null }
                : {};
      return Response.json(body);
    }),
  );
  vi.stubGlobal(
    'WebSocket',
    class {
      onmessage?: (e: { data: string }) => void;
      constructor() {
        sockets.push(this);
      }
      send() {}
      close() {}
    },
  );
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: phone && query.includes('max-width: 767.98px'),
    media: query,
    addEventListener() {},
    removeEventListener() {},
  }));
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  setHidden('instances', false);
  sockets.length = 0;
  vi.unstubAllGlobals();
});

function Probe() {
  return <output data-testid="buttons">{useLabelMode('buttons')}</output>;
}

const buttons = () => host.querySelector('[data-testid="buttons"]')!.textContent;

/** The switch of the row labelled label, found as the nearest switch to its text. */
function switchOf(label: string): HTMLElement {
  const text = [...host.querySelectorAll('label, span, p')].find((el) => el.textContent === label)!;
  let box: Element | null = text;
  while (box && !box.querySelector('[role="switch"]')) box = box.parentElement;
  return box!.querySelector('[role="switch"]')!;
}

describe('SettingsPage', () => {
  it('redraws the labels when another tab saves a new mode', async () => {
    await act(async () =>
      root.render(
        <MemoryRouter initialEntries={['/settings/look']}>
          <I18nProvider>
            <Probe />
            <SettingsPage />
          </I18nProvider>
        </MemoryRouter>,
      ),
    );
    expect(buttons()).toBe('both');

    stored = { ...stored, buttonLabels: 'glyph' };
    await act(async () => {
      for (const s of sockets) s.onmessage?.({ data: JSON.stringify({ type: 'settings' }) });
    });
    expect(buttons()).toBe('glyph');
  });

  it('puts the page of a module into the sidebar when the module is switched on', async () => {
    stored = { ...stored, hideInstancesFromSidebar: true };
    modules = [{ id: 'federation', verdict: 'shipped', page: 'instances', enabled: false, switch: 'setting', parked: false }];
    setHidden('instances', true);
    function Rail() {
      return <output data-testid="rail">{useHidden('instances') ? 'hidden' : 'shown'}</output>;
    }
    await act(async () =>
      root.render(
        <MemoryRouter initialEntries={['/settings/instances']}>
          <I18nProvider>
            <Rail />
            <Routes>
              <Route path="/settings/*" element={<SettingsPage />} />
            </Routes>
          </I18nProvider>
        </MemoryRouter>,
      ),
    );
    const rail = () => host.querySelector('[data-testid="rail"]')!.textContent;
    expect(rail()).toBe('hidden');

    await act(async () => (host.querySelector('[role="switch"]') as HTMLElement).click());
    expect(rail()).toBe('shown');
  });

  it('sends an edit made just before the page is left', async () => {
    await act(async () =>
      root.render(
        <MemoryRouter initialEntries={['/settings/look']}>
          <I18nProvider>
            <Routes>
              <Route path="/settings/*" element={<SettingsPage />} />
            </Routes>
          </I18nProvider>
        </MemoryRouter>,
      ),
    );
    const before = JSON.stringify(stored);
    await act(async () => switchOf('Automatic backups').click());
    await act(async () => root.render(<div />));
    await act(async () => {});
    const patch = vi.mocked(fetch).mock.calls.find(([url, init]) => url === '/api/settings' && init?.method === 'PATCH');
    expect(patch?.[1]).toMatchObject({ keepalive: true });
    expect(JSON.stringify(stored)).not.toBe(before);
  });

  it('sends an edit made just before the tab is closed', async () => {
    await act(async () =>
      root.render(
        <MemoryRouter initialEntries={['/settings/look']}>
          <I18nProvider>
            <Routes>
              <Route path="/settings/*" element={<SettingsPage />} />
            </Routes>
          </I18nProvider>
        </MemoryRouter>,
      ),
    );
    await act(async () => switchOf('Automatic backups').click());
    await act(async () => {
      dispatchEvent(new Event('pagehide'));
    });
    const patch = vi.mocked(fetch).mock.calls.find(([url, init]) => url === '/api/settings' && init?.method === 'PATCH');
    expect(patch?.[1]).toMatchObject({ keepalive: true });
  });

  describe('on a phone', () => {
    const show = (path: string) =>
      act(async () =>
        root.render(
          <MemoryRouter initialEntries={[path]}>
            <I18nProvider>
              <ToastProvider>
                <Routes>
                  <Route path="/settings/*" element={<SettingsPage />} />
                </Routes>
              </ToastProvider>
            </I18nProvider>
          </MemoryRouter>,
        ),
      );
    const title = () => host.querySelector('header h1')?.textContent;
    const back = () => act(async () => host.querySelector<HTMLElement>('header [aria-label="Back"]')!.click());

    it('names the open page in the head and leads back to the list of pages', async () => {
      phone = true;
      await show('/settings/look');
      expect(title()).toBe('General');

      await back();
      expect(title()).toBe('Settings');
      expect(host.querySelector('[data-root]')).not.toBeNull();
    });

    it('offers to sign out in the last row of the list, to a browser that signed in', async () => {
      phone = true;
      signedIn = true;
      await show('/settings');
      const rows = [...host.querySelectorAll('.glim-settings-tile, .glim-settings-row')].map((r) => r.textContent);
      expect(rows[rows.length - 1]).toBe('Sign out');
    });

    it('offers no sign-out without a sign-in', async () => {
      phone = true;
      await show('/settings');
      expect(host.textContent).not.toContain('Sign out');
    });
  });
});
