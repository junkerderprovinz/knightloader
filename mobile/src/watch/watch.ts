import { useEffect, useRef } from 'react';
import { AppState, PermissionsAndroid, Platform } from 'react-native';
import { KnightWatch, type OpenRequest } from '../../modules/watch';
import { ApiError, fetchCaptchasUnwatched, fetchSpeed, fetchTasks, fetchWatch } from '../api/client';
import { fetchPausedAccounts, fetchWatchJobs } from '../api/watchExtras';
import { fmtSpeed } from '../api/stats';
import { explainFailure } from '../api/taskError';
import type { CaptchaChallenge, ServerConnection, WatchTask } from '../api/types';
import { AVAILABLE, load } from '../i18n';
import { detectDeviceLanguage, translate } from '../i18n/I18nContext';
import type { TranslationKey } from '../i18n/en';
import { backupIfDue } from '../backup/autoRun';
import { listConnections } from '../storage/connections';
import { getLanguageOverride } from '../storage/languagePreference';
import {
  benchLookOf,
  benchesDue,
  compareBenches,
  compareJobs,
  jobLookOf,
  jobName,
  readsJobs,
  type BenchLook,
  type BenchNews,
  type JobLook,
  type JobNews,
  type PausedAccount,
} from './archiveAccountRules';
import { anyKind, loadNotifyPrefs, saveNotifyPrefs, type NotifyPrefs } from './prefs';
import {
  FAST_MS,
  compare,
  isBusy,
  keepRunning,
  lookOf,
  nextDelay,
  noticeId,
  stayAwake,
  watchTaskOf,
  type Look,
  type News,
} from './rules';

// The watch behind the app's notifications. Android's foreground service in
// modules/watch runs one pass of it at a time as a headless task, and the app
// runs the same pass while it is in front to find out whether the service is
// needed. Both share this module's memory, so a look taken in front is the
// "before" of the first look in the background.

/** The headless task's name, WatchService.TASK on the native side. */
export const WATCH_TASK = 'KnightLoaderWatch';

/** How often the app in front looks whether the service should start. */
const CHECK_MS = 15_000;

// A direct connection has no deadline of its own, and one look that never
// answers would hold up every pass after it.
const LOOK_TIMEOUT_MS = 20_000;

interface Watched {
  look: Look | null;
  /** The list under the tag the instance gave it, sent again only once it changes. */
  tag: string;
  tasks: WatchTask[];
  /** Set for an instance from before GET /api/tasks/watch. */
  full: boolean;
  lastBusy: number;
  ok: boolean;
  captchaShown: boolean;
  /** The unpackings at the last read, null before the first one. */
  jobs: JobLook | null;
  /** The benches at the last read, null before the first one, and when. */
  benches: BenchLook | null;
  benchesAt: number;
  /** Set for an instance from before the route, which is not asked again. */
  noJobs: boolean;
  noBenches: boolean;
}

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

const watched = new Map<string, Watched>();
let delay = FAST_MS;
let startedAt = 0;
let onScreen: string | null = null;
let appLocked = false;
let passing: Promise<boolean> | null = null;

/** What the last pass saw going on, which the service's notification says. */
interface Going {
  downloading: number;
  unpacking: boolean;
  speed: number;
}

let going: Going | null = null;

// The service's notification sits collapsed at the bottom of the shade, so it
// says only what is happening and nothing about itself.
function serviceLine(t: Translate, g: Going | null): string {
  if (!g || (g.downloading === 0 && !g.unpacking)) return t('notify.watchIdle');
  if (g.downloading === 0) return t('notify.watchUnpacking');
  const n = g.downloading === 1 ? t('notify.watchOne') : t('notify.watchMany', { n: g.downloading });
  return g.speed > 0 ? t('notify.watchSpeed', { downloads: n, speed: fmtSpeed(g.speed) }) : n;
}

// What finished while nobody looked happened before the next look, as it did
// before the first one, rather than news to announce all at once.
function forget(): void {
  for (const id of [...watched.keys()]) unwatch(id);
  going = null;
}

// A captcha notice goes with the instance it was about, since no later look
// would take it down.
function unwatch(id: string): void {
  if (watched.get(id)?.captchaShown) KnightWatch?.cancel(noticeId('captcha', id));
  watched.delete(id);
}

async function language(): Promise<string> {
  const override = await getLanguageOverride().catch(() => null);
  return override && AVAILABLE.includes(override) ? override : detectDeviceLanguage();
}

