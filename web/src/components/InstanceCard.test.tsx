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
      return new Response('[]', { headers: { 'Content-Type': 'application/json' } });
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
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

it('names the kind of another instance once, by its badge', async () => {
  await show(<InstanceCard entry="attic" name="Attic" base="/api/instances/attic" route="Direct" deployment="container" />);
  expect(host.querySelector('[data-new="instance-kind"]')).not.toBeNull();
  expect(host.textContent).toContain('Direct');
  expect(host.textContent).not.toContain('Container');
});

it('lines up Details, Remove and Open at the end of the row', async () => {
  await show(
    <InstanceCard entry="attic" name="Attic" base="/api/instances/attic" route="Direct" onOpen={() => {}} onRemove={() => {}} />,
  );
  expect([...host.querySelectorAll('button')].map((b) => b.textContent?.trim()).filter(Boolean)).toEqual(['Details', 'Remove', 'Open']);
});
