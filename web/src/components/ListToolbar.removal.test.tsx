// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ToastProvider } from '../lib/toast';
import { useCleanup, useRemoval } from './ListToolbar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
/** What the server says is still on disk of the downloads a removal takes. */
let weight: Response;

const answer = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const fetchMock = vi.fn((url: string, init?: RequestInit) => {
  if (url.endsWith('/tasks/disk-weight')) return Promise.resolve(weight);
  if (url.includes('/cleanup/') && init?.method !== 'POST')
    return Promise.resolve(answer({ ids: ['t1', 't2'], count: 2, digest: 'seen' }));
  if (url.includes('/tasks/delete') || url.includes('/cleanup/'))
    return Promise.resolve(answer({ ids: ['t1'], count: 1, undo: 'token', undoMs: 30000 }));
  return Promise.resolve(answer({}));
});

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  weight = answer({ files: 2, bytes: 3 * 1024 ** 3 });
  fetchMock.mockClear();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

function Removal({ ids, base, drawn }: { ids: string[]; base: string; drawn?: ReadonlySet<string> }) {
  const removal = useRemoval({ selected: new Set(ids), base, drawn, onDone: () => {} });
  return (
    <>
      <button type="button" data-remove onClick={() => void removal.remove(ids)} />
      <button type="button" data-files onClick={() => void removal.remove(ids, true)} />
      {removal.dialog}
    </>
  );
}

function Cleanup() {
  const cleanup = useCleanup();
  return (
    <>
      <button type="button" data-finished onClick={() => void cleanup.preview('finished')} />
      <button type="button" data-offline onClick={() => void cleanup.preview('offline')} />
      {cleanup.dialog}
    </>
  );
}

const show = (what: ReactNode) =>
  act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>{what}</ToastProvider>
      </I18nProvider>,
    ),
  );
const list = (more: { base?: string; drawn?: ReadonlySet<string> } = {}) =>
  show(<Removal ids={['t1', 't2']} base="/api" {...more} />);

const press = (what: string) => act(async () => host.querySelector<HTMLButtonElement>(`[data-${what}]`)!.click());
const key = (shiftKey = false) =>
  act(async () =>
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', shiftKey, bubbles: true })),
  );
const dialog = () => document.body.querySelector('[role="dialog"]');
const button = (label: string) =>
  [...(dialog()?.querySelectorAll('button') ?? [])].find((b) => b.textContent === label);

const ONLY_LIST = 'Only from the list';
const FILES_TOO = 'Delete the files too';

/** The bodies sent to the routes that remove something. */
const removals = () =>
  fetchMock.mock.calls
    .filter(([url, init]) => init?.method === 'POST' && (url.includes('/tasks/delete') || url.includes('/cleanup/')))
    .map(([, init]) => JSON.parse(String(init?.body)));

describe('removing downloads', () => {
  it('asks with the number of files and their size while they are on disk', async () => {
    await list();
    await press('remove');
    expect(dialog()?.textContent).toContain('2 file(s) are still on disk (3 GB).');
    expect(button(ONLY_LIST)).toBeDefined();
    expect(button(FILES_TOO)).toBeDefined();
    expect(removals()).toHaveLength(0);
    const asked = fetchMock.mock.calls.find(([url]) => url.endsWith('/tasks/disk-weight'));
    expect(JSON.parse(String(asked?.[1]?.body))).toEqual({ ids: ['t1', 't2'] });
  });

  it('takes them off the list at once, with an undo, when no file is left', async () => {
    weight = answer({ files: 0, bytes: 0 });
    await list();
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], files: false }]);
    expect(document.body.textContent).toContain('Undo');
  });

  it('keeps the files for the answer that names the list alone', async () => {
    await list();
    await press('remove');
    await act(async () => button(ONLY_LIST)!.click());
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], files: false }]);
  });

  it('deletes the files on the second press of the other answer', async () => {
    await list();
    await press('remove');
    const erase = button(FILES_TOO)!;
    await act(async () => erase.click());
    expect(removals()).toHaveLength(0);
    await act(async () => erase.click());
    expect(removals()).toEqual([{ ids: ['t1', 't2'], files: true }]);
  });

  it('asks on Delete too', async () => {
    await list();
    await key();
    expect(dialog()).not.toBeNull();
    expect(removals()).toHaveLength(0);
  });

  it('offers only the files answer on Shift+Delete, which already chose it', async () => {
    await list();
    await key(true);
    expect(button(FILES_TOO)).toBeDefined();
    expect(button(ONLY_LIST)).toBeUndefined();
  });

  it('leaves the selection alone on Delete while a window is open over the list', async () => {
    await list();
    await press('remove');
    await key();
    expect(removals()).toHaveLength(0);
  });

  it('removes nothing when the server cannot say what is on disk', async () => {
    weight = answer({ error: 'broken' }, 500);
    await list();
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toHaveLength(0);
  });

  it('asks nothing on another instance, which keeps its files from this one', async () => {
    await list({ base: '/api/instances/nas' });
    await press('remove');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ ids: ['t1', 't2'], files: false }]);
  });
});

describe('cleaning up', () => {
  it('asks about the files of finished downloads', async () => {
    await show(<Cleanup />);
    await press('finished');
    expect(dialog()?.textContent).toContain('2 file(s) are still on disk (3 GB).');
    await act(async () => button(ONLY_LIST)!.click());
    expect(removals()).toEqual([{ digest: 'seen', files: false }]);
  });

  it('takes finished downloads off at once, with an undo, when no file is left', async () => {
    weight = answer({ files: 0, bytes: 0 });
    await show(<Cleanup />);
    await press('finished');
    expect(dialog()).toBeNull();
    expect(removals()).toEqual([{ digest: 'seen', files: false }]);
    expect(document.body.textContent).toContain('Undo');
  });

  it('still says what any other clean-up takes when no file is left', async () => {
    weight = answer({ files: 0, bytes: 0 });
    await show(<Cleanup />);
    await press('offline');
    expect(dialog()?.textContent).toContain('2 download(s) will be taken off the list.');
    expect(button(FILES_TOO)).toBeUndefined();
    expect(removals()).toHaveLength(0);
  });
});
