import { describe, expect, it } from 'vitest';

import type { Account, CaptchaChallenge, DiskVolume, HealthReport, HosterLogin, Task, VolumeUsage } from './api';
import { countTasks, headState, needGroups, needsOf, openDownloads, queueFigures, type NeedSources } from './needs';

const NOW = Date.parse('2026-10-10T12:00:00Z');
const DAY = 24 * 60 * 60 * 1000;
const GO_ZERO = '0001-01-01T00:00:00Z';

const task = (over: Partial<Task>): Task =>
  ({
    id: 'a',
    url: 'https://files.example/a.zip',
    name: 'a.zip',
    package: '',
    resolver: 'http',
    status: 'queued',
    size: 100,
    loaded: 0,
    speed: 0,
    enabled: true,
    nextTry: GO_ZERO,
    createdAt: '2026-10-10T10:00:00Z',
    ...over,
  }) as Task;

const volume = (over: Partial<DiskVolume>): DiskVolume => ({
  dir: '/downloads',
  measured: '/downloads',
  exists: true,
  known: true,
  free: 50,
  used: 50,
  total: 100,
  queued: 0,
  tasks: 0,
  role: 'downloads',
  ...over,
});

const health = (over: Partial<HealthReport>): HealthReport =>
  ({ status: 'ok', subsystems: [], volumes: [], halted: false, quiet: false, ...over }) as HealthReport;

const sources = (over: Partial<NeedSources>): NeedSources => ({
  tasks: [],
  captchas: [],
  accounts: [],
  services: [],
  logins: [],
  health: null,
  volume: null,
  diskLow: 0,
  diskStop: 0,
  diskReserve: 0,
  done: new Set(),
  now: NOW,
  ...over,
});

const kinds = (src: Partial<NeedSources>) => needsOf(sources(src)).map((n) => n.kind);

