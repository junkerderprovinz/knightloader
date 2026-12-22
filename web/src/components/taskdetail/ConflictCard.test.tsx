// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { FileConflict, Task } from '../../lib/api';
import { I18nProvider } from '../../lib/i18n';
import { en } from '../../lib/locales/en';
import { ToastProvider } from '../../lib/toast';
import { ConflictCard } from './ConflictCard';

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

const waiting = {
  id: 't1',
  url: 'https://files.example/Handbuch.pdf',
  name: 'Handbuch.pdf',
  package: 'Handbuch',
  resolver: 'direct',
  status: 'queued',
  waiting: 'conflict',
  size: 19_100_000,
  loaded: 0,
  enabled: true,
  createdAt: '2026-12-18T10:12:00Z',
} as unknown as Task;

const inTheWay: FileConflict = {
  path: '/downloads/Handbuch.pdf',
  size: 18_400_000,
  modified: '2026-12-07T21:41:00Z',
  bothName: 'Handbuch (2).pdf',
};

function show(task: Task, conflict: FileConflict) {
  act(() =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <ConflictCard task={task} conflict={conflict} base="/api" />
        </ToastProvider>
      </I18nProvider>,
    ),
  );
}

const side = (which: 'left' | 'right') => host.querySelector<HTMLElement>(`[data-glim="ConflictSides"] [data-side="${which}"]`)!;

it("sets the file in the folder beside the new download in GlimStone's conflict sides, each with its own button", () => {
  show(waiting, inTheWay);

  expect(side('left').textContent).toContain(en['conflict.existing']);
  expect(side('left').textContent).toContain('/downloads/');
  expect(side('right').textContent).toContain(en['conflict.incoming']);
  expect(side('right').textContent).toContain('files.example');
  for (const s of [side('left'), side('right')]) {
    expect(s.querySelector('button')?.textContent).toContain(en['conflict.keepThis']);
  }
  expect(host.textContent).toContain('Handbuch (2).pdf');
});

it('lights the newer side and marks the size and the date that differ', () => {
  show(waiting, inTheWay);

  expect(side('right').classList.contains('glim-conflict-side--newer')).toBe(true);
  expect(side('right').textContent).toContain(en['conflict.newer']);
  expect(side('left').textContent).not.toContain(en['conflict.newer']);
  expect(side('left').querySelectorAll('mark')).toHaveLength(2);
});

it('lights the file in the folder when it changed after the link was added', () => {
  show(waiting, { ...inTheWay, modified: '2026-12-18T11:00:00Z' });

  expect(side('left').classList.contains('glim-conflict-side--newer')).toBe(true);
  expect(side('right').classList.contains('glim-conflict-side--newer')).toBe(false);
});

it('sends the answer of the button that was pressed', async () => {
  const fetch = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal('fetch', fetch);
  show(waiting, inTheWay);

  await act(async () => side('right').querySelector('button')!.click());

  expect(fetch).toHaveBeenCalledWith('/api/tasks/t1/conflict', expect.objectContaining({ method: 'POST', body: '{"keep":"new"}' }));
});

it('keeps both files from the button under the two sides', async () => {
  const fetch = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal('fetch', fetch);
  show(waiting, inTheWay);

  const both = host.querySelector<HTMLElement>('.glim-conflict-both button')!;
  expect(both.textContent).toContain(en['settings.archives.collision.rename']);
  await act(async () => both.click());

  expect(fetch).toHaveBeenCalledWith('/api/tasks/t1/conflict', expect.objectContaining({ body: '{"keep":"both"}' }));
});

it('says the size of a download the hoster has not told yet is not known, and marks no difference in it', () => {
  show({ ...waiting, size: 0 } as Task, inTheWay);

  const size = side('right').querySelector('.glim-conflict-unknown');
  expect(size?.textContent).toBe('Not known yet');
  expect(side('left').querySelectorAll('mark')).toHaveLength(1);
});
