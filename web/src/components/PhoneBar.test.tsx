// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { setLabelMode } from '../lib/labelModes';
import { setHidden } from '../lib/sidebarPrefs';
import { ToastProvider } from '../lib/toast';
import { Sidebar } from './Sidebar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

let root: Root;
let host: HTMLDivElement;
let locked: boolean;
let hide: { accounts: boolean; instances: boolean; overview?: boolean };
let stored: Record<string, string>;
let tasks: unknown[];

/** fitsMaxWidth says whether a window `px` wide matches a max-width query. */
function fitsMaxWidth(query: string, px: number): boolean {
  const m = /max-width:\s*([\d.]+)(px|rem)/.exec(query);
  return m !== null && px <= parseFloat(m[1]) * (m[2] === 'rem' ? 16 : 1);
}

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  locked = false;
  hide = { accounts: false, instances: false };
  stored = {};
  tasks = [];
  // A phone on its side: narrow enough for the bar, and wide enough for words
  // in it if it showed any.
  vi.stubGlobal('matchMedia', (query: string) => ({ matches: fitsMaxWidth(query, 740), addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal('WebSocket', class {
    close() {}
    send() {}
  });
  Object.defineProperty(document, 'fonts', { configurable: true, value: { ready: Promise.resolve() } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/signin/v1/options') return reply({ open: !locked, owner: true, minPassword: 12, signedIn: locked, passkeys: false, services: [] });
      if (url === '/api/tasks') return reply(tasks);
      if (url === '/api/settings')
        return reply({
          hideAccountsFromSidebar: hide.accounts,
          hideInstancesFromSidebar: hide.instances,
          hideOverviewFromSidebar: hide.overview ?? false,
          ...stored,
        });
      if (url.startsWith('/api/uistate')) return reply({});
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
  setHidden('accounts', false);
  setHidden('instances', false);
  setHidden('overview', false);
  for (const axis of ['buttons', 'sidebar', 'tabs'] as const) setLabelMode(axis, 'both');
  vi.unstubAllGlobals();
});

async function show(): Promise<string[]> {
  await act(async () => {
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Sidebar />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    );
  });
  return slots();
}

const segments = () => [...host.querySelectorAll('nav > a, nav > button, nav > div > button')];

/** The names of the bar's segments, in their order. */
const slots = () => segments().map((s) => s.getAttribute('aria-label') ?? '');

it('keeps four places and puts pinned pages behind More', async () => {
  expect(await show()).toEqual(['Overview', 'Downloads', 'Link collector', 'Settings', 'More']);
});

it('lists what stands behind More in a sheet', async () => {
  await show();
  await act(async () => (host.querySelector('nav > button') as HTMLButtonElement).click());
  const rows = [...document.querySelectorAll('[role="dialog"] .glim-row')].map((r) => r.textContent);
  expect(rows).toEqual(['Instances', 'Accounts', 'Events']);
});

it('gives the last slot to the bell where nothing else is left over', async () => {
  hide = { accounts: true, instances: true };
  expect(await show()).toEqual(['Overview', 'Downloads', 'Link collector', 'Settings', 'Open the event list']);
});

it('offers Sign out in the sheet once the instance has a password', async () => {
  hide = { accounts: true, instances: true };
  locked = true;
  expect(await show()).toContain('More');
  await act(async () => (host.querySelector('nav > button') as HTMLButtonElement).click());
  const buttons = [...document.querySelectorAll('[role="dialog"] button')].map((b) => b.textContent);
  expect(buttons).toContain('Sign out');
});

it('shows each place as its glyph alone whatever the labels are set to', async () => {
  for (const axis of ['buttons', 'sidebar', 'tabs'] as const) setLabelMode(axis, 'text');
  stored = { buttonLabels: 'text', sidebarLabels: 'text', tabLabels: 'text', bottomBarLabels: 'text' };
  await show();
  await vi.waitFor(() => expect(segments().map((s) => s.textContent)).toEqual(['', '', '', '', '']));
  for (const segment of segments()) {
    expect(segment.querySelector('svg')).not.toBeNull();
    expect(segment.textContent).toBe('');
  }
  expect(slots()).toEqual(['Overview', 'Downloads', 'Link collector', 'Settings', 'More']);
});

it('keeps the count at the glyph and in the place\'s name', async () => {
  tasks = Array.from({ length: 3 }, (_, i) => ({ id: `c${i}`, status: 'collected', createdAt: '2026-12-09T10:00:00Z' }));
  await show();
  const collector = () => host.querySelector('nav > a[href="/collector"]')!;
  await vi.waitFor(() => expect(collector().textContent).toBe('3'));
  expect(collector().getAttribute('aria-label')).toBe('Link collector (3)');
});

it('leaves the overview out once it is switched off', async () => {
  hide = { accounts: false, instances: false, overview: true };
  expect(await show()).toEqual(['Downloads', 'Link collector', 'Settings', 'More']);
});