describe('what needs the person', () => {
  it('lists a download that failed for good and leaves one with a retry coming alone', () => {
    const tasks = [
      task({ id: 'dead', status: 'error', gaveUp: true }),
      task({ id: 'spent', status: 'error', retries: 3 }),
      task({ id: 'soon', status: 'error', retries: 1, nextTry: new Date(NOW + 60_000).toISOString() }),
      task({ id: 'off', status: 'error', enabled: false }),
    ];
    const needs = needsOf(sources({ tasks }));
    expect(needs.map((n) => n.key)).toEqual(['failed:dead', 'failed:spent']);
  });

  it('puts the failed links of one package on one row', () => {
    const tasks = [
      task({ id: '1', package: 'Season 1', status: 'error' }),
      task({ id: '2', package: 'Season 1', status: 'error' }),
      task({ id: '3', package: 'Season 2', status: 'error' }),
      task({ id: '4', status: 'error' }),
      task({ id: '5', status: 'error' }),
    ];
    const needs = needsOf(sources({ tasks }));
    expect(needs.map((n) => (n.kind === 'failed' ? n.tasks.map((t) => t.id) : []))).toEqual([['1', '2'], ['3'], ['4'], ['5']]);
  });

  it('lists an archive that did not unpack, and says when it wants a password', () => {
    const needs = needsOf(sources({ tasks: [task({ status: 'done', unpack: 'password' }), task({ id: 'b', status: 'done' })] }));
    expect(needs).toHaveLength(1);
    expect(needs[0]).toMatchObject({ kind: 'unpack', password: true, tone: 'fail' });
  });

  it('drops what was marked as done, link by link', () => {
    const tasks = [task({ id: '1', package: 'P', status: 'error' }), task({ id: '2', package: 'P', status: 'error' })];
    const one = needsOf(sources({ tasks, done: new Set(['task:1']) }));
    expect(one.map((n) => (n.kind === 'failed' ? n.tasks.map((t) => t.id) : []))).toEqual([['2']]);
    expect(needsOf(sources({ tasks, done: new Set(['task:1', 'task:2']) }))).toEqual([]);
  });

  it('puts a waiting captcha first and leaves a test captcha out', () => {
    const captcha = (over: Partial<CaptchaChallenge>): CaptchaChallenge =>
      ({ id: 'c', source: 'knightloader', host: 'files.example', kind: 'image', expiresAt: GO_ZERO, ...over }) as CaptchaChallenge;
    const src = {
      tasks: [task({ status: 'error' })],
      captchas: [captcha({}), captcha({ id: 't', test: true })],
    };
    expect(needsOf(sources(src)).map((n) => n.key)).toEqual(['captcha:c', 'failed:a']);
    expect(needsOf(sources(src))[0].covers).toEqual([]);
  });

  it('lists a download waiting on a file in its way after a captcha, one row each', () => {
    const conflict = { path: '/downloads/a.zip', size: 10, modified: '2026-10-09T10:00:00Z' };
    const captcha = { id: 'c', source: 'knightloader', host: 'files.example', kind: 'image', expiresAt: GO_ZERO } as CaptchaChallenge;
    const tasks = [
      task({ id: 'x', package: 'P', waiting: 'conflict', conflict }),
      task({ id: 'y', package: 'P', waiting: 'conflict', conflict }),
      task({ id: 'z', status: 'error' }),
      // A paused download is not waiting on the answer.
      task({ id: 'p', status: 'paused', waiting: 'conflict', conflict }),
    ];
    const needs = needsOf(sources({ tasks, captchas: [captcha] }));
    expect(needs.map((n) => n.key)).toEqual(['captcha:c', 'conflict:x', 'conflict:y', 'failed:z']);
    // Nobody can set it aside: the download would go on waiting.
    expect(needs[1].covers).toEqual([]);
    expect(needGroups(needs).map((g) => [g.id, g.count, g.tone])).toEqual([
      ['captcha', 1, 'warn'],
      ['conflict', 2, 'warn'],
      ['failed', 1, 'fail'],
    ]);
  });

  it('warns below the start floor and fails below the stop floor', () => {
    const report = health({
      volumes: [
        volume({ dir: '/low', free: 8 }),
        volume({ dir: '/full', free: 2 }),
        volume({ dir: '/full', free: 2, role: 'category' }),
        volume({ dir: '/fine', free: 50 }),
        volume({ dir: '/unknown', free: 0, known: false }),
      ],
    });
    const needs = needsOf(sources({ health: report, diskLow: 10, diskStop: 5 }));
    expect(needs.map((n) => [n.key, n.tone])).toEqual([
      ['disk:stop:/full', 'fail'],
      ['disk:low:/low', 'warn'],
    ]);
  });

  it('measures no folder against a floor that is not set', () => {
    expect(needsOf(sources({ health: health({ volumes: [volume({ free: 0 })] }) }))).toEqual([]);
  });

  it('says a folder is full when downloads wait for room with no floor set', () => {
    const report = health({
      volumes: [
        volume({ dir: '/downloads', free: 400, tasks: 3 }),
        volume({ dir: '/nas', free: 50, tasks: 1, role: 'category' }),
        volume({ dir: '/idle', free: 1, tasks: 0, role: 'work' }),
      ],
    });
    const tasks = [
      task({ id: '1', waiting: 'disk' }),
      task({ id: '2', waiting: 'disk' }),
      task({ id: '3', waiting: 'slot' }),
    ];
    const needs = needsOf(sources({ health: report, tasks }));
    expect(needs).toHaveLength(1);
    expect(needs[0]).toMatchObject({ kind: 'disk', key: 'disk:wait:/nas', tone: 'fail', waiting: 2 });
    expect(needsOf(sources({ health: report, tasks, done: new Set(['disk:wait:/nas']) }))).toEqual([]);
  });

  it('counts downloads that failed for lack of room while the folder is under the reserve', () => {
    const report = health({ volumes: [volume({ free: 10, tasks: 1 })] });
    const tasks = [
      task({ id: '1', status: 'error', reason: 'diskFull', gaveUp: true }),
      task({ id: '2', status: 'error', reason: 'diskFull', enabled: false }),
      task({ id: '3', waiting: 'disk' }),
    ];
    const disk = needsOf(sources({ health: report, tasks, diskReserve: 50 })).filter((n) => n.kind === 'disk');
    expect(disk).toHaveLength(1);
    expect(disk[0]).toMatchObject({ key: 'disk:wait:/downloads', waiting: 2 });
  });

  it('says nothing about room once it is back, even with a download that failed for it', () => {
    const TB = 1e12;
    const report = health({ volumes: [volume({ free: 2 * TB, tasks: 1 })] });
    const tasks = [task({ id: '1', status: 'error', reason: 'diskFull', gaveUp: true })];
    const disk = needsOf(sources({ health: report, tasks, diskReserve: 500e6 })).filter((n) => n.kind === 'disk');
    expect(disk).toEqual([]);
  });

  it('leaves the full-folder notice to a floor that already speaks for it', () => {
    const report = health({ volumes: [volume({ free: 2, tasks: 1 })] });
    const needs = needsOf(sources({ health: report, diskStop: 5, tasks: [task({ waiting: 'disk' })] }));
    expect(needs.map((n) => n.key)).toEqual(['disk:stop:/downloads']);
  });

  it('says nothing about room while no download waits for it', () => {
    const report = health({ volumes: [volume({ free: 0, tasks: 2 })] });
    expect(needsOf(sources({ health: report, tasks: [task({ waiting: 'slot' })] }))).toEqual([]);
  });

  it('lists an account that stopped working, and one that is about to end', () => {
    const account = (over: Partial<Account>): Account =>
      ({ id: 'x', service: 'realdebrid', account: '', label: '', enabled: true, configured: true, ok: true, detail: 'ok', ...over }) as Account;
    const accounts = [
      account({ id: 'bad', ok: false, detail: 'bad token' }),
      account({ id: 'new', ok: false, detail: '' }),
      account({ id: 'off', ok: false, detail: 'bad token', enabled: false }),
      account({ id: 'ends', expiry: new Date(NOW + 3 * DAY).toISOString() }),
      account({ id: 'later', expiry: new Date(NOW + 30 * DAY).toISOString() }),
    ];
    const services = [{ id: 'realdebrid', label: 'Real-Debrid', kind: 'apiKey' as const, group: 'debrid' as const, whereUrl: 'https://real-debrid.example' }];
    const needs = needsOf(sources({ accounts, services }));
    expect(needs.map((n) => n.kind)).toEqual(['account', 'expiry']);
    expect(needs[0]).toMatchObject({ name: 'Real-Debrid', detail: 'bad token', tone: 'fail' });
    expect(needs[1]).toMatchObject({ name: 'Real-Debrid', renewUrl: 'https://real-debrid.example', tone: 'warn' });
  });

  it('lists a login the hoster rejected, but not one still being checked', () => {
    const login = (over: Partial<HosterLogin>): HosterLogin => ({ host: 'h.example', username: 'u', status: 'active', enabled: true, ...over });
    const logins = [login({ host: 'no.example', status: 'rejected' }), login({ host: 'wait.example', status: 'queued' })];
    expect(needsOf(sources({ logins })).map((n) => n.key)).toEqual(['login:no.example']);
  });

  it('lists a reached volume cap until the counter starts over', () => {
    const usage: VolumeUsage = { used: 10, cap: 10, action: 'pause', throttle: 0, periodStart: '2026-10-01', periodEnd: '2026-11-01', reached: true };
    expect(kinds({ volume: usage })).toEqual(['volumeCap']);
    expect(kinds({ volume: { ...usage, reached: false } })).toEqual([]);
    expect(kinds({ volume: usage, done: new Set(['volumeCap:2026-10-01']) })).toEqual([]);
    expect(kinds({ volume: { ...usage, periodStart: '2026-11-01' }, done: new Set(['volumeCap:2026-10-01']) })).toEqual(['volumeCap']);
  });

  it('lists a part of the instance that is down with a remedy, once', () => {
    const report = health({
      subsystems: [
        { id: 'store', state: 'ok' },
        { id: 'queue', state: 'degraded' },
        { id: 'disk', state: 'degraded', remedy: 'disk.low' },
        { id: 'accounts', state: 'failed', remedy: 'accounts.invalid' },
        { id: 'ytdlp', state: 'unused', remedy: 'ytdlp.missing' },
        { id: 'relay', state: 'degraded', remedy: 'relay.down' },
        { id: 'captcha', state: 'degraded', remedy: 'captcha.waiting' },
      ],
    });
    expect(needsOf(sources({ health: report })).map((n) => [n.key, n.tone])).toEqual([
      ['health:accounts:accounts.invalid', 'fail'],
      ['health:relay:relay.down', 'warn'],
    ]);
  });
});

