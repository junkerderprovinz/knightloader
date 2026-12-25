// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { InstanceCard } from './InstanceCard';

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

it('counts the downloads of an instance and says that it answers', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" />);
  expect(asked).toContain('/api/instances/attic/tasks');
  expect(host.textContent).toContain('Connected');
  expect([...host.querySelectorAll('.glim-instance-figures dt')].map((d) => d.textContent)).toHaveLength(3);
});

it('says under the name what another instance is and runs on, and then its release', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" route="Direct" deployment="container" />);
  expect(asked).toContain('/api/instances/attic/system/about');
  expect(host.querySelector('.glim-eyebrow')?.textContent).toBe('Container · Unraid');
  expect(host.querySelector('.glim-instance-facts')?.textContent).toBe('v3.1.6');
});

it('draws the logo in the ink of its tile', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" />);
  expect(host.querySelector('.glim-instance-mark svg')?.getAttribute('fill')).toBe('currentColor');
  expect(host.querySelector('img')).toBeNull();
});

it('marks the card of the instance being viewed with a badge', async () => {
  await show(<InstanceCard entry="self" name="Cellar" base="/api" local isSelf />);
  expect(host.querySelector('.glim-instance-badges')?.textContent).toContain('This instance');
  expect(host.querySelector('.glim-eyebrow')?.textContent).not.toContain('This instance');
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
    <InstanceCard entry="cellar" name="Cellar" base="/api/instances/cellar" route="Direct" deployment="container" />,
  );
  expect(asked).toEqual([]);
  expect(host.textContent?.match(/Connected/g)).toHaveLength(1);
  expect(host.textContent).not.toContain('Speed');
});
