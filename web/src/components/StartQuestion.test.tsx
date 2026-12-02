// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { ToastProvider } from '../lib/toast';
import { useStartTasks } from '../lib/useStartTasks';
import { StartQuestionProvider } from './StartQuestion';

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
  askOffline: 0,
  askDupes: 0,
  others: 0,
  offlineLeft: 0,
  offlineRemoved: 0,
  dupesLeft: 0,
  dupesRemoved: 0,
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
            <StartQuestionProvider>
              <StartAll />
            </StartQuestionProvider>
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

function buttonsNamed(words: string): HTMLButtonElement[] {
  return [...dialog()!.querySelectorAll('button')].filter(
    (b) => b.textContent?.trim() === words || b.getAttribute('aria-label') === words || b.title === words,
  );
}

async function press1(words: string, nth = 0) {
  const found = buttonsNamed(words)[nth];
  if (!found) throw new Error(`no button "${words}" in ${dialog()!.textContent}`);
  await act(async () => found.click());
}

const offlineLine = (n: number) => en['collector.startAsk.offline'].replace('{n}', String(n));
const dupesLine = (n: number) => en['collector.startAsk.dupes'].replace('{n}', String(n));

it('asks before offline links move and says how many there are', async () => {
  answers.push(result({ askOffline: 2, others: 3 }));
  await press();

  expect(starts).toEqual([{ ids: [], offline: 'ask', dupes: 'ask' }]);
  expect(dialog()!.textContent).toContain(offlineLine(2));
  expect(dialog()!.textContent).toContain(en['collector.startAsk.others']);
  expect(dialog()!.textContent).not.toContain(dupesLine(0));
});

it('asks about offline links and links you already have in one window', async () => {
  answers.push(result({ askOffline: 1, askDupes: 2, others: 1 }));
  await press();

  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
  expect(dialog()!.textContent).toContain(offlineLine(1));
  expect(dialog()!.textContent).toContain(dupesLine(2));
});

it('leaves the links in the link collector unless somebody chooses otherwise', async () => {
  answers.push(result({ askOffline: 2, askDupes: 1, others: 3 }), result({ started: 3, offlineLeft: 2, dupesLeft: 1 }));
  await press();

  expect(document.activeElement).toBe(buttonsNamed(en['task.start'])[0]);
  await press1(en['task.start']);

  expect(starts[1]).toEqual({ ids: [], offline: 'exclude', dupes: 'exclude', remember: false });
  expect(started).toBe(true);
});

it('moves the offline links too when that is chosen, and answers only what was asked', async () => {
  answers.push(result({ askOffline: 2, others: 3 }), result({ started: 5 }));
  await press();
  await press1(en['settings.downloads.onStart.include']);
  await press1(en['task.start']);

  expect(starts[1]).toEqual({ ids: [], offline: 'include', remember: false });
  expect(dialog()).toBeNull();
});

it('takes a separate answer for each question', async () => {
  answers.push(result({ askOffline: 1, askDupes: 1 }), result({}));
  await press();
  await press1(en['settings.downloads.onStart.include'], 1);
  await press1(en['task.start']);

  expect(starts[1]).toEqual({ ids: [], offline: 'exclude', dupes: 'include', remember: false });
});

it('starts nothing when the question is cancelled', async () => {
  answers.push(result({ askOffline: 2, others: 3 }));
  await press();
  await press1(en['common.cancel']);

  expect(starts).toHaveLength(1);
  expect(dialog()).toBeNull();
  expect(started).toBe(false);
});

it('keeps the answers as the settings when the question should not come again', async () => {
  answers.push(result({ askDupes: 1 }), result({ dupesLeft: 1 }));
  await press();
  await act(async () => dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click());
  await press1(en['task.start']);

  expect(starts[1]).toEqual({ ids: [], dupes: 'exclude', remember: true });
});

it('does not promise other links when nothing else would start', async () => {
  answers.push(result({ askOffline: 1, others: 0 }));
  await press();

  expect(dialog()!.textContent).not.toContain(en['collector.startAsk.others']);
});

it('starts without a question where none can be shown', async () => {
  answers.push(result({ started: 1, offlineLeft: 1 }));
  await press(false);

  expect(starts).toEqual([{ ids: [] }]);
  expect(dialog()).toBeNull();
});

it('says how many links stayed in the link collector', async () => {
  answers.push(result({ started: 3, offlineLeft: 2, dupesLeft: 1 }));
  await press(false);

  expect(document.body.textContent).toContain(
    en['collector.toastStartedLeft'].replace('{n}', '3').replace('{left}', '3'),
  );
});
