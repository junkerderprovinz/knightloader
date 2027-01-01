// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { COLUMN_BY_ID } from './columns';
import { TaskListCard, type Selection } from './TaskList';

import type { Task } from '../lib/api';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

let root: Root;
let host: HTMLDivElement;

const OPEN = JSON.stringify({ 'list.expanded.downloads': ['show'] });

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async (url: string) =>
        new Response(url.includes('/api/uistate') ? OPEN : '[]', {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
    ),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const task = (id: string): Task => ({
  id,
  url: `https://files.example/${id}`,
  name: `${id}.bin`,
  package: 'show',
  resolver: 'direct',
  size: 1000,
  loaded: 0,
  speed: 0,
  status: 'queued',
  createdAt: '2026-09-24T12:00:00Z',
  priority: 0,
  position: 0,
  enabled: true,
});

const ids = ['a', 'b', 'c', 'd'];

// A page hands the list new functions and a new group each time it renders.
async function show(tasks: Task[], picked: string[] = [], onRemove: (ids: string[]) => void = () => {}) {
  const selection: Selection = { ids: new Set(picked), set: () => {}, toggle: () => {} };
  await act(async () =>
    root.render(
      <TaskListCard
        groups={[['show', [...tasks]]]}
        base="/api"
        title="List"
        selection={selection}
        onRemove={(x) => onRemove(x)}
        onRemovePackage={(x) => onRemove(x)}
      />,
    ),
  );
}

const row = (id: string) => host.querySelector<HTMLElement>(`[data-task-id="${id}"]`)!;

describe('the rows of the list', () => {
  it('draws only the link that changed', async () => {
    const tasks = ids.map(task);
    await show(tasks);
    const name = vi.spyOn(COLUMN_BY_ID.get('name')!, 'render');

    await show(tasks);
    expect(name).not.toHaveBeenCalled();

    await show(tasks.map((x) => (x.id === 'b' ? { ...x, name: 'b again.bin' } : x)));
    expect(name.mock.calls.map(([x]) => x.id)).toEqual(['b']);
    expect(row('b').textContent).toContain('b again');
  });

  it('draws the links a selection gains and loses', async () => {
    const tasks = ids.map(task);
    await show(tasks, ['a']);
    const name = vi.spyOn(COLUMN_BY_ID.get('name')!, 'render');

    await show(tasks, ['c']);
    expect(name.mock.calls.map(([x]) => x.id)).toEqual(['a', 'c']);
    expect(ids.map((id) => row(id).getAttribute('aria-selected'))).toEqual(['false', 'false', 'true', 'false']);
  });

  it('removes a link with the page’s latest answer', async () => {
    const tasks = ids.map(task);
    const first = vi.fn();
    const latest = vi.fn();
    await show(tasks, [], first);
    await show(tasks, [], latest);

    act(() => row('d').querySelector<HTMLButtonElement>('[aria-label="Remove"]')!.click());
    expect(first).not.toHaveBeenCalled();
    expect(latest).toHaveBeenCalledWith(['d']);
  });
});
