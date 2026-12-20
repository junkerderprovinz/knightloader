// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Task } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { ListMenu } from './ListToolbar';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const toasts = vi.hoisted(() => [] as { message: string; tone: string }[]);
vi.mock('../lib/toast', async (importOriginal) => {
  const toast = (message: string, tone: string) => toasts.push({ message, tone });
  return { ...(await importOriginal<typeof import('../lib/toast')>()), useToast: () => ({ toast }) };
});

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  toasts.length = 0;
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) =>
      url.endsWith('/tasks/package')
        ? new Response(JSON.stringify({ error: 'peer not reachable' }), { status: 502 })
        : new Response('[]', { headers: { 'Content-Type': 'application/json' } }),
    ),
  );
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const task = { id: 't1', name: 'film.mkv', status: 'queued', package: 'Films' } as Task;
const click = (text: string) =>
  act(async () =>
    [...document.querySelectorAll<HTMLElement>('button, [role="menuitem"]')]
      .find((b) => b.textContent?.includes(text))!
      .click(),
  );

describe('moving downloads into a package from the list menu', () => {
  it('says so when the move is refused', async () => {
    await act(async () =>
      root.render(
        <I18nProvider>
          <ListMenu
            anchor={{ x: 10, y: 10 }}
            onClose={() => {}}
            all={[task]}
            selected={new Set([task.id])}
            base="/api/instances/nas"
            removal={{ remove: async () => {}, dialog: null }}
            queue={{ choices: [], stopMark: '', mark: async () => {} }}
          />
        </I18nProvider>,
      ),
    );
    await click('Move to a package');
    await click('Merge into one package');
    await vi.waitFor(() =>
      expect(toasts).toEqual([{ message: 'That did not work: peer not reachable', tone: 'fail' }]),
    );
  });
});