async function translator(lang?: string): Promise<Translate> {
  const dict = await load(lang ?? (await language()));
  return (key, vars) => translate(dict, key, vars);
}

function nameChannels(t: Translate): void {
  KnightWatch?.channels({
    captcha: t('notify.channelCaptcha'),
    finished: t('notify.channelFinished'),
    failed: t('notify.channelFailed'),
    unpacked: t('settings.notifyUnpacked'),
    'unpack-failed': t('settings.notifyUnpackFailed'),
    'account-paused': t('settings.notifyAccountPaused'),
    'account-back': t('settings.notifyAccountBack'),
    cnl: t('notify.channelCnl'),
    watch: t('notify.channelWatch'),
  });
}

/**
 * One look at every saved instance, posting whatever is news. Answers whether
 * something is on the go that the service should watch. Calls that overlap
 * share one pass, since the service and the app in front can ask at the same
 * moment.
 */
export function watchPass(): Promise<boolean> {
  passing ??= runPass().finally(() => {
    passing = null;
  });
  return passing;
}

async function runPass(): Promise<boolean> {
  if (!KnightWatch) return false;
  const prefs = await loadNotifyPrefs();
  const conns = await listConnections();
  // Read by the boot receiver, which has no JavaScript to ask.
  KnightWatch.autostart(anyKind(prefs) && prefs.stay && conns.length > 0);
  if (!anyKind(prefs)) return false;
  const lang = await language();
  const t = await translator(lang);
  nameChannels(t);

  for (const id of watched.keys()) {
    if (!conns.some((c) => c.id === id)) unwatch(id);
  }
  const front = AppState.currentState === 'active';
  let changed = false;
  const seen: Going = { downloading: 0, unpacking: false, speed: 0 };

  await Promise.all(
    conns.map(async (conn) => {
      let w = watched.get(conn.id);
      if (!w) {
        w = {
          look: null,
          tag: '',
          tasks: [],
          full: false,
          lastBusy: 0,
          ok: true,
          captchaShown: false,
          jobs: null,
          benches: null,
          benchesAt: 0,
          noJobs: false,
          noBenches: false,
        };
        watched.set(conn.id, w);
      }
      let tasks: WatchTask[];
      let captchas: CaptchaChallenge[];
      let jobNews: JobNews = { unpacked: [], failed: [] };
      let benchNews: BenchNews = { paused: [], back: [] };
      const abort = new AbortController();
      const timer = setTimeout(() => abort.abort(), LOOK_TIMEOUT_MS);
      try {
        [tasks, captchas] = await Promise.all([
          tasksOf(conn, w, abort.signal),
          // An instance too old for the captcha routes refuses them; its
          // downloads are still worth watching.
          fetchCaptchasUnwatched(conn, abort.signal).catch((e) => {
            if (e instanceof ApiError) return [];
            throw e;
          }),
        ]);
        const running = tasks.filter((x) => x.status === 'running');
        seen.downloading += running.length;
        if (tasks.some((x) => x.status === 'extracting')) seen.unpacking = true;
        // Asked only while bytes move here, and a figure that does not come is
        // no reason to miss the rest of the look.
        if (running.some((x) => !x.stalled && !x.remote)) {
          seen.speed += await fetchSpeed(conn, abort.signal).catch(() => 0);
        }
        jobNews = await jobsSince(conn, w, tasks, prefs, abort.signal);
        benchNews = await benchesSince(conn, w, prefs, abort.signal);
      } catch {
        w.ok = false;
        return;
      } finally {
        clearTimeout(timer);
      }
      const news = compare(w.look, tasks, captchas);
      w.look = lookOf(tasks, captchas);
      w.ok = true;
      if (isBusy(tasks, captchas)) w.lastBusy = Date.now();
      if (news.changed) changed = true;
      announce(conn, w, news, captchas, prefs, t, front && conn.id === onScreen);
      announceMore(conn, jobNews, benchNews, prefs, t, lang, front && conn.id === onScreen);
    }),
  );

  going = seen;
  if (KnightWatch.running()) KnightWatch.update(serviceLine(t, going), '');
  delay = nextDelay(changed);
  return keepRunning([...watched.values()], startedAt, Date.now(), prefs.stay);
}

// An instance that refuses a route for good is one from before it, and the
// rest of the look goes on without it.
const refusedForGood = (e: unknown): boolean =>
  e instanceof ApiError && (e.status === 403 || e.status === 404 || e.status === 405);

