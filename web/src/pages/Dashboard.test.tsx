// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { showCaptcha } from '../components/CaptchaModal';
import { Sidebar } from '../components/Sidebar';
import {
  fetchAccounts,
  fetchCaptchas,
  fetchHealthReport,
  restartTasks,
  type Account,
  type CaptchaChallenge,
  type HealthReport,
  type Task,
} from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { usePhoneLayout } from '../lib/phoneLayout';
import { writeUIState } from '../lib/uistate';
import { useTasks } from '../lib/useTasks';
import { Dashboard } from './Dashboard';

vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  connectWS: vi.fn(() => () => {}),
  fetchSettings: vi.fn(async () => ({ instanceName: 'Home', speedLimit: 0, diskLowSpace: 10, diskCriticalSpace: 5 })),
  fetchInstances: vi.fn(async () => []),
  fetchCaptchas: vi.fn(async () => []),
  fetchHealthReport: vi.fn(async () => ({ status: 'ok', subsystems: [], volumes: [] })),
  fetchAccounts: vi.fn(async () => []),
  fetchAccountCatalogue: vi.fn(async () => []),
  fetchHosterLogins: vi.fn(async () => []),
  fetchVolumeUsage: vi.fn(async () => ({ used: 0, cap: 0, action: 'report', throttle: 0, periodStart: '', periodEnd: '', reached: false })),
  restartTasks: vi.fn(async () => new Response('{}')),
}));
vi.mock('../lib/useTasks', () => ({ useTasks: vi.fn(() => ({})) }));
vi.mock('../lib/phoneLayout', () => ({
  usePhoneLayout: vi.fn(() => false),
  useTabletLayout: vi.fn(() => false),
  useNarrowBar: vi.fn(() => false),
}));
// The cards that read the server on their own are stood in for by their names.
vi.mock('../components/SpeedGraph', () => ({ SpeedGraph: () => <div>speed graph</div> }));
vi.mock('../components/VolumeCard', () => ({ VolumeCard: () => <div>volume card</div> }));
vi.mock('../components/DiskSpaceTile', () => ({ DiskSpaceTile: () => <div>disk card</div> }));
vi.mock('../components/TorrentCard', () => ({ TorrentCard: () => null }));
vi.mock('../lib/useTransferFlow', () => ({ useTransferFlow: vi.fn(() => ({})) }));
vi.mock('../components/pictures/TransferFlow', () => ({ TransferFlow: () => <div>flow picture</div> }));
vi.mock('../components/InstanceCard', () => ({ InstanceRow: ({ name }: { name: string }) => <div>{name}</div> }));
vi.mock('../components/EventBell', () => ({ EventBell: () => null }));
vi.mock('../components/CaptchaModal', () => ({ showCaptcha: vi.fn() }));

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
// jsdom lays nothing out and has no ResizeObserver, which the width selector
// measures its segments with.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
// The interface state is read and written through the real module.
vi.stubGlobal(
  'fetch',
  vi.fn(async () => new Response('{}')),
);

let root: Root;
let host: HTMLDivElement;

const task = (over: Partial<Task>): Task =>
  ({
    id: 'a',
    url: 'https://files.example/a.zip',
    name: 'a.zip',
    package: '',
    resolver: 'http',
    status: 'done',
    speed: 0,
    loaded: 100,
    size: 100,
    enabled: true,
    nextTry: '0001-01-01T00:00:00Z',
    createdAt: '2026-10-10T10:00:00Z',
    ...over,
  }) as Task;

async function render(withRail = false) {
  await act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          {withRail && <Sidebar />}
          <main>
            <Dashboard />
          </main>
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
}

const main = () => host.querySelector('main')!;
const heading = () => main().querySelector('.glim-status-summary-title')!.textContent;
const detail = () => main().querySelector('.glim-status-summary-detail')!.textContent!;
const summaryTone = () => main().querySelector('[data-glim="StatusSummary"]')!.getAttribute('data-tone');
const needRows = () => [...main().querySelectorAll('.glim-status-summary-need')];
/** The rows of the window a count opens, which stands on the body. */
const windowRows = () => [...document.querySelectorAll<HTMLElement>('[data-need]')];
const button = (text: string, within: Element = main()) =>
  [...within.querySelectorAll('button')].find((b) => (b.textContent || b.getAttribute('aria-label') || '').includes(text));