describe('the one count of the lists', () => {
  const tasks = [
    task({ id: '1', status: 'running', speed: 100 }),
    task({ id: '2', status: 'extracting' }),
    task({ id: '3', status: 'queued' }),
    task({ id: '4', status: 'paused' }),
    task({ id: '5', status: 'queued', enabled: false }),
    task({ id: '6', status: 'error', nextTry: new Date(NOW + 60_000).toISOString() }),
    task({ id: '7', status: 'error' }),
    task({ id: '8', status: 'done' }),
    task({ id: '9', status: 'collected' }),
    task({ id: '10', status: 'collected', skipped: true }),
  ];

  it('puts every download into one state and a retry among the waiting', () => {
    expect(countTasks(tasks, NOW)).toEqual({
      listed: 8,
      running: 1,
      extracting: 1,
      waiting: 3,
      done: 1,
      failed: 1,
      collected: 1,
      speed: 100,
    });
  });

  it('gives the head the figures every other count shows', () => {
    const c = countTasks(tasks, NOW);
    expect(queueFigures(tasks, NOW)).toMatchObject({ listed: c.listed, running: c.running, waiting: c.waiting, speed: c.speed });
    expect(openDownloads(c)).toBe(5);
  });
});

describe('the queue in figures', () => {
  it('counts what runs and what waits, with the time the open queue takes', () => {
    const tasks = [
      task({ id: '1', status: 'running', size: 1000, loaded: 400, speed: 100 }),
      task({ id: '2', status: 'queued', size: 400 }),
      task({ id: '3', status: 'paused', size: 400 }),
      task({ id: '4', status: 'queued', enabled: false }),
      task({ id: '5', status: 'collected' }),
      task({ id: '6', status: 'error', nextTry: new Date(NOW + 60_000).toISOString() }),
    ];
    const f = queueFigures(tasks, NOW);
    expect(f).toMatchObject({ listed: 5, running: 1, waiting: 3, speed: 100, eta: 10, halted: false });
  });

  it('measures progress over the packages still being loaded', () => {
    const tasks = [
      task({ id: '1', package: 'P', status: 'done', size: 100, loaded: 100 }),
      task({ id: '2', package: 'P', status: 'running', size: 100, loaded: 50, speed: 1 }),
      task({ id: '3', package: 'Old', status: 'done', size: 1000, loaded: 1000 }),
    ];
    expect(queueFigures(tasks, NOW).percent).toBe(75);
    expect(queueFigures([task({ status: 'running', size: 0 })], NOW).percent).toBeNull();
  });

  it('sees the master switch holding a download back', () => {
    expect(queueFigures([task({ waiting: 'halted' })], NOW).halted).toBe(true);
  });
});