// What ended among the unpackings since the last read, read only on the looks
// that can find one (readsJobs). With both switches off the last read is
// forgotten, so turning one on again starts from what is there then.
async function jobsSince(
  conn: ServerConnection,
  w: Watched,
  tasks: WatchTask[],
  prefs: NotifyPrefs,
  signal: AbortSignal,
): Promise<JobNews> {
  const none = { unpacked: [], failed: [] };
  if (!prefs.unpacked && !prefs.unpackFailed) {
    w.jobs = null;
    return none;
  }
  if (w.noJobs || !readsJobs(w.jobs, w.look?.status ?? null, tasks)) return none;
  try {
    const jobs = await fetchWatchJobs(conn, signal);
    const news = compareJobs(w.jobs, jobs);
    w.jobs = jobLookOf(jobs);
    return news;
  } catch (e) {
    if (refusedForGood(e)) w.noJobs = true;
    return none;
  }
}

// Which accounts were benched or came back since the last read, read once a
// minute at most.
async function benchesSince(conn: ServerConnection, w: Watched, prefs: NotifyPrefs, signal: AbortSignal): Promise<BenchNews> {
  const none = { paused: [], back: [] };
  if (!prefs.accountPaused && !prefs.accountBack) {
    w.benches = null;
    return none;
  }
  if (w.noBenches || (w.benches && !benchesDue(w.benchesAt, Date.now()))) return none;
  try {
    const list = await fetchPausedAccounts(conn, signal);
    const news = compareBenches(w.benches, list);
    w.benches = benchLookOf(list);
    w.benchesAt = Date.now();
    return news;
  } catch (e) {
    if (refusedForGood(e)) w.noBenches = true;
    return none;
  }
}

// The list since the last look, read in full only from an instance that has no
// shorter way to say it.
async function tasksOf(conn: ServerConnection, w: Watched, signal: AbortSignal): Promise<WatchTask[]> {
  if (!w.full) {
    try {
      const list = await fetchWatch(conn, w.tag, signal);
      if (!list.same) w.tasks = list.tasks ?? [];
      w.tag = list.tag;
      return w.tasks;
    } catch (e) {
      // 405 where a route for another method shares the path.
      if (!(e instanceof ApiError) || (e.status !== 404 && e.status !== 405)) throw e;
      w.full = true;
    }
  }
  return (await fetchTasks(conn, '/api', signal)).map(watchTaskOf);
}

