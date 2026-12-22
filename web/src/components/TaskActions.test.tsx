// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Task } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { TaskActions } from './TaskList';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const task = (over: Partial<Task> = {}): Task => ({
  id: 'a',
  url: 'https://files.example/a',
  name: 'a.zip',
  package: '',
  resolver: 'direct',
  size: 1000,
  loaded: 0,
  speed: 0,
  status: 'collected',
  createdAt: '2026-09-24T12:00:00Z',
  priority: 0,
  position: 0,
  enabled: true,
  ...over,
});

function answer(response: () => Response) {
  vi.stubGlobal('fetch', vi.fn(async () => response()));
}

async function press(t: Task, label: string) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <TaskActions task={t} base="/api/instances/cellar" current />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const badge = host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
  await act(async () => badge.click());
  return document.body.textContent;
}

describe('a row badge', () => {
  it('says why Start started nothing', async () => {
    answer(() => Response.json({ started: 0, skipped: 0, disabled: 1, released: false, blocked: false }));
    expect(await press(task({ enabled: false }), 'Start')).toContain('1 links are disabled and were not started.');
  });

  it('says a schedule is holding the queue', async () => {
    answer(() => Response.json({ started: 1, skipped: 0, released: false, blocked: true }));
    expect(await press(task(), 'Start')).toContain('A schedule is holding the queue.');
  });

  it('says why a pause, a resume or a removal was refused', async () => {
    for (const [status, label] of [
      ['running', 'Pause'],
      ['paused', 'Resume'],
      ['done', 'Reset'],
    ] as const) {
      answer(() => new Response('the instance cellar is not connected', { status: 502 }));
      expect(await press(task({ status }), label)).toContain('That did not work: the instance cellar is not connected');
      act(() => root.unmount());
      root = createRoot(host);
    }
  });
});

async function draw(t: Task, onRemove?: (ids: string[]) => void) {
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <TaskActions task={t} base="/api/instances/cellar" current onRemove={onRemove} />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  return Array.from(host.querySelectorAll('button'), (b) => b.getAttribute('aria-label'));
}

describe('the actions of a row', () => {
  it('are More and the one step its state asks for, the step last and always in view', async () => {
    for (const [status, action] of [
      ['collected', 'Start'],
      ['running', 'Pause'],
      ['paused', 'Resume'],
      ['done', 'Reset'],
      ['error', 'Reset'],
    ] as const) {
      expect(await draw(task({ status })), status).toEqual(['More', action]);
    }
  });

  it('keep only More while nothing is the step to take', async () => {
    expect(await draw(task({ status: 'queued' }))).toEqual(['More']);
  });

  it('open the row menu from More, under the button', async () => {
    await draw(task({ status: 'running' }));
    const asked: MouseEvent[] = [];
    host.addEventListener('contextmenu', (e) => asked.push(e as MouseEvent));
    const more = host.querySelector<HTMLButtonElement>('button[aria-label="More"]')!;
    await act(async () => more.click());
    expect(asked).toHaveLength(1);
    expect(asked[0].target).toBe(more);
    expect(more.getAttribute('aria-haspopup')).toBe('menu');
  });

  it('keep Remove in view between More and the step where the list can remove', async () => {
    const removed: string[][] = [];
    expect(await draw(task({ status: 'running' }), (ids) => removed.push(ids))).toEqual(['More', 'Remove', 'Pause']);
    expect(await draw(task({ status: 'queued' }), (ids) => removed.push(ids))).toEqual(['More', 'Remove']);
    const remove = host.querySelector<HTMLButtonElement>('button[aria-label="Remove"]')!;
    await act(async () => remove.click());
    expect(removed).toEqual([['a']]);
  });
});
