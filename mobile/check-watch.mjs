// The background watch announces what it should, once, and stops when it
// should.
//
// src/watch/rules.ts imports nothing at run time, so node strips its types and
// these checks call the real functions: what counts as a captcha that arrived,
// a finished package and a failed download, what keeps the service running,
// and how the pace slows while nothing changes.
//
// Run by hand and by CI, from mobile/: `node check-watch.mjs`
import { registerHooks } from 'node:module';
import { dirname, join } from 'node:path';
import { mock } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const w = await import(pathToFileURL(join(here, 'src', 'watch', 'rules.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const x = JSON.stringify(want);
  if (g !== x) problems.push(`${what}: got ${g}, want ${x}`);
};

const task = (id, status, extra = {}) => ({
  id,
  url: `https://example.net/${id}`,
  name: `${id}.bin`,
  package: '',
  resolver: 'http',
  size: 1,
  loaded: 0,
  speed: 0,
  status,
  createdAt: '2026-01-01T00:00:00Z',
  priority: 0,
  position: 0,
  enabled: true,
  ...extra,
});
const captcha = (id) => ({ id, source: 'ask', host: 'example.net', kind: 'image', expiresAt: '' });
const names = (list) => list.map((p) => p.name);

// The first look is the baseline.
{
  const news = w.compare(null, [task('a', 'done')], [captcha('c1')]);
  expect('the first look announces nothing', [news.arrived.length, news.finished.length, news.failed.length], [0, 0, 0]);
}

// Captchas.
{
  const before = w.lookOf([], [captcha('c1')]);
  const news = w.compare(before, [], [captcha('c1'), captcha('c2')]);
  expect('a new captcha arrives', news.arrived.map((c) => c.id), ['c2']);
  expect('a captcha already waiting does not arrive again', w.compare(before, [], [captcha('c1')]).arrived, []);
  expect('a captcha that left is a change', w.compare(before, [], []).changed, true);
}

// A lone download.
{
  const before = w.lookOf([task('a', 'running')], []);
  const done = w.compare(before, [task('a', 'done')], []);
  expect('a running download that finishes is news', names(done.finished), ['a.bin']);
  expect('a finished download changed', done.changed, true);
  const again = w.compare(w.lookOf([task('a', 'done')], []), [task('a', 'done')], []);
  expect('a finished download is announced once', again.finished, []);
  expect('nothing changed', again.changed, false);
  const failed = w.compare(before, [task('a', 'error')], []);
  expect('a download that fails is news', names(failed.failed), ['a.bin']);
  expect('a failure alone is no finished package', failed.finished, []);
  const seeding = w.compare(before, [task('a', 'done', { seeding: true })], []);
  expect('a torrent that starts seeding has finished', names(seeding.finished), ['a.bin']);
}

// A download added and finished between two looks.
{
  const before = w.lookOf([task('a', 'running')], []);
  const news = w.compare(before, [task('a', 'running'), task('b', 'done')], []);
  expect('a quick download is still announced', names(news.finished), ['b.bin']);
}

// Packages.
{
  const p = (id, status, extra = {}) => task(id, status, { package: 'Holiday', ...extra });
  const before = w.lookOf([p('a', 'done'), p('b', 'running'), p('c', 'queued')], []);
  const halfway = w.compare(before, [p('a', 'done'), p('b', 'done'), p('c', 'running')], []);
  expect('a package with a file still to come has not finished', halfway.finished, []);

  const last = w.compare(w.lookOf([p('a', 'done'), p('b', 'done'), p('c', 'running')], []), [p('a', 'done'), p('b', 'done'), p('c', 'done')], []);
  expect('the last file finishes the package', names(last.finished), ['Holiday']);
  expect('a finished package counts its files', [last.finished[0].total, last.finished[0].done, last.finished[0].failed], [3, 3, 0]);

  const mixed = w.compare(w.lookOf([p('a', 'done'), p('b', 'running')], []), [p('a', 'done'), p('b', 'error')], []);
  expect('a package whose last file fails still finished', [mixed.finished[0].done, mixed.finished[0].failed], [1, 1]);
  expect('and the failure is news of its own', names(mixed.failed), ['Holiday']);

  const disabled = w.compare(
    w.lookOf([p('a', 'running'), p('b', 'queued', { enabled: false }), p('c', 'collected')], []),
    [p('a', 'done'), p('b', 'queued', { enabled: false }), p('c', 'collected')],
    [],
  );
  expect('a disabled or collected link does not hold a package back', names(disabled.finished), ['Holiday']);

  const failures = w.compare(
    w.lookOf([p('a', 'running'), p('b', 'running'), p('c', 'queued')], []),
    [p('a', 'error'), p('b', 'error'), p('c', 'running')],
    [],
  );
  expect('failures in one package make one piece of news', failures.failed.map((n) => n.tasks.length), [2]);
}

// A failure the instance retries by itself.
{
  const p = (id, status, extra = {}) => task(id, status, { package: 'Holiday', ...extra });
  const retry = (id) => p(id, 'error', { retrying: true });
  const before = w.lookOf([p('a', 'done'), p('b', 'running')], []);
  const waiting = w.compare(before, [p('a', 'done'), retry('b')], []);
  expect('a failure with a retry to come is no failed download', waiting.failed, []);
  expect('nor does it finish its package', waiting.finished, []);
  const tries = [p('b', 'queued'), p('b', 'running'), retry('b')];
  let look = w.lookOf([p('a', 'done'), retry('b')], []);
  const told = [];
  for (const b of tries) {
    const news = w.compare(look, [p('a', 'done'), b], []);
    told.push(news.failed.length + news.finished.length);
    look = w.lookOf([p('a', 'done'), b], []);
  }
  expect('a retry that fails again is still no news', told, [0, 0, 0]);
  const over = w.compare(look, [p('a', 'done'), p('b', 'error')], []);
  expect('the last failure is news once the retries are spent', names(over.failed), ['Holiday']);
  expect('and it finishes the package', [over.finished.length, over.finished[0]?.failed], [1, 1]);
  const after = w.compare(look, [p('a', 'done'), p('b', 'done')], []);
  expect('a retry that succeeds finishes the package', [after.finished[0]?.done, after.failed.length], [2, 0]);
}

// A mirror that takes over a failed download.
{
  const p = (id, status, extra = {}) => task(id, status, { package: 'Film', ...extra });
  const m = (id, status, extra = {}) => p(id, status, { mirrorOf: 'd', ...extra });
  const before = w.lookOf([p('a', 'done'), p('d', 'running'), m('m', 'collected', { enabled: false })], []);
  const over = w.compare(before, [p('a', 'done'), p('d', 'error', { handedOver: true }), m('m', 'queued')], []);
  expect('a failure a mirror took on is no failed download', over.failed, []);
  expect('nor does it finish its package', over.finished, []);
  const look = w.lookOf([p('a', 'done'), p('d', 'error', { handedOver: true }), m('m', 'running')], []);
  const done = w.compare(look, [p('a', 'done'), p('d', 'error', { handedOver: true }), m('m', 'done')], []);
  const f = done.finished[0];
  expect('the mirror finishing finishes the package without a failure', [f?.total, f?.done, f?.failed], [2, 2, 0]);
  const lost = w.compare(look, [p('a', 'done'), p('d', 'error'), m('m', 'error')], []);
  expect('when the mirror fails too, its failure is the news', lost.failed.map((n) => n.tasks.map((t) => t.id)), [['m']]);
  const l = lost.finished[0];
  expect('and the package counts the file once', [l?.total, l?.done, l?.failed], [2, 1, 1]);

  const chain = [p('a', 'done'), p('d', 'error', { handedOver: true }), m('m1', 'error', { handedOver: true })];
  const last = w.compare(w.lookOf([...chain, m('m2', 'running')], []), [p('a', 'done'), p('d', 'error'), m('m1', 'error'), m('m2', 'error')], []);
  const c = last.finished[0];
  expect('when every copy fails, only the last failure is news', last.failed.map((n) => n.tasks.map((t) => t.id)), [['m2']]);
  expect('and the package counts the file once', [c?.total, c?.done, c?.failed], [2, 1, 1]);

  const both = w.compare(w.lookOf([p('a', 'done'), p('d', 'done'), m('m', 'running')], []), [p('a', 'done'), p('d', 'done'), m('m', 'done')], []);
  expect('two copies that both finish are one file', [both.finished[0]?.total, both.finished[0]?.done], [2, 2]);
}

// The full list of an instance from before GET /api/tasks/watch.
{
  const zero = '0001-01-01T00:00:00Z';
  const later = '2099-01-01T00:00:00Z';
  const read = (t) => {
    const r = w.watchTaskOf(t);
    return [r.retrying, r.stalled, r.remote];
  };
  expect('a failure with a retry due is retrying', read(task('a', 'error', { nextTry: later })), [true, false, false]);
  expect('Go\'s zero time is no retry', read(task('a', 'error', { nextTry: zero })), [false, false, false]);
  expect('a stalled download is stalled', read(task('a', 'running', { stalledSince: later })), [false, true, false]);
  expect('Go\'s zero time is no stall', read(task('a', 'running', { stalledSince: zero })), [false, false, false]);
  expect('a debrid fetch is remote', read(task('a', 'running', { remote: { progress: 0.5 } })), [false, false, true]);
  expect('a task with no name goes by its link', w.watchTaskOf(task('a', 'done', { name: '' })).name, 'https://example.net/a');
}

// Busy.
expect('a running download is busy', w.isBusy([task('a', 'running')], []), true);
expect('an unpacking is busy', w.isBusy([task('a', 'extracting')], []), true);
expect('a waiting captcha is busy', w.isBusy([], [captcha('c1')]), true);
expect('a queue that waits is not busy', w.isBusy([task('a', 'queued')], []), false);
expect('seeding is not busy', w.isBusy([task('a', 'done', { seeding: true })], []), false);
expect('a stalled download is still busy', w.isBusy([task('a', 'running', { stalled: true })], []), true);

// Keeping the service.
const now = 10 * 60 * 60_000;
expect('a fresh start keeps running', w.keepRunning([], now - 1000, now, false), true);
expect('nothing busy stops it', w.keepRunning([{ lastBusy: 0, ok: true }], 0, now, false), false);
expect('busy a moment ago keeps it', w.keepRunning([{ lastBusy: now - 30_000, ok: true }], 0, now, false), true);
expect('idle past the grace stops it', w.keepRunning([{ lastBusy: now - w.GRACE_MS - 1, ok: true }], 0, now, false), false);
expect(
  'an instance out of reach since it was busy keeps it longer',
  w.keepRunning([{ lastBusy: now - w.GRACE_MS - 1, ok: false }], 0, now, false),
  true,
);
expect(
  'but not for ever',
  w.keepRunning([{ lastBusy: now - w.OFFLINE_GRACE_MS - 1, ok: false }], 0, now, false),
  false,
);

// Staying connected.
expect('staying connected keeps it with nothing busy', w.keepRunning([{ lastBusy: 0, ok: true }], 0, now, true), true);
expect('staying connected keeps it with an instance out of reach', w.keepRunning([{ lastBusy: 0, ok: false }], 0, now, true), true);
expect('staying connected with no instance saved stops it', w.keepRunning([], 0, now, true), false);

// Pace.
expect('a change looks again soon', w.nextDelay(true), w.FAST_MS);
expect('without a change the next look waits at the idle pace', w.nextDelay(false), w.IDLE_MS);
expect('the quick look after a change keeps the phone awake', w.stayAwake(w.FAST_MS), true);
expect('the idle pace leaves the wait to an alarm', w.stayAwake(w.IDLE_MS), false);

// Notification ids.
expect('the same parts give the same id', w.noticeId('captcha', 'x'), w.noticeId('captcha', 'x'));
const ids = ['', 'a', 'b', 'captcha', 'finished'].map((s) => w.noticeId(s));
expect('ids stay clear of the service notification', ids.every((id) => id >= 2 && id <= 0x7fffffff), true);
expect('different parts give different ids', w.noticeId('finished', 'x', 'p') !== w.noticeId('failed', 'x', 'p'), true);

// The pass in src/watch/watch.ts, on stand-ins for React, React Native, the
// native module and the instances: what it asks an instance for, what it posts
// and how it paces the service.
const s = {
  appState: 'background',
  running: false,
  allowed: true,
  asked: 0,
  listeners: [],
  cleanups: [],
  calls: [],
  storage: new Map(),
  conns: [{ id: 'one', name: 'One' }],
  captchas: [],
  speed: 0,
  fetchWatch: async () => ({ tag: '', tasks: [] }),
  fetchTasks: async () => [],
  jobs: () => [],
  benches: () => ({ benches: [], on: [] }),
  ApiError: class extends Error {
    constructor(message, status) {
      super(message);
      this.status = status;
    }
  },
};
s.native = {
  channels() {},
  start: () => (s.running = true),
  update: (title) => s.calls.push({ update: title }),
  stop() {
    s.running = false;
    s.calls.push('stop');
  },
  running: () => s.running,
  next: (ms, awake) => s.calls.push({ next: ms, awake }),
  autostart: (on) => s.calls.push({ autostart: on }),
  batteryExempt: () => true,
  notify: (n) => s.calls.push({ notify: n.channel, text: n.text, id: n.id }),
  cancel: (id) => s.calls.push({ cancel: id }),
  enabled: () => s.allowed,
  takeOpen: () => null,
  addListener: () => ({ remove() {} }),
};
globalThis.watchStandIns = s;
const stubs = {
  react:
    'export const useEffect = (f) => { const undo = f(); if (undo) globalThis.watchStandIns.cleanups.push(undo); };\n' +
    'export const useRef = (current) => ({ current });',
  'react-native':
    'const s = globalThis.watchStandIns;\n' +
    'export const AppState = { get currentState() { return s.appState; }, addEventListener(_, f) { s.listeners.push(f); return { remove() {} }; } };\n' +
    "export const Platform = { OS: 'android', Version: 34 };\n" +
    "export const PermissionsAndroid = { PERMISSIONS: {}, RESULTS: { GRANTED: 'granted' }, check: async () => s.allowed, request: async () => { s.asked++; s.allowed = true; return 'granted'; } };",
  '../../modules/watch': 'export const KnightWatch = globalThis.watchStandIns.native;',
  '../api/client':
    'const s = globalThis.watchStandIns;\n' +
    'export const ApiError = s.ApiError;\n' +
    'export const fetchWatch = (...a) => s.fetchWatch(...a);\n' +
    'export const fetchTasks = (...a) => s.fetchTasks(...a);\n' +
    'export const fetchCaptchasUnwatched = async () => s.captchas;\n' +
    'export const fetchSpeed = async () => s.speed;',
  '../api/watchExtras':
    'const s = globalThis.watchStandIns;\n' +
    'export const fetchWatchJobs = async () => s.jobs();\n' +
    'export const fetchPausedAccounts = async () => s.benches();',
  '../api/stats': 'export const fmtSpeed = (n) => `${n} B/s`;',
  '../i18n': "export const AVAILABLE = ['en'];\nexport const load = async () => ({});",
  '../i18n/I18nContext': "export const detectDeviceLanguage = () => 'en';\nexport const translate = (_, key) => key;",
  '../backup/autoRun': 'export const backupIfDue = async () => {};',
  '../storage/connections': 'export const listConnections = async () => globalThis.watchStandIns.conns;',
  '../storage/languagePreference': 'export const getLanguageOverride = async () => null;',
  '@react-native-async-storage/async-storage':
    'const s = globalThis.watchStandIns;\n' +
    'export default { getItem: async (k) => s.storage.get(k) ?? null, setItem: async (k, v) => { s.storage.set(k, v); } };',
};
const src = pathToFileURL(join(here, 'src')).href + '/';
registerHooks({
  resolve(specifier, context, next) {
    if (!context.parentURL?.startsWith(src)) return next(specifier, context);
    if (Object.hasOwn(stubs, specifier)) return { url: `stub:${specifier}`, shortCircuit: true };
    if (/^\.\.?\//.test(specifier) && !/\.\w+$/.test(specifier)) return next(`${specifier}.ts`, context);
    return next(specifier, context);
  },
  load(url, context, next) {
    if (url.startsWith('stub:')) return { format: 'module', source: stubs[url.slice(5)], shortCircuit: true };
    return next(url, context);
  },
});
const watch = await import(pathToFileURL(join(here, 'src', 'watch', 'watch.ts')).href);
const notifyPrefs = await import(pathToFileURL(join(here, 'src', 'watch', 'prefs.ts')).href);

const settle = async () => {
  for (let i = 0; i < 20; i++) await new Promise((r) => setImmediate(r));
};
const prefs = (p) =>
  s.storage.set('knightloader-notifications', JSON.stringify({ captcha: true, finished: true, failed: true, stay: true, ...p }));
const answer = (tasks) => {
  s.fetchWatch = async () => ({ tag: JSON.stringify(tasks), tasks });
};
// Each part watches an instance of its own, so what one leaves behind is not
// what the next one compares with.
let instances = 0;
const fresh = () => {
  watch.stopWatch();
  s.conns = [{ id: `i${++instances}`, name: 'One' }];
  s.calls = [];
  s.captchas = [];
  s.running = false;
  s.appState = 'background';
};
const notices = () => s.calls.filter((c) => c.notify);
const lastNext = () => s.calls.filter((c) => c.next).at(-1);

// Asking only for what changed.
{
  fresh();
  prefs({});
  const tags = [];
  const lists = [
    { tag: 't1', tasks: [task('a', 'done')] },
    { tag: 't1', same: true },
    { tag: 't2', tasks: [task('a', 'done'), task('b', 'done')] },
  ];
  s.fetchWatch = async (_, tag) => {
    tags.push(tag);
    return lists.shift();
  };
  for (let i = 0; i < 3; i++) await watch.watchTask();
  expect('each look sends the tag of the list before it', tags, ['', 't1', 't1']);
  expect('an unchanged list keeps what the last one said', notices().map((c) => c.text), ['b.bin']);
}

// An instance from before the watch list.
{
  fresh();
  prefs({});
  let asked = 0;
  s.fetchWatch = async () => {
    asked++;
    throw new s.ApiError('no such endpoint', 404);
  };
  const lists = [
    [task('a', 'running')],
    [task('a', 'error', { nextTry: '2099-01-01T00:00:00Z' })],
    [task('a', 'error', { nextTry: '0001-01-01T00:00:00Z' })],
  ];
  s.fetchTasks = async () => lists.shift();
  await watch.watchTask();
  await watch.watchTask();
  expect('a retry read from the full list is no failure', notices(), []);
  await watch.watchTask();
  expect('the full list is read once the watch list is refused', asked, 1);
  expect('the last failure read from the full list is news', notices().map((c) => c.notify), ['failed']);
}

// The pace.
{
  fresh();
  prefs({ captcha: false });
  answer([task('a', 'queued')]);
  s.captchas = [captcha('c1')];
  await watch.watchTask();
  expect('a captcha nobody is told about keeps no quick pace', lastNext()?.next > w.FAST_MS, true);

  fresh();
  prefs({});
  answer([task('a', 'queued')]);
  s.captchas = [captcha('c1')];
  await watch.watchTask();
  await watch.watchTask();
  expect('a captcha already announced leaves the wait to an alarm', lastNext(), { next: w.IDLE_MS, awake: false });

  fresh();
  prefs({});
  answer([task('a', 'running')]);
  await watch.watchTask();
  await watch.watchTask();
  expect('a download moving here leaves the wait to an alarm', lastNext(), { next: w.IDLE_MS, awake: false });

  fresh();
  prefs({});
  answer([task('a', 'queued')]);
  await watch.watchTask();
  s.captchas = [captcha('c1')];
  await watch.watchTask();
  expect('a captcha that arrives brings the next look soon', lastNext(), { next: w.FAST_MS, awake: true });

  fresh();
  prefs({});
  answer([task('a', 'running', { stalled: true }), task('b', 'running', { remote: true })]);
  await watch.watchTask();
  expect('downloads that move nothing here leave the wait to an alarm', lastNext(), { next: w.IDLE_MS, awake: false });

  fresh();
  prefs({ stay: false });
  answer([task('b', 'running', { remote: true })]);
  await watch.watchTask();
  expect('a debrid fetch keeps the service with "Stay connected" off', s.calls.includes('stop'), false);
}

// The service's notification says what is going on and nothing else.
{
  const line = async (tasks, speed = 0) => {
    fresh();
    prefs({});
    s.running = true;
    s.speed = speed;
    answer(tasks);
    await watch.watchPass();
    return s.calls.filter((c) => c.update).at(-1)?.update;
  };
  expect('downloads that move say how many and how fast', await line([task('a', 'running'), task('b', 'running')], 4e6), 'notify.watchSpeed');
  expect('a download that moves nothing here gives no speed', await line([task('a', 'running', { remote: true })], 4e6), 'notify.watchOne');
  expect('unpacking alone says so', await line([task('a', 'extracting')]), 'notify.watchUnpacking');
  expect('nothing on the go says so', await line([task('a', 'done')]), 'notify.watchIdle');
  s.speed = 0;
}

// The first look after a pause.
{
  fresh();
  prefs({ stay: false });
  answer([task('a', 'queued')]);
  await watch.watchTask();
  expect('nothing on the go stops the service', s.calls.includes('stop'), true);
  answer([task('a', 'done'), task('b', 'done'), task('c', 'error')]);
  await watch.watchPass();
  expect('what finished after the service stopped is not announced', notices(), []);

  fresh();
  prefs({ stay: false });
  answer([task('a', 'queued')]);
  s.appState = 'active';
  watch.useWatch(null, false);
  await settle();
  s.appState = 'background';
  answer([task('a', 'done'), task('b', 'done')]);
  s.appState = 'active';
  for (const f of s.listeners) f('active');
  await settle();
  for (const undo of s.cleanups) undo();
  expect('what finished while the app was away is not announced', notices(), []);
}

// Android's own question would close the dialog that unlocks the app.
{
  fresh();
  s.cleanups = [];
  s.allowed = false;
  prefs({ asked: false });
  s.appState = 'active';
  watch.useWatch(null, true);
  await settle();
  expect('a locked app does not ask for notifications', [s.asked, s.running], [0, false]);
  for (const undo of s.cleanups) undo();
  watch.useWatch(null, false);
  await settle();
  expect('it asks once it is open', [s.asked, s.running], [1, true]);
  for (const undo of s.cleanups) undo();
}

// Every kind switched off.
{
  fresh();
  s.running = true;
  watch.stopWatch();
  expect('stopping the watch keeps a restart from starting it', s.calls, [{ autostart: false }, 'stop']);
}

// A captcha notice the watch stops looking after is taken down with it, since
// nothing would take it down later.
{
  const shown = async () => {
    fresh();
    prefs({});
    answer([task('a', 'queued')]);
    await watch.watchTask();
    s.captchas = [captcha('c1')];
    await watch.watchTask();
    expect('a captcha that arrives is announced', notices().map((c) => c.notify), ['captcha']);
    return w.noticeId('captcha', s.conns[0].id);
  };
  const cancelled = () => s.calls.filter((c) => c.cancel).map((c) => c.cancel);

  let id = await shown();
  watch.stopWatch();
  expect('switching every kind off takes the captcha notice down', cancelled(), [id]);

  id = await shown();
  s.conns = [];
  await watch.watchTask();
  expect('removing the connection takes its captcha notice down', cancelled(), [id]);
}

// The settings card stores only the switch that was flipped, so it does not
// put back what the watch stored meanwhile from the copy it read on opening.
{
  fresh();
  prefs({ stay: false });
  s.appState = 'active';
  s.native.batteryExempt = () => false;
  let offered = 0;
  watch.onBatteryAsk(() => offered++);
  const { NotificationsCard } = compile(join(here, 'src', 'components', 'NotificationsCard.tsx'), {
    'react-native': {
      AppState: { addEventListener: () => ({ remove() {} }) },
      Linking: { openSettings() {} },
      StyleSheet: { create: (styles) => styles },
      View: 'View',
    },
    '@react-navigation/native': { useFocusEffect() {} },
    '../../modules/watch': { KnightWatch: { ...s.native, vendor: () => null } },
    '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
    '../theme/AppearanceContext': { useAppearance: () => ({ c: {} }) },
    '../theme/tokens': { TYPE: {} },
    '../watch/prefs': notifyPrefs,
    '../watch/watch': watch,
    './ButtonRow': { ButtonRow: 'ButtonRow' },
    './glim': { GlimButton: 'GlimButton', GlimRow: 'GlimRow', GlimToggle: 'GlimToggle', NotchCard: 'NotchCard' },
    './IconBadge': { Check: 'Check', Gear: 'Gear' },
    './Text': { Text: 'Text' },
  });
  const card = mount(() => NotificationsCard({ hue: 0 }));
  const toggle = (label) =>
    card.shown().elements.find((e) => e.type === 'GlimRow' && e.props.label === label)?.props.control.props;
  const stored = async () => {
    await settle();
    return notifyPrefs.loadNotifyPrefs();
  };
  await card.settle();
  expect(
    'the card has a switch for each kind of news',
    ['settings.notifyUnpacked', 'settings.notifyUnpackFailed', 'settings.notifyAccountPaused', 'settings.notifyAccountBack'].map(
      (l) => toggle(l)?.value,
    ),
    [false, true, true, false],
  );
  toggle('settings.notifyUnpacked')?.onChange(true);
  await card.settle();
  expect('switching unpacking on stores it', (await stored()).unpacked, true);
  toggle('settings.notifyStay')?.onChange(true);
  await card.settle();
  expect('staying connected offers battery optimisation once', offered, 1);
  toggle('settings.notifyCaptcha')?.onChange(false);
  await card.settle();
  const after = await stored();
  expect('a switch flipped afterwards keeps the offer made', [after.captcha, after.batteryAsked], [false, true]);

  await notifyPrefs.saveNotifyPrefs({ asked: true });
  toggle('settings.notifyFinished')?.onChange(false);
  await card.settle();
  expect('a switch flipped after the question keeps it asked', (await stored()).asked, true);
  card.unmount();
  s.native.batteryExempt = () => true;
}

// Unpacking and accounts.
const aa = await import(pathToFileURL(join(here, 'src', 'watch', 'archiveAccountRules.ts')).href);
{
  const job = (id, status) => ({ id, status, name: `${id}.rar` });
  expect('the first read of the unpackings is always made', aa.readsJobs(null, null, []), true);
  const calm = aa.jobLookOf([job('j1', 'done')]);
  expect('nothing unpacking and nothing new is not worth a read', aa.readsJobs(calm, { a: 'done' }, [task('a', 'done')]), false);
  expect('an archive unpacking is read', aa.readsJobs(calm, { a: 'done' }, [task('a', 'extracting')]), true);
  expect('the look after an unpacking is read', aa.readsJobs(calm, { a: 'extracting' }, [task('a', 'done')]), true);
  expect('a download that just finished is read', aa.readsJobs(calm, { a: 'running' }, [task('a', 'done')]), true);
  expect('a job still running at the last read is read', aa.readsJobs(aa.jobLookOf([job('j1', 'running')]), {}, []), true);

  const before = aa.jobLookOf([job('j1', 'running'), job('j2', 'done')]);
  const news = aa.compareJobs(before, [job('j1', 'done'), job('j2', 'done'), job('j3', 'error'), job('j4', 'cancelled')]);
  expect('an unpacking that ends is news once', news.unpacked.map((j) => j.id), ['j1']);
  expect('a job started and failed between reads is news', news.failed.map((j) => j.id), ['j3']);
  expect('the first read of the unpackings finds nothing new', aa.compareJobs(null, [job('j1', 'done')]), { unpacked: [], failed: [] });
  expect('a job without a name goes by its package', aa.jobName({ id: 'x', status: 'done', package: 'Pkg' }), 'Pkg');

  const p = (id, account, host) => ({ id, account, service: 'AllDebrid', until: '2030-01-01T00:00:00Z', ...(host ? { host } : {}) });
  const benches = aa.benchLookOf({ benches: [p('b1', 'a1')], on: ['a1', 'a2'] });
  const moved = aa.compareBenches(benches, { benches: [p('b2', 'a2', 'rapidgator.net')], on: ['a1', 'a2'] });
  expect('a new bench is news', moved.paused.map((x) => x.id), ['b2']);
  expect('a bench that ended is news', moved.back.map((x) => x.id), ['b1']);
  const off = aa.compareBenches(benches, { benches: [], on: ['a2'] });
  expect('a benched account switched off is not back in use', off, { paused: [], back: [] });
  expect('the first read of the benches finds nothing new', aa.compareBenches(null, { benches: [p('b1', 'a1')], on: ['a1'] }), {
    paused: [],
    back: [],
  });
  expect('the benches are read once a minute', [aa.benchesDue(0, aa.BENCH_MS - 1), aa.benchesDue(0, aa.BENCH_MS)], [false, true]);
}

// The watch announces what ends among the unpackings and the benches.
{
  fresh();
  prefs({ unpacked: true, accountBack: true });
  let jobReads = 0;
  let benchReads = 0;
  let jobs = [{ id: 'j1', status: 'running', name: 'film.rar' }];
  let benches = { benches: [{ id: 'b1', account: 'a1', service: 'AllDebrid', until: '2030-01-01T00:00:00Z' }], on: ['a1', 'a2', 'a3'] };
  s.jobs = () => (jobReads++, jobs);
  s.benches = () => (benchReads++, benches);
  mock.timers.enable({ apis: ['Date'], now: 1_000_000 });
  answer([task('a', 'extracting')]);
  await watch.watchPass();
  expect('the first look announces no unpacking and no bench', notices(), []);
  jobs = [{ id: 'j1', status: 'done', name: 'film.rar' }];
  benches = {
    benches: [{ id: 'b2', account: 'a2', service: 'Real-Debrid', host: 'rapidgator.net', volume: true, until: '2030-01-01T00:00:00Z' }],
    on: ['a1', 'a2', 'a3'],
  };
  answer([task('a', 'done')]);
  await watch.watchPass();
  const more = () => notices().filter((c) => c.notify !== 'finished').map((c) => [c.notify, c.text]);
  expect('a finished unpacking is announced', more(), [
    ['unpacked', 'notify.unpackedText'],
  ]);
  expect('the benches wait for their minute', benchReads, 1);
  mock.timers.tick(aa.BENCH_MS);
  await watch.watchPass();
  expect('nothing unpacking is read no more', jobReads, 2);
  expect('a bench and the end of another are announced as switched on', more(), [
    ['unpacked', 'notify.unpackedText'],
    ['account-paused', 'Real-Debrid'],
    ['account-back', 'notify.accountBack'],
  ]);
  const ids = notices().filter((c) => c.notify.startsWith('account')).map((c) => c.id);
  expect('a bench and its end share one notice', ids[1] === w.noticeId('account', s.conns[0].id, 'b1'), true);
  benches = { benches: [], on: ['a1', 'a3'] };
  mock.timers.tick(aa.BENCH_MS);
  await watch.watchPass();
  expect('a benched account switched off is not announced as back', more().length, 3);
  mock.timers.reset();

  fresh();
  prefs({ unpacked: false, unpackFailed: false, accountPaused: false, accountBack: false });
  jobReads = 0;
  benchReads = 0;
  answer([task('a', 'extracting')]);
  await watch.watchPass();
  expect('with their switches off neither list is read', [jobReads, benchReads], [0, 0]);

  fresh();
  prefs({});
  jobReads = 0;
  s.jobs = () => {
    jobReads++;
    throw new s.ApiError('no such endpoint', 404);
  };
  s.benches = () => {
    throw new s.ApiError('sign in at this instance', 403);
  };
  answer([task('a', 'extracting')]);
  await watch.watchPass();
  answer([task('a', 'extracting'), task('b', 'error')]);
  await watch.watchPass();
  expect('an instance from before the routes is asked once', jobReads, 1);
  expect('and its downloads are still announced', notices().map((c) => c.notify), ['failed']);
  s.jobs = () => [];
  s.benches = () => ({ benches: [], on: [] });
}

// Last, since a pass that never ends holds up every pass after it.
// A look that never answers.
{
  fresh();
  prefs({});
  s.fetchWatch = (_, __, signal) =>
    new Promise((_, reject) => signal?.addEventListener('abort', () => reject(new Error('aborted'))));
  mock.timers.enable({ apis: ['setTimeout'] });
  const pass = watch.watchPass();
  await settle();
  mock.timers.tick(60_000);
  const ended = await Promise.race([pass.then(() => true), settle().then(() => false)]);
  mock.timers.reset();
  expect('a look that never answers ends the pass', ended, true);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: the watch announces and stops as it should');