// The instance open on screen while the app is in front says everything there,
// and its captcha banner is the heads-up, so it gets no notifications.
function announce(
  conn: ServerConnection,
  w: Watched,
  news: News,
  captchas: CaptchaChallenge[],
  prefs: NotifyPrefs,
  t: Translate,
  onScreenNow: boolean,
): void {
  if (!KnightWatch) return;
  const captchaId = noticeId('captcha', conn.id);
  if (captchas.length === 0 || onScreenNow) {
    if (w.captchaShown) KnightWatch.cancel(captchaId);
    w.captchaShown = false;
  }
  if (onScreenNow) return;

  if (prefs.captcha && news.arrived.length > 0) {
    KnightWatch.notify({
      id: captchaId,
      channel: 'captcha',
      title: t('notify.captchaTitle'),
      text:
        captchas.length === 1
          ? t('captcha.waiting', { host: captchas[0].host || '?' })
          : t('notify.captchaMany', { n: captchas.length }),
      sub: conn.name,
      open: 'captcha',
      connection: conn.id,
    });
    w.captchaShown = true;
  }

  if (prefs.finished) {
    for (const p of news.finished) {
      const one = p.total === 1;
      KnightWatch.notify({
        id: noticeId('finished', conn.id, p.key),
        channel: 'finished',
        title: one ? t('notify.finishedTitle') : t('notify.packageFinishedTitle'),
        text: one
          ? p.tasks[0].name
          : p.failed > 0
            ? t('notify.packagePartly', { name: p.name, done: p.done, total: p.total, failed: p.failed })
            : t('notify.packageDone', { name: p.name, n: p.total }),
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }

  if (prefs.failed) {
    for (const p of news.failed) {
      const task = p.tasks[0];
      const name = task.name;
      const one = p.tasks.length === 1;
      const why = one
        ? explainFailure(t, task, { part: name, file: name, path: task.dir || name, service: task.resolver ?? '' })?.line
        : undefined;
      KnightWatch.notify({
        id: noticeId('failed', conn.id, p.key),
        channel: 'failed',
        title: t('notify.failedTitle'),
        text: one ? name : t('notify.failedMany', { n: p.tasks.length, name: p.name }),
        detail: why ? `${name}\n${why}` : undefined,
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }
}

// The list on screen shows how an unpacking ended, so the instance open there
// gets no notice of it. No screen shows an account, so a bench is announced
// either way.
function announceMore(
  conn: ServerConnection,
  jobs: JobNews,
  benches: BenchNews,
  prefs: NotifyPrefs,
  t: Translate,
  lang: string,
  onScreenNow: boolean,
): void {
  if (!KnightWatch) return;
  if (!onScreenNow && prefs.unpacked) {
    for (const j of jobs.unpacked) {
      KnightWatch.notify({
        id: noticeId('unpacked', conn.id, j.id),
        channel: 'unpacked',
        title: t('settings.notifyUnpacked'),
        text: t('notify.unpackedText', { name: jobName(j) }),
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }
  if (!onScreenNow && prefs.unpackFailed) {
    for (const j of jobs.failed) {
      KnightWatch.notify({
        id: noticeId('unpacked', conn.id, j.id),
        channel: 'unpack-failed',
        title: t('settings.notifyUnpackFailed'),
        text: t('notify.unpackFailedText', { name: jobName(j) }),
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }
  // A bench and its end are about the same account, so the end replaces the
  // notice of the bench.
  if (prefs.accountPaused) {
    for (const p of benches.paused) {
      KnightWatch.notify({
        id: noticeId('account', conn.id, p.id),
        channel: 'account-paused',
        title: t('settings.notifyAccountPaused'),
        text: p.service,
        detail: `${p.service}\n${pausedLine(t, p, lang)}`,
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }
  if (prefs.accountBack) {
    for (const p of benches.back) {
      KnightWatch.notify({
        id: noticeId('account', conn.id, p.id),
        channel: 'account-back',
        title: t('settings.notifyAccountBack'),
        text: p.host
          ? t('notify.accountBackHost', { service: p.service, host: p.host })
          : t('notify.accountBack', { service: p.service }),
        sub: conn.name,
        open: 'downloads',
        connection: conn.id,
      });
    }
  }
}

/** The web's sentence for a bench on its accounts page, with the end written
 *  the way the phone's language writes a time. */
function pausedLine(t: Translate, p: PausedAccount, lang: string): string {
  const until = untilText(p.until, lang);
  if (p.volume) return p.host ? t('notify.pausedVolumeHost', { host: p.host, until }) : t('notify.pausedVolume', { until });
  return p.host ? t('notify.pausedOtherHost', { host: p.host, until }) : t('notify.pausedOther', { until });
}

function untilText(iso: string, lang: string): string {
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return iso;
  try {
    return at.toLocaleString(lang, { dateStyle: 'medium', timeStyle: 'short' });
  } catch {
    return at.toLocaleString();
  }
}

/** The headless task: one pass, then the next tick or the end of the service. */
export async function watchTask(): Promise<void> {
  if (!KnightWatch) return;
  // The backup records its own failures, and must not cost the watch its pass.
  await backupIfDue().catch(() => {});
  // A pass that fails outright stops the service rather than keeping the phone
  // awake for a watch that cannot see anything.
  const keep = await watchPass().catch(() => false);
  if (keep && KnightWatch.enabled()) {
    KnightWatch.next(delay, stayAwake(delay));
    return;
  }
  KnightWatch.stop();
  forget();
}

/**
 * Whether the app may post notifications, asking Android once on its own. The
 * question comes up the first time the service is about to start, which is
 * when somebody can see what it is for. A locked app does not ask, since the
 * question would close the dialog that unlocks it.
 */
async function mayNotify(prefs: NotifyPrefs): Promise<boolean> {
  if (!KnightWatch || Platform.OS !== 'android') return false;
  if (Platform.Version >= 33 && !(await PermissionsAndroid.check(PermissionsAndroid.PERMISSIONS.POST_NOTIFICATIONS))) {
    if (prefs.asked || appLocked) return false;
    await saveNotifyPrefs({ asked: true });
    const answer = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.POST_NOTIFICATIONS);
    if (answer !== PermissionsAndroid.RESULTS.GRANTED) return false;
  }
  return KnightWatch.enabled();
}

/**
 * Whether the service could start at all: some kind of notification is wanted,
 * and Android shows them or has not been asked yet. Without this the app in
 * front would keep looking at its instances for a service that cannot run.
 */
async function startable(): Promise<boolean> {
  if (!KnightWatch || Platform.OS !== 'android') return false;
  const prefs = await loadNotifyPrefs();
  if (!anyKind(prefs)) return false;
  return KnightWatch.enabled() || (Platform.Version >= 33 && !prefs.asked && !appLocked);
}

/** askNotifications puts Android's question up again, for the settings card. */
export async function askNotifications(): Promise<boolean> {
  if (!KnightWatch || Platform.OS !== 'android') return false;
  if (Platform.Version >= 33) {
    const answer = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.POST_NOTIFICATIONS);
    if (answer !== PermissionsAndroid.RESULTS.GRANTED) return false;
  }
  return KnightWatch.enabled();
}

/** Whether Android shows this app's notifications, false where there are none. */
export async function notificationsAllowed(): Promise<boolean> {
  if (!KnightWatch || Platform.OS !== 'android') return false;
  if (Platform.Version >= 33 && !(await PermissionsAndroid.check(PermissionsAndroid.PERMISSIONS.POST_NOTIFICATIONS))) {
    return false;
  }
  return KnightWatch.enabled();
}

/**
 * Starts the service. Only the app in front can, since Android refuses a
 * foreground service to an app in the background; that is why opening the app
 * and adding a download are what start it.
 */
export async function startWatch(): Promise<void> {
  if (!KnightWatch || KnightWatch.running() || AppState.currentState !== 'active') return;
  const prefs = await loadNotifyPrefs();
  if (!anyKind(prefs) || !(await mayNotify(prefs))) return;
  const t = await translator();
  nameChannels(t);
  startedAt = Date.now();
  delay = FAST_MS;
  KnightWatch.next(delay, true);
  KnightWatch.start(serviceLine(t, going), '');

  const now = await loadNotifyPrefs();
  if (now.stay && !now.batteryAsked && !KnightWatch.batteryExempt()) {
    await saveNotifyPrefs({ batteryAsked: true });
    batteryAsk?.();
  }
}

let batteryAsk: (() => void) | null = null;

/**
 * onBatteryAsk registers what the app shows the one time it offers the way to
 * battery optimisation: right after "Stay connected" first started the
 * service, when it is clear what the setting is for.
 */
export function onBatteryAsk(handler: () => void): void {
  batteryAsk = handler;
}

/** Stops the service, for the settings card when every kind is switched off,
 *  and keeps a restart of the phone from starting it again. */
export function stopWatch(): void {
  if (!KnightWatch) return;
  KnightWatch.autostart(false);
  if (KnightWatch.running()) KnightWatch.stop();
  forget();
}

/**
 * Keeps the watch going from the app in front: it tells the watch which
 * instance is on screen, and while the service is not running it starts it,
 * at once with "Stay connected" on and otherwise as soon as a look every
 * CHECK_MS finds something on the go.
 */
export function useWatch(connectionOnScreen: string | null, locked: boolean): void {
  useEffect(() => {
    onScreen = connectionOnScreen;
  }, [connectionOnScreen]);

  useEffect(() => {
    appLocked = locked;
    if (!KnightWatch) return;
    let checking = false;
    const check = async () => {
      if (checking || AppState.currentState !== 'active' || KnightWatch?.running()) return;
      checking = true;
      try {
        await backupIfDue().catch(() => {});
        if (!(await startable())) return;
        // With "Stay connected" the service runs whatever the instances are
        // doing; without it, only once a look finds something on the go.
        const stay = (await loadNotifyPrefs()).stay && (await listConnections()).length > 0;
        if (stay || (await watchPass().catch(() => false))) await startWatch();
      } finally {
        checking = false;
      }
    };
    void check();
    const timer = setInterval(check, CHECK_MS);
    const sub = AppState.addEventListener('change', (s) => {
      if (s !== 'active') return;
      // Nothing looked while the app was away, unless the service did.
      if (!KnightWatch?.running()) forget();
      void check();
    });
    return () => {
      clearInterval(timer);
      sub.remove();
    };
  }, [locked]);
}

/**
 * Hands every tapped notification to `onOpen`: the one that started the app,
 * and any that arrive while it runs.
 */
export function useOpenRequests(onOpen: (request: OpenRequest) => void): void {
  const handler = useRef(onOpen);
  handler.current = onOpen;
  useEffect(() => {
    if (!KnightWatch) return;
    const take = () => {
      const request = KnightWatch?.takeOpen();
      if (request) handler.current(request);
    };
    take();
    const sub = KnightWatch.addListener('onOpen', take);
    const app = AppState.addEventListener('change', (s) => {
      if (s === 'active') take();
    });
    return () => {
      sub.remove();
      app.remove();
    };
  }, []);
}
