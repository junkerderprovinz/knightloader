// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { InstanceCard, InstanceRow } from './InstanceCard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let asked: string[];

beforeEach(() => {
  asked = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      asked.push(url);
      const body = url.endsWith('/system/about') ? JSON.stringify({ kind: 'container', system: 'Unraid', version: 'v3.1.6' }) : '[]';
      return new Response(body, { headers: { 'Content-Type': 'application/json' } });
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  document.head.innerHTML = '';
  vi.unstubAllGlobals();
});

const show = (row: ReactNode) => act(async () => root.render(<I18nProvider>{row}</I18nProvider>));

it('does not poll the task list for the row of this instance', async () => {
  await show(<InstanceRow name="Cellar" base="/api" local />);
  expect(host.textContent).toContain('Connected');
  expect(asked.filter((url) => url.endsWith('/tasks'))).toEqual([]);
});

it('polls a peer to tell whether it answers', async () => {
  await show(<InstanceRow name="Attic" base="/api/instances/attic" />);
  expect(asked).toContain('/api/instances/attic/tasks');
  expect(host.textContent).toContain('Connected');
});

it('says under the name what another instance runs on, what it is and its release', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" route="Direct" deployment="container" />);
  expect(asked).toContain('/api/instances/attic/system/about');
  expect(host.textContent).toContain('Unraid · Container · v3.1.6');
});

it('names the way to another instance in the badge beside its state', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" route="Yggdrasil" deployment="container" />);
  expect(host.querySelector('[data-new="instance-route"]')?.textContent).toBe('Yggdrasil');
  expect(host.querySelector('[data-new="instance-kind"]')).toBeNull();
});

it('lines up Details, Remove and Open at the end of the row', async () => {
  await show(
    <InstanceCard
      entry="attic"
      name="Attic"
      base="/api/instances/attic"
      route="Direct"
      onOpen={() => {}}
      removal={{ kind: 'member', id: 'attic', name: 'Attic' }}
      onRemoved={() => {}}
    />,
  );
  expect([...host.querySelectorAll('button')].map((b) => b.textContent?.trim()).filter(Boolean)).toEqual(['Details', 'Remove', 'Open']);
});

it('goes by the list inside a remote window, where other instances cannot be asked', async () => {
  document.head.innerHTML = `<base href="/remote/${'0a'.repeat(20)}/${'A'.repeat(26)}/">`;
  await show(
    <>
      <InstanceRow name="Attic" base="/api/instances/attic" />
      <InstanceCard entry="cellar" name="Cellar" base="/api/instances/cellar" route="Direct" deployment="container" />
    </>,
  );
  expect(asked).toEqual([]);
  expect(host.textContent?.match(/Connected/g)).toHaveLength(2);
  expect(host.textContent).not.toContain('Speed');
});
