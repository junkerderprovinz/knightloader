// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { Instance } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { InstancesSummary } from './InstancesSummary';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

const peer = (name: string) => ({ name, displayName: name }) as Instance;

/** What each instance answers when it is asked for its downloads. */
function answers(by: Record<string, () => Response>) {
  const calls: string[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      calls.push(url);
      const name = Object.keys(by).find((n) => url.includes(`/instances/${n}/`));
      return name ? by[name]() : Response.json([]);
    }),
  );
  return calls;
}

const Where = () => <output>{useLocation().pathname}</output>;
const show = (instances: Instance[]) =>
  act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <InstancesSummary instances={instances} hue={0} />
          <Where />
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
const tone = () => host.querySelector('[data-glim="StatusSummary"]')?.getAttribute('data-tone');

beforeEach(() => {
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

it('says in one line how many of the others are connected and leads to their page', async () => {
  answers({});
  await show([peer('attic'), peer('cellar')]);
  expect(host.querySelector('.glim-status-summary-title')!.textContent).toBe('2 of 2 connected');
  expect(tone()).toBe('ok');
  expect(host.textContent).not.toMatch(/attic|cellar/);

  await act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'All instances')!.click());
  expect(host.querySelector('output')!.textContent).toBe('/instances');
});

it('names only those that are not connected and warns for one that waits', async () => {
  answers({
    attic: () => Response.json({ code: 'memberPending', error: 'waits' }, { status: 403 }),
    barn: () => new Response('', { status: 502 }),
  });
  await show([peer('attic'), peer('barn'), peer('cellar')]);
  expect(host.querySelector('.glim-status-summary-title')!.textContent).toBe('1 of 3 connected');
  expect([...host.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['atticNot approved yet', 'barnNot reachable']);
  expect(tone()).toBe('warn');
});

it('takes an instance that is only away for no fault', async () => {
  answers({ barn: () => new Response('', { status: 502 }) });
  await show([peer('barn')]);
  expect(tone()).toBe('ok');
});

it('stays off the overview of an instance without others', async () => {
  answers({});
  await show([]);
  expect(host.querySelector('.glim-card')).toBeNull();
});

it('goes by the list inside a remote window, where other instances cannot be asked', async () => {
  document.head.innerHTML = `<base href="/remote/${'0a'.repeat(20)}/${'A'.repeat(26)}/">`;
  const calls = answers({});
  await show([peer('attic')]);
  expect(calls).toEqual([]);
  expect(host.textContent).toContain('1 of 1 connected');
});
