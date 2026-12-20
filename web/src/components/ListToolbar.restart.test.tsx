// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Task, TaskStatus } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { ListMenu } from './ListToolbar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
  new Response('[]', { headers: { 'Content-Type': 'application/json' } }),
);

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  fetchMock.mockClear();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const row = (status: TaskStatus) => ({ id: 't1', name: 'film.mkv', status, package: '' }) as Task;

async function openMenu(task: Task) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <ListMenu
            anchor={{ x: 10, y: 10 }}
            onClose={() => {}}
            all={[task]}
            selected={new Set([task.id])}
            base="/api"
            removal={{ remove: async () => {}, dialog: null }}
            queue={{ choices: [], stopMark: '', mark: async () => {} }}
          />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
}

const resetItem = () =>
  [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((b) => b.textContent?.trim() === 'Reset');

describe('the reset entry of the list menu', () => {
  it.each(['queued', 'running', 'paused', 'extracting', 'done', 'error'] as TaskStatus[])(
    'is offered on a download that is %s',
    async (status) => {
      await openMenu(row(status));
      expect(resetItem()).toBeDefined();
    },
  );

  it('is not offered on a link still in the collector', async () => {
    await openMenu(row('collected'));
    expect(resetItem()).toBeUndefined();
  });

  it('resets a waiting download when picked', async () => {
    await openMenu(row('queued'));
    await act(async () => resetItem()!.click());
    const call = fetchMock.mock.calls.find(([url]) => url.endsWith('/tasks/restart'));
    expect(call).toBeDefined();
    expect(JSON.parse(String(call![1]?.body))).toMatchObject({ ids: ['t1'] });
  });
});