/** The cards on show, in the order they are drawn, with the columns each takes. */
const cards = () =>
  [...main().querySelectorAll<HTMLElement>('[data-ov-card]')]
    .filter((el) => !el.classList.contains('hidden'))
    .map((el) => [el.dataset.ovCard, el.style.gridColumn] as const);

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.clearAllMocks();
  vi.mocked(useTasks).mockReturnValue({});
  vi.mocked(usePhoneLayout).mockReturnValue(false);
  vi.mocked(fetchCaptchas).mockResolvedValue([]);
  vi.mocked(fetchAccounts).mockResolvedValue([]);
  vi.mocked(fetchHealthReport).mockResolvedValue({ status: 'ok', subsystems: [], volumes: [] } as unknown as HealthReport);
  writeUIState('overview.cards', undefined);
  writeUIState('overview.needsDone', undefined);
});

describe('the head of the overview', () => {
  it('says that nothing is in the list yet', async () => {
    await render();
    expect(heading()).toBe('No downloads yet.');
    expect(needRows()).toHaveLength(0);
  });

  it('says that everything is downloaded only when nothing runs, waits or needs the person', async () => {
    vi.mocked(useTasks).mockReturnValue({ a: task({}) });
    await render();
    expect(heading()).toBe('Everything is downloaded');
  });

  it('counts the running downloads and gives the speed, the time left and the queue', async () => {
    vi.mocked(useTasks).mockReturnValue({
      a: task({ status: 'running', speed: 1000, loaded: 0, size: 60000 }),
      b: task({ id: 'b', status: 'queued', loaded: 0, size: 0 }),
    });
    await render();
    expect(heading()).toBe('1 download is running');
    expect(detail()).toContain('kB/s');
    expect(detail()).toContain('1min left');
    expect(detail()).toContain('1 in the queue');
    expect(summaryTone()).toBe('ok');
  });
});

describe('what needs the person', () => {
  const failed = { a: task({ status: 'error', gaveUp: true, name: 'broken.zip', errorCode: 'gone' }), b: task({ id: 'b' }) };

  it('counts the same in the sentence, on the rows and on the rail', async () => {
    vi.mocked(useTasks).mockReturnValue(failed);
    vi.mocked(fetchHealthReport).mockResolvedValue({
      status: 'failed',
      subsystems: [{ id: 'jd', state: 'failed', remedy: 'jd.unreachable' }],
      volumes: [],
    } as unknown as HealthReport);
    await render(true);
    expect(heading()).toBe('2 things need you');
    expect(needRows().map((row) => row.querySelector('.glim-status-summary-count')!.textContent)).toEqual(['1', '1']);
    expect(summaryTone()).toBe('fail');
    // The rail's badge waits for its count to hold still.
    await vi.waitFor(() => expect(host.querySelector('nav a[href="/"] .kl-count')?.textContent).toBe('2'));
  });

  it('opens the failed downloads from their count and retries one package from its row', async () => {
    vi.mocked(useTasks).mockReturnValue({
      ...failed,
      c: task({ id: 'c', status: 'error', gaveUp: true, package: 'Films' }),
      d: task({ id: 'd', status: 'error', gaveUp: true, package: 'Films' }),
    });
    await render();
    const row = needRows()[0];
    expect(row.querySelector('.glim-status-summary-count')!.textContent).toBe('2');
    expect(row.querySelector('.glim-status-summary-label')!.textContent).toBe('failed downloads');
    expect(windowRows()).toHaveLength(0);
    await act(async () => button('Show', row)!.click());
    const [broken, films] = windowRows();
    expect(broken.textContent).toContain('broken.zip');
    expect(broken.textContent).toContain('The source says this is not there any more.');
    expect(films.textContent).toContain('Films');
    expect(films.textContent).toContain('2 links');
    await act(async () => button('Try again', films)!.click());
    expect(restartTasks).toHaveBeenCalledWith(['c', 'd']);
  });

  it('sets a need aside with Done from its menu, and the counts follow', async () => {
    vi.mocked(useTasks).mockReturnValue(failed);
    await render(true);
    await act(async () => button('Show', needRows()[0])!.click());
    await act(async () => button('More', windowRows()[0])!.click());
    const done = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((b) => b.textContent === 'Done')!;
    await act(async () => done.click());
    expect(windowRows()).toHaveLength(0);
    expect(needRows()).toHaveLength(0);
    expect(heading()).toBe('Everything is downloaded');
    await vi.waitFor(() => expect(host.querySelector('nav a[href="/"] .kl-count')).toBeNull());
  });

  it('says one calm sentence and lists nothing while nothing waits', async () => {
    vi.mocked(useTasks).mockReturnValue({ b: task({ id: 'b' }) });
    await render();
    expect(heading()).toBe('Everything is downloaded');
    expect(needRows()).toHaveLength(0);
    expect(summaryTone()).toBe('ok');
  });

  it('brings a waiting captcha to the front from its row', async () => {
    vi.mocked(fetchCaptchas).mockResolvedValue([
      { id: 'c1', source: 'jd', host: 'files.example', kind: 'image', expiresAt: '0001-01-01T00:00:00Z' } as CaptchaChallenge,
    ]);
    await render();
    expect(heading()).toBe('1 thing needs you');
    expect(needRows()[0].textContent).toContain('captcha to solve');
    expect(summaryTone()).toBe('warn');
    // A captcha cannot be set aside, so its count solves it at once.
    await act(async () => button('Solve')!.click());
    expect(showCaptcha).toHaveBeenCalledWith('c1');
  });

  it('lists an account that stopped working', async () => {
    vi.mocked(fetchAccounts).mockResolvedValue([
      { id: 'x', service: 'realdebrid', account: '', label: '', enabled: true, configured: true, ok: false, detail: 'bad token' } as Account,
    ]);
    await render();
    expect(needRows()[0].textContent).toContain('account to check');
    await act(async () => button('Show', needRows()[0])!.click());
    expect(windowRows()[0].textContent).toContain('realdebrid is not working');
    expect(windowRows()[0].textContent).toContain('bad token');
    expect(button('Open', windowRows()[0])).toBeDefined();
  });
});

