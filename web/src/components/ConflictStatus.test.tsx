// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it } from 'vitest';

import type { Task } from '../lib/api';
import { COLUMN_BY_ID, type CellContext } from './columns';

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
});

const task = (over: Partial<Task> = {}): Task => ({
  id: 'a',
  url: 'https://files.example/Handbuch.pdf',
  name: 'Handbuch.pdf',
  package: 'Handbuch',
  resolver: 'direct',
  size: 1000,
  loaded: 0,
  speed: 0,
  status: 'queued',
  createdAt: '2026-12-18T10:12:00Z',
  priority: 0,
  position: 0,
  enabled: true,
  ...over,
});

const ctx: CellContext = { t: (key) => key, base: '/api', profile: 'downloads' };

function statusCell(t: Task) {
  act(() => root.render(<>{COLUMN_BY_ID.get('status')?.render(t, ctx)}</>));
  return host;
}

it('marks a download that waits on a file already in its folder with the conflict glyph', () => {
  const cell = statusCell(
    task({ waiting: 'conflict', conflict: { path: '/downloads/Handbuch.pdf', size: 900, modified: '2026-12-07T21:41:00Z' } }),
  );
  expect(cell.textContent).toContain('task.waiting.conflict');
  expect(cell.querySelector('[data-waiting="conflict"]')).not.toBeNull();
});

it('leaves the glyph off a download that waits for anything else', () => {
  const cell = statusCell(task({ waiting: 'host' }));
  expect(cell.textContent).toContain('task.waiting.host');
  expect(cell.querySelector('[data-waiting]')).toBeNull();
});
