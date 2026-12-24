// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { setLabelMode } from '../lib/labelModes';
import { signIn } from '../lib/signin/kit';
import { ToastProvider } from '../lib/toast';
import { Sidebar } from './Sidebar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

const staged = Array.from({ length: 12 }, (_, i) => ({
  id: `c${i}`,
  status: 'collected',
  createdAt: '2026-12-09T10:00:00Z',
}));

let passwordSet = false;
let signInOn = true;
let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  passwordSet = false;
  signInOn = true;
  // A desktop width, where the rail stands at the side.
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal(
    'WebSocket',
    class {
      close() {}
      send() {}
    },
  );
  Object.defineProperty(document, 'fonts', { configurable: true, value: { ready: Promise.resolve() } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/tasks') return reply(staged);
      if (url === '/api/settings') return reply({ sidebarLabels: 'glyph' });
      if (url.startsWith('/api/uistate')) return reply({});
      if (url.endsWith('/api/signin/v1/options')) return reply({ open: !passwordSet, signedIn: passwordSet });
      if (url.endsWith('/api/signin/v1/settings')) return reply({ askPassword: true, signIn: signInOn });
      return reply([]);
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  setLabelMode('sidebar', 'both');
  vi.unstubAllGlobals();
});

const render = () =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Sidebar />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );

it('names the count of a place in its name when the rail shows glyphs alone', async () => {
  await render();
  const collector = () => host.querySelector('a[href="/collector"]');
  await vi.waitFor(() => expect(collector()?.textContent).toContain('12'));
  expect(collector()?.getAttribute('aria-label')).toBe('Link collector (12)');
});

it('offers to sign out as soon as the first password is set', async () => {
  await render();
  const signOut = () => host.querySelector('button[aria-label="Sign out"]');
  expect(signOut()).toBeNull();
  passwordSet = true;
  await act(async () => void (await signIn.setPassword({ next: 'a long enough one' })));
  await vi.waitFor(() => expect(signOut()).not.toBeNull());
});

it('offers to sign out only while the sign-in is on', async () => {
  passwordSet = true;
  await render();
  const signOut = () => host.querySelector('button[aria-label="Sign out"]');
  await vi.waitFor(() => expect(signOut()).not.toBeNull());
  signInOn = false;
  await act(async () => void (await signIn.changeSettings({ signIn: false })));
  await vi.waitFor(() => expect(signOut()).toBeNull());
});
