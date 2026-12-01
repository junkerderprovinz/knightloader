// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { ToastProvider } from '../lib/toast';
import { useStartTasks } from '../lib/useStartTasks';
import { OfflineQuestionProvider } from './OfflineQuestion';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let starts: Record<string, unknown>[];
let answers: Record<string, unknown>[];

const result = (fields: Record<string, number>) => ({
  started: 0,
  skipped: 0,
  disabled: 0,
  released: false,
  blocked: false,
  ask: 0,
  others: 0,
  offlineLeft: 0,
  offlineRemoved: 0,
  ...fields,
});

beforeEach(() => {
  starts = [];
  answers = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      let body: unknown = {};
      if (String(url).endsWith('/tasks/start')) {
        starts.push(JSON.parse(String(init?.body ?? '{}')));
        body = answers.shift() ?? result({});
      }
      return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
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

let started: boolean | undefined;

function StartAll() {
  const start = useStartTasks();
  return (
    <button type="button" id="start-all" onClick={() => void start([]).then((v) => (started = v))}>
      start
    </button>
  );
}

async function press(withQuestion = true) {
  started = undefined;
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          {withQuestion ? (
            <OfflineQuestionProvider>
              <StartAll />
            </OfflineQuestionProvider>
          ) : (
            <StartAll />
          )}
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  await act(async () => document.querySelector<HTMLButtonElement>('#start-all')!.click());
}

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');

function buttonNamed(words: string): HTMLButtonElement {
  const found = [...dialog()!.querySelectorAll('button')].find(
    (b) => b.textContent?.includes(words) || b.getAttribute('aria-label') === words || b.title === words,
  );
  if (!found) throw new Error(`no button "${words}" in ${dialog()!.textContent}`);
  return found;
}

async function choose(words: string) {
  await act(async () => buttonNamed(words).click());
}

it('asks before offline links move and says how many there are', async () => {
  answers.push(result({ ask: 2, others: 3 }));
  await press();

  expect(starts).toEqual([{ ids: [], offline: 'ask' }]);
  expect(dialog()).not.toBeNull();
  expect(dialog()!.textContent).toContain(en['collector.offlineAsk.body'].replace('{n}', '2'));
  expect(dialog()!.textContent).toContain(en['collector.offlineAsk.others']);
});

it('leaves the offline links in the link collector unless somebody chooses otherwise', async () => {
  answers.push(result({ ask: 1, others: 1 }));
  await press();

  expect(document.activeElement).toBe(buttonNamed(en['settings.downloads.offline.exclude']));
});

it('starts the offline links along with the others on Move them too', async () => {
  answers.push(result({ ask: 2, others: 3 }), result({ started: 5 }));
  await press();
  await choose(en['settings.downloads.offline.include']);

  expect(starts[1]).toEqual({ ids: [], offline: 'include', remember: false });
  expect(dialog()).toBeNull();
  expect(started).toBe(true);
});

it('starts only the others when the offline links stay', async () => {
  answers.push(result({ ask: 2, others: 3 }), result({ started: 3, offlineLeft: 2 }));
  await press();
  await choose(en['settings.downloads.offline.exclude']);

  expect(starts[1]).toEqual({ ids: [], offline: 'exclude', remember: false });
});

it('starts nothing when the question is cancelled', async () => {
  answers.push(result({ ask: 2, others: 3 }));
  await press();
  await choose(en['common.cancel']);

  expect(starts).toHaveLength(1);
  expect(dialog()).toBeNull();
  expect(started).toBe(false);
});

it('keeps the answer as the setting when the question should not come again', async () => {
  answers.push(result({ ask: 1, others: 0 }), result({ offlineLeft: 1 }));
  await press();
  await act(async () => dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click());
  await choose(en['settings.downloads.offline.exclude']);

  expect(starts[1]).toEqual({ ids: [], offline: 'exclude', remember: true });
});

it('does not promise other links when every link is offline', async () => {
  answers.push(result({ ask: 1, others: 0 }));
  await press();

  expect(dialog()!.textContent).not.toContain(en['collector.offlineAsk.others']);
});

it('starts without a question where none can be shown', async () => {
  answers.push(result({ started: 1, offlineLeft: 1 }));
  await press(false);

  expect(starts).toEqual([{ ids: [] }]);
  expect(dialog()).toBeNull();
});

it('says how many offline links stayed in the link collector', async () => {
  answers.push(result({ started: 3, offlineLeft: 2 }));
  await press(false);

  expect(document.body.textContent).toContain(
    en['collector.toastStartedOfflineLeft'].replace('{n}', '3').replace('{offline}', '2'),
  );
});