describe('the cards of the overview', () => {
  it('opens on the cards that have something to show, each row filled', async () => {
    await render();
    expect(cards()).toEqual([
      ['speed', 'span 6'],
      ['flow', 'span 3'],
      ['recent', 'span 3'],
      ['disk', 'span 6'],
    ]);
  });

  it('hides a card, lists it under the hidden ones and shows it again', async () => {
    await render();
    await act(async () => button('Customize')!.click());
    const recent = main().querySelector('[data-ov-card="recent"]')!;
    await act(async () => button('Hide', recent)!.click());
    expect(cards().map(([id]) => id)).not.toContain('recent');
    await act(async () => button('Recent')!.click());
    expect(cards().map(([id]) => id)).toContain('recent');
  });

  it('keeps a place for a card with nothing to show while the cards are arranged', async () => {
    await render();
    await act(async () => button('Customize')!.click());
    await act(async () => button('Torrents')!.click());
    expect(main().querySelector('[data-ov-card="torrents"]')!.textContent).toContain('Nothing to show right now.');
    await act(async () => button('Done')!.click());
    expect(cards().map(([id]) => id)).not.toContain('torrents');
  });

  it('moves a card and sets its width', async () => {
    await render();
    await act(async () => button('Customize')!.click());
    const disk = main().querySelector('[data-ov-card="disk"]')!;
    await act(async () => button('Move up', disk)!.click());
    expect(cards().map(([id]) => id)).toEqual(['speed', 'flow', 'disk', 'recent']);
    await act(async () => button('⅔', disk)!.click());
    expect(cards().slice(1)).toEqual([
      ['flow', 'span 6'],
      ['disk', 'span 6'],
      ['recent', 'span 6'],
    ]);
  });

  it('goes back to the default arrangement on Reset', async () => {
    await render();
    await act(async () => button('Customize')!.click());
    await act(async () => button('Hide', main().querySelector('[data-ov-card="disk"]')!)!.click());
    await act(async () => button('Reset')!.click());
    expect(cards().map(([id]) => id)).toEqual(['speed', 'flow', 'recent', 'disk']);
  });

  it('keeps one order on a phone', async () => {
    vi.mocked(usePhoneLayout).mockReturnValue(true);
    vi.mocked(useTasks).mockReturnValue({ a: task({ status: 'error', gaveUp: true }) });
    writeUIState('overview.cards', { order: ['disk', 'recent', 'speed'], hidden: [], widths: { disk: 2 } });
    await render();
    expect(cards()).toEqual([
      ['speed', ''],
      ['flow', ''],
      ['recent', ''],
      ['disk', ''],
      ['instances', ''],
      ['volume', ''],
    ]);
  });
});