describe('the sentence of the head', () => {
  const figures = (tasks: Task[]) => queueFigures(tasks, NOW);

  it('never rounds a wait up to everything being loaded', () => {
    expect(headState(2, figures([task({ status: 'running' })]))).toBe('needs');
    expect(headState(0, figures([task({ status: 'running' })]))).toBe('running');
    expect(headState(0, figures([task({ status: 'done' }), task({ id: 'b' })]))).toBe('waiting');
    expect(headState(0, figures([task({ status: 'done' })]))).toBe('done');
    expect(headState(0, figures([task({ status: 'collected' })]))).toBe('empty');
  });
});

describe('the counts of the summary', () => {
  it('counts what waits by what settles it, worst tone first, and leaves out what counts nothing', () => {
    const needs = needsOf(
      sources({
        captchas: [{ id: 'c1', source: 'knightloader', host: 'files.example', kind: 'image', expiresAt: GO_ZERO } as CaptchaChallenge],
        tasks: [
          task({ id: 'f1', status: 'error', gaveUp: true, package: 'Films' }),
          task({ id: 'f2', status: 'error', gaveUp: true, package: 'Films' }),
          task({ id: 'f3', status: 'error', gaveUp: true, package: 'Music' }),
        ],
        logins: [{ host: 'hoster.example', enabled: true, status: 'rejected' } as HosterLogin],
        accounts: [
          { id: 'x', service: 'rd', account: '', label: '', enabled: true, configured: true, ok: true, detail: '', expiry: new Date(NOW + DAY).toISOString() } as Account,
        ],
      }),
    );
    const groups = needGroups(needs);
    expect(groups.map((g) => [g.id, g.count, g.tone])).toEqual([
      ['captcha', 1, 'warn'],
      ['failed', 2, 'fail'],
      ['accounts', 2, 'fail'],
    ]);
    // Every need is counted once, so the sum is the head's count.
    expect(groups.reduce((n, g) => n + g.count, 0)).toBe(needs.length);
    expect(groups[1].needs.flatMap((n) => (n.kind === 'failed' ? n.tasks.map((x) => x.id) : []))).toEqual(['f1', 'f2', 'f3']);
  });

  it('counts a folder too full for its downloads with the limits', () => {
    const report = health({ volumes: [volume({ free: 0, tasks: 1 })] });
    const groups = needGroups(needsOf(sources({ health: report, tasks: [task({ waiting: 'disk' })] })));
    expect(groups.map((g) => [g.id, g.count, g.tone])).toEqual([['limits', 1, 'fail']]);
  });

  it('is empty while nothing waits', () => {
    expect(needGroups([])).toEqual([]);
  });
});
