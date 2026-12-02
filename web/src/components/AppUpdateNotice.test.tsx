// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { GroupApp } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { AppUpdateNotice } from './AppUpdateNotice';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let apps: GroupApp[];

beforeEach(() => {
  localStorage.clear();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  apps = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      const body = url === '/api/connect' ? { apps } : {};
      return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const phone = (over: Partial<GroupApp>): GroupApp => ({
  id: 'phone-1',
  name: 'Pixel 8',
  deployment: 'mobile',
  connected: true,
  approved: true,
  lastSeen: 1796169000,
  ...over,
});

async function show() {
  await act(async () =>
    root.render(
      <I18nProvider>
        <AppUpdateNotice />
      </I18nProvider>,
    ),
  );
  await act(async () => {});
}

it('names a phone app older than the server needs and the version to update to', async () => {
  apps = [phone({ version: '2.9.10', update: '3.0.0' }), phone({ id: 'phone-2', name: 'Tablet', version: '3.0.0' })];
  await show();
  const text = host.textContent ?? '';
  expect(text).toContain(en['notice.appUpdate.title']);
  expect(text).toContain('Pixel 8');
  expect(text).toContain(en['notice.appUpdate.row'].replace('{version}', '2.9.10').replace('{update}', '3.0.0'));
  expect(text).not.toContain('Tablet');
});

it('puts the phone app’s name first in its row, then what to do, the time last', async () => {
  apps = [phone({ version: '2.9.10', update: '3.0.0' })];
  await show();
  const cells = [...host.querySelectorAll('[data-app-row] > *')].map((c) => c.textContent ?? '').filter((s) => s !== '');
  expect(cells[0]).toBe('Pixel 8');
  expect(cells[1]).toBe(en['notice.appUpdate.row'].replace('{version}', '2.9.10').replace('{update}', '3.0.0'));
  expect(cells[cells.length - 1]).toMatch(/2026/);
});

it('says a phone app too old to name its version is from before the one to update to', async () => {
  apps = [phone({ update: '3.0.0' })];
  await show();
  expect(host.textContent).toContain(en['notice.appUpdate.rowOld'].replaceAll('{update}', '3.0.0'));
});

it('shows nothing while every phone app is new enough', async () => {
  apps = [phone({ version: '3.0.0' })];
  await show();
  expect(host.textContent).toBe('');
});

it('closes with its X and comes back for an app on another version', async () => {
  apps = [phone({ version: '2.9.10', update: '3.0.0' })];
  await show();
  const close = [...host.querySelectorAll('button')].find((b) => b.textContent === en['common.dismiss']);
  await act(async () => close!.click());
  expect(host.textContent).toBe('');

  act(() => root.unmount());
  root = createRoot(host);
  apps = [phone({ version: '2.9.9', update: '3.0.0' })];
  await show();
  expect(host.textContent).toContain('Pixel 8');
});
