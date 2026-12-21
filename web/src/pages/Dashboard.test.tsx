// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { showCaptcha } from '../components/CaptchaModal';
import { Sidebar } from '../components/Sidebar';
import {
  deleteTasks,
  diskWeight,
  fetchAccounts,
  fetchCaptchas,
  fetchHealthReport,
  fetchHistory,
  fetchVolumeCurve,
  restartTasks,
  type Account,
  type CaptchaChallenge,
  type HealthReport,
  type HistoryEntry,
  type Task,
  type VolumeCurve,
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
  fetchHistory: vi.fn(async () => []),
  fetchVolumeCurve: vi.fn(async () => ({ unit: 'day', buckets: [], timeZone: 'UTC', trimmed: false })),
  fetchDiskSpace: vi.fn(async () => ({
    volumes: [{ role: 'downloads', dir: '/mnt/user/downloads', known: true, free: 1.8e12, used: 0, total: 4e12, tasks: 0, queued: 0 }],
    truncated: false,
  })),
  restartTasks: vi.fn(async () => new Response('{}')),
  deleteTasks: vi.fn(async () => ({ count: 2, undo: 'u1', undoMs: 10000 })),
  diskWeight: vi.fn(async () => ({ files: 0, bytes: 0 })),
}));
vi.mock('../lib/useTasks', () => ({ useTasks: vi.fn(() => ({})) }));
vi.mock('../lib/phoneLayout', () => ({
  usePhoneLayout: vi.fn(() => false),
  useTabletLayout: vi.fn(() => false),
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

/** A moment today or yesterday at the given hour, in the reader's own calendar. */
const at = (daysBack: number, hour: number) => {
  const d = new Date();
  d.setDate(d.getDate() - daysBack);
  d.setHours(hour, 0, 0, 0);
  return d.toISOString();
};
const today = (hour: number) => at(0, hour);
const yesterday = (hour: number) => at(1, hour);

const finished = (id: string, when: string, over: Partial<HistoryEntry> = {}): HistoryEntry => ({
  taskId: id,
  url: `https://files.example/${id}.bin`,
  name: `${id}.bin`,
  size: 1000,
  createdAt: when,
  finishedAt: when,
  ...over,
});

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
/** GlimStone's tiles beside the head's sentence, each read as its figure, label and action. */
const tiles = () => [...main().querySelectorAll<HTMLElement>('[data-testid="overview-head"] .glim-status-summary-tiles > li')];
const tileTexts = () => tiles().map((li) => li.textContent);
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
  vi.mocked(fetchHistory).mockResolvedValue([]);
  writeUIState('overview.cards', undefined);
  writeUIState('overview.needsDone', undefined);
});

describe('the head of the overview', () => {
  it('says that nothing is in the list yet', async () => {
    await render();
    expect(heading()).toBe('No downloads yet.');
    expect(summaryTone()).toBe('ok');
  });

  it('says that everything is downloaded only when nothing runs, waits or needs the person', async () => {
    vi.mocked(useTasks).mockReturnValue({ a: task({}) });
    await render();
    expect(heading()).toBe('All is well');
    expect(detail()).toBe('Everything is downloaded');
    expect(summaryTone()).toBe('ok');
  });

  it('counts the running downloads and gives the speed, the time left and the queue', async () => {
    vi.mocked(useTasks).mockReturnValue({
      a: task({ status: 'running', speed: 2048, loaded: 0, size: 120 * 1024 }),
      b: task({ id: 'b', status: 'queued', loaded: 0, size: 0 }),
    });
    await render();
    expect(heading()).toBe('All is well');
    expect(detail()).toContain('1 download is running');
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
      subsystems: [{ id: 'store', state: 'failed', remedy: 'store.failed' }],
      volumes: [],
    } as unknown as HealthReport);
    await render(true);
    expect(heading()).toBe('Waiting for you');
    expect(tileTexts()).toEqual(['1FailedShow', '1HealthShow']);
    expect(summaryTone()).toBe('fail');
    // The rail's badge waits for its count to hold still.
    await vi.waitFor(() => expect(host.querySelector('nav a[href="/"] .kl-count')?.textContent).toBe('2'));
  });

  it('opens a window of needs wide enough for a reason beside its buttons', async () => {
    vi.mocked(useTasks).mockReturnValue(failed);
    await render();
    await act(async () => button('Show', tiles()[0])!.click());
    expect(document.querySelector('[role="dialog"]')!.classList).toContain('max-w-3xl');
  });

  it('opens the failed downloads from their count and retries one package from its row', async () => {
    vi.mocked(useTasks).mockReturnValue({
      ...failed,
      c: task({ id: 'c', status: 'error', gaveUp: true, package: 'Films' }),
      d: task({ id: 'd', status: 'error', gaveUp: true, package: 'Films' }),
    });
    await render();
    const row = tiles()[0];
    expect(row.textContent).toBe('2FailedShow');
    expect(row.querySelector('.glim-status-tile')!.getAttribute('data-tone')).toBe('fail');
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

  it('removes a failed package from its row, beside More, the way the download list does', async () => {
    vi.mocked(useTasks).mockReturnValue({
      c: task({ id: 'c', status: 'error', gaveUp: true, package: 'Films' }),
      d: task({ id: 'd', status: 'error', gaveUp: true, package: 'Films' }),
    });
    await render();
    await act(async () => button('Show', tiles()[0])!.click());
    const end = windowRows()[0].querySelector('.glim-list-row-end')!;
    const labels = [...end.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') || b.textContent);
    expect(labels.indexOf('Remove')).toBe(labels.indexOf('More') + 1);
    await act(async () => button('Remove', windowRows()[0])!.click());
    expect(deleteTasks).toHaveBeenCalledWith(['c', 'd'], false, '/api');
  });

  it('asks about a failed package whose files are still on disk before it removes it', async () => {
    vi.mocked(diskWeight).mockResolvedValueOnce({ files: 2, bytes: 1024 ** 3 });
    vi.mocked(useTasks).mockReturnValue({
      c: task({ id: 'c', status: 'error', gaveUp: true, package: 'Films' }),
      d: task({ id: 'd', status: 'error', gaveUp: true, package: 'Films' }),
    });
    await render();
    await act(async () => button('Show', tiles()[0])!.click());
    await act(async () => button('Remove', windowRows()[0])!.click());
    expect(deleteTasks).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain('2 file(s) are still on disk (1 GB).');
    await act(async () => button('Only from the list', document.body)!.click());
    expect(deleteTasks).toHaveBeenCalledWith(['c', 'd'], false, '/api');
  });

  it('offers no Remove on a need that is no download', async () => {
    vi.mocked(fetchAccounts).mockResolvedValue([
      { id: 'x', service: 'realdebrid', account: '', label: '', enabled: true, configured: true, ok: false, detail: 'bad token' } as Account,
    ]);
    await render();
    await act(async () => button('Check', tiles()[0])!.click());
    expect(button('Remove', windowRows()[0])).toBeUndefined();
  });

  it('sets a need aside with Done from its menu, and the counts follow', async () => {
    vi.mocked(useTasks).mockReturnValue(failed);
    await render(true);
    await act(async () => button('Show', tiles()[0])!.click());
    await act(async () => button('More', windowRows()[0])!.click());
    const done = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((b) => b.textContent === 'Done')!;
    await act(async () => done.click());
    expect(windowRows()).toHaveLength(0);
    expect(heading()).toBe('All is well');
    expect(tileTexts().some((text) => text?.includes('Failed'))).toBe(false);
    await vi.waitFor(() => expect(host.querySelector('nav a[href="/"] .kl-count')).toBeNull());
  });

  it('turns green with what finished today and the room left once nothing waits', async () => {
    vi.mocked(useTasks).mockReturnValue({ b: task({ id: 'b' }) });
    vi.mocked(fetchHistory).mockResolvedValue([finished('h1', today(9)), finished('h2', today(10)), finished('h3', yesterday(22))]);
    await render();
    expect(heading()).toBe('All is well');
    expect(summaryTone()).toBe('ok');
    expect(tileTexts()).toEqual(['2Done todayShow', '1.6 TBFree on diskdownloads']);
  });

  it('brings a waiting captcha to the front from its row', async () => {
    vi.mocked(fetchCaptchas).mockResolvedValue([
      { id: 'c1', source: 'knightloader', host: 'files.example', kind: 'image', expiresAt: '0001-01-01T00:00:00Z' } as CaptchaChallenge,
    ]);
    await render();
    expect(heading()).toBe('Waiting for you');
    expect(tileTexts()).toEqual(['1CaptchaSolve']);
    expect(summaryTone()).toBe('warn');
    // A captcha cannot be set aside, so its count solves it at once.
    await act(async () => button('Solve')!.click());
    expect(showCaptcha).toHaveBeenCalledWith('c1');
  });

  it('shows a download that waits for a choice about a file already in the folder', async () => {
    vi.mocked(useTasks).mockReturnValue({
      a: task({
        status: 'queued',
        waiting: 'conflict',
        conflict: { path: '/downloads/a.zip', size: 100, modified: '2026-10-10T10:00:00Z', bothName: 'a (1).zip' },
      }),
    });
    await render();
    expect(heading()).toBe('Waiting for you');
    expect(tileTexts()).toEqual(['1Already in the folderShow']);
  });

  it('shows the three most pressing things as tiles and counts the rest in the line', async () => {
    vi.mocked(useTasks).mockReturnValue({
      a: task({ status: 'error', gaveUp: true }),
      b: task({ id: 'b', unpack: 'password', name: 'locked.rar' }),
    });
    vi.mocked(fetchCaptchas).mockResolvedValue([
      { id: 'c1', source: 'knightloader', host: 'files.example', kind: 'image', expiresAt: '0001-01-01T00:00:00Z' } as CaptchaChallenge,
    ]);
    vi.mocked(fetchAccounts).mockResolvedValue([
      { id: 'x', service: 'realdebrid', account: '', label: '', enabled: true, configured: true, ok: false, detail: 'bad token' } as Account,
    ]);
    await render();
    expect(heading()).toBe('Waiting for you');
    expect(summaryTone()).toBe('fail');
    expect(tileTexts()).toEqual(['1FailedShow', '1CaptchaSolve', '1ArchiveEnter password']);
    expect(detail()).toContain('1 more thing waits');
  });

  it('lists an account that stopped working', async () => {
    vi.mocked(fetchAccounts).mockResolvedValue([
      { id: 'x', service: 'realdebrid', account: '', label: '', enabled: true, configured: true, ok: false, detail: 'bad token' } as Account,
    ]);
    await render();
    expect(tileTexts()).toEqual(['1AccountsCheck']);
    await act(async () => button('Check', tiles()[0])!.click());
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
    await act(async () => button('History')!.click());
    expect(cards().map(([id]) => id)).toContain('recent');
  });

  it('keeps a place for a card with nothing to show while the cards are arranged', async () => {
    await render();
    await act(async () => button('Customize')!.click());
    await act(async () => button('Torrents')!.click());
    expect(main().querySelector('[data-ov-card="torrents"]')!.textContent).toContain('Nothing to show right now.');
    // The head's "Done today" tile says Done too, so the arranging is ended by its own switch.
    await act(async () => main().querySelector<HTMLElement>('[data-new="overview-customize"]')!.click());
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

describe('the history of the overview', () => {
  const day = (name: string) =>
    [...main().querySelectorAll<HTMLElement>('[data-glim="RunDays"] .glim-run-day')].find(
      (el) => el.querySelector('.glim-run-day-name')!.textContent === name,
    )!;
  const states = (el: HTMLElement) => [...el.querySelectorAll<HTMLElement>('.glim-run-row-dot')].map((dot) => dot.dataset.state);

  it("sorts the downloads into GlimStone's run days under the band of the month", async () => {
    vi.mocked(useTasks).mockReturnValue({
      gone: task({ id: 'gone', status: 'error', gaveUp: true, name: 'concert.mkv', errorCode: 'gone', changedAt: today(10) }),
    });
    vi.mocked(fetchHistory).mockResolvedValue([
      finished('p1', today(11), { package: 'Holiday photos', unpack: 'done' }),
      finished('p2', today(11), { package: 'Holiday photos', unpack: 'done' }),
      finished('q1', today(9)),
      finished('q2', today(8)),
      finished('iso', yesterday(22), { unpack: 'password', name: 'distro.iso' }),
      finished('q3', yesterday(20)),
    ]);
    vi.mocked(fetchVolumeCurve).mockResolvedValue({
      unit: 'day',
      buckets: [
        { key: 'a', bytes: 5000, count: 5, unsized: 0, byHost: null, byResolver: null },
        { key: 'b', bytes: 2000, count: 2, unsized: 0, byHost: null, byResolver: null },
      ],
      timeZone: 'UTC',
      trimmed: false,
    } as VolumeCurve);
    await render();

    const band = main().querySelector('[data-glim="RunsBand"]')!;
    expect(band.textContent).toContain('8 downloads in the last 30 days');
    expect(band.textContent).toContain('1 of them failed');
    expect(band.querySelectorAll('.glim-runs-band-day')).toHaveLength(30);

    const first = day('Today');
    expect(first.querySelector('.glim-run-day-total')!.textContent).toBe('4 downloads');
    expect(states(first)).toEqual(['ok', 'fail', 'ok', 'ok']);
    expect(first.textContent).toContain('Holiday photos');
    expect(first.textContent).toContain('2 files');
    expect(first.textContent).toContain('unpacked');
    expect(first.querySelector('.glim-run-row-failure')!.textContent).toBe('The source says this is not there any more.');

    const before = day('Yesterday');
    expect(states(before)).toEqual(['warn', 'ok']);
    expect(before.querySelector('.glim-run-part--warn')!.textContent).toBe('Needs a password');
  });

  it('folds the plain downloads of a busy day into one line that opens on a click', async () => {
    vi.mocked(fetchHistory).mockResolvedValue(Array.from({ length: 6 }, (_, i) => finished(`q${i}`, today(9))));
    await render();
    const first = day('Today');
    expect(first.textContent).toContain('6 downloads, nothing to note');
    expect(states(first)).toEqual([]);
    await act(async () => button('Show', first)!.click());
    expect(states(first)).toHaveLength(6);
    expect(first.textContent).toContain('q1.bin');
  });

  it('keeps today at the top when nothing has finished yet', async () => {
    vi.mocked(fetchHistory).mockResolvedValue([finished('q3', yesterday(20))]);
    await render();
    expect(day('Today').querySelector('.glim-run-day-empty')!.textContent).toBe('Nothing has finished today yet.');
  });
});
