import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { createPortal } from 'react-dom';
import {
  answerCaptcha,
  captchaWidgetUrl,
  connectWS,
  fetchCaptchaPhone,
  fetchCaptchas,
  phoneOnly,
  refreshCaptchas,
  reportCaptchaUnanswerable,
  skipCaptcha,
  withdrawCaptchaUnanswerable,
  type CaptchaBrowserPayload,
  type CaptchaChallenge,
  type CaptchaImagePayload,
  type CaptchaPasswordPayload,
  type CaptchaResolution,
  type CaptchaSolverRefusal,
  type CaptchaSolverReport,
  type CaptchaUnsupportedPayload,
  type CaptchaWidgetPayload,
  type TestCaptchaResult,
} from '../lib/api';
import { Button, InfoBubble, Modal, TextInput } from './ui';
import { SignInBrowserWindow } from './SignInBrowserWindow';
import { IconCaptchaTimer, IconClose, IconEmpty, IconForward, IconGlobe, IconRetry } from '../lib/icons';
import { isDesktop } from '../lib/desktop';
import { useT, type TranslationKey } from '../lib/i18n';
import { captchaIsNew, forgetCaptcha, seedCaptchasSeen } from '../lib/notify';
import { useToast } from '../lib/toast';
import { isOnTop } from '../lib/windowStack';

// The captcha prompt for internal/captcha, mounted once in Layout.tsx. The
// countdown pauses while the answer field has focus. A 'widget' challenge runs
// in an iframe of routes_captcha_widget.go's page, which posts its answer back;
// this file never runs a vendor script.
//
// A 'click' answer is {x:int,y:int} for one point and {x:int[],y:int[]} for
// several. Kind does not say which the source expects, so the number of
// clicked points decides.
//
// The socket reports whether this tab is in the foreground: with "only when
// nobody is watching" on, the paid solvers wait while it is, for every captcha
// but a Turnstile, which only the phone app can show. In the desktop app the shell
// reports its window instead, since a webview's visibilityState is not
// reliable.

// Go's encoding/json writes a zero time.Time as year 1 rather than omitting it.
const GO_ZERO_YEAR = 1;

function expiryMs(iso: string | undefined): number | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() <= GO_ZERO_YEAR) return null;
  return d.getTime();
}

function fmtCountdown(totalSeconds: number): string {
  const m = Math.floor(totalSeconds / 60);
  const s = totalSeconds % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

// pickCurrent orders like internal/captcha.Store.List: nearest expiry first,
// unknown deadlines last, ties on id.
function pickCurrent(challenges: Record<string, CaptchaChallenge>): CaptchaChallenge | undefined {
  const list = Object.values(challenges);
  list.sort((a, b) => {
    const ea = expiryMs(a.expiresAt);
    const eb = expiryMs(b.expiresAt);
    if (ea === null && eb === null) return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
    if (ea === null) return 1;
    if (eb === null) return -1;
    if (ea !== eb) return ea - eb;
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
  return list[0];
}

// The challenge somebody picked from the overview's list. It is shown ahead of
// the one that runs out first for as long as it waits.
let picked: string | null = null;
const pickListeners = new Set<() => void>();

/** showCaptcha brings one waiting challenge to the front of the captcha window. */
export function showCaptcha(id: string): void {
  picked = id;
  for (const l of pickListeners) l();
}

function onPick(l: () => void): () => void {
  pickListeners.add(l);
  return () => pickListeners.delete(l);
}

// The downloads, by task id, whose captcha in this window only the phone app
// can show. The window is mounted once and already holds the list, so the rows
// of the download list read it from here.
let phoneTasks: ReadonlySet<string> = new Set();
const phoneListeners = new Set<() => void>();

function setPhoneTasks(next: ReadonlySet<string>) {
  if (next.size === phoneTasks.size && [...next].every((id) => phoneTasks.has(id))) return;
  phoneTasks = next;
  for (const l of phoneListeners) l();
}

function onPhoneTasks(l: () => void): () => void {
  phoneListeners.add(l);
  return () => phoneListeners.delete(l);
}

/** usePhoneCaptchas is the downloads, by task id, waiting on a captcha only the phone app can show. */
export function usePhoneCaptchas(): ReadonlySet<string> {
  return useSyncExternalStore(onPhoneTasks, () => phoneTasks, () => phoneTasks);
}

// How often the window asks again whether a phone for a Turnstile is about.
const PHONE_POLL_MS = 30_000;

// The widget page's error details that mean the vendor was never reached, as
// opposed to a code the vendor sent back.
const UNREACHABLE = ['script', 'timeout', 'network'];

// Why the widget page gave up on a challenge before loading anything.
const UNSOLVABLE_WHY: Partial<Record<string, TranslationKey>> = {
  vendor: 'captcha.unsolvableVendor',
  turnstile: 'captcha.unsolvableTurnstile',
  action: 'captcha.unsolvableAction',
};

interface ClickPoint {
  // Fractions of the rendered image, converted to natural pixels on submit.
  xFrac: number;
  yFrac: number;
}

/**
 * SolverStatus says what the paid solvers are doing with the challenge on
 * screen: waiting for the person watching, solving it, or done without an
 * answer, with each solver's reason in the bubble. The why speaks to somebody
 * who can answer the challenge, so it is left out where nobody can.
 */
export function SolverStatus({
  report,
  now,
  answerable,
}: {
  report: CaptchaSolverReport;
  now: number;
  answerable: boolean;
}) {
  const { t } = useT();

  function line(r: CaptchaSolverRefusal): string {
    if (r.code === 'unsupported') return t('captcha.solverUnsupported', { solver: r.solver });
    if (r.code === 'noAnswer') return t('captcha.solverNoAnswer', { solver: r.solver });
    if (r.code === 'failed') return t('captcha.solverFailed', { solver: r.solver });
    const reason = r.detail ? `${r.detail} (${r.code})` : r.code;
    return t(r.taken ? 'captcha.solverGaveUp' : 'captcha.solverRefused', { solver: r.solver, reason });
  }

  // The solvers stop at one that may hold the task, so there is one at most.
  const taken = report.refusals?.find((r) => r.taken);
  let text: string;
  let hint: string | undefined;
  if (report.state === 'waiting') {
    const until = expiryMs(report.until);
    const left = until === null ? 0 : Math.max(0, Math.round((until - now) / 1000));
    text = t('captcha.solverWaiting', { time: fmtCountdown(left) });
    hint = t('captcha.solverWaitingHint');
  } else if (report.state === 'solving') {
    text = t('captcha.solverSolving', { solver: report.solver ?? '?' });
    hint = t('captcha.solverSolvingHint');
  } else if (taken) {
    text = t('captcha.solverStoppedTaken', { solver: taken.solver });
    hint = t('captcha.solverNotPassedOn', { solver: taken.solver });
  } else {
    text = t('captcha.solverStopped');
  }
  if (!answerable) hint = undefined;
  const lines = (report.refusals ?? []).map(line);

  return (
    <p className="flex items-center gap-1.5 text-meta text-stone-textMuted">
      <span dir="auto">{text}</span>
      {(hint || lines.length > 0) && (
        <InfoBubble
          label={text}
          tip={
            <span className="flex flex-col gap-1.5">
              {hint && <span>{hint}</span>}
              {lines.map((l, i) => (
                <span key={i} dir="auto">
                  {l}
                </span>
              ))}
            </span>
          }
        />
      )}
    </p>
  );
}

/** What a test captcha's answer came to, naming the captcha account that gave
 *  it. */
export function testResultText(t: ReturnType<typeof useT>['t'], r: TestCaptchaResult): string {
  const vars = { want: r.want, given: r.given, solver: r.solver ?? '' };
  if (r.widget && r.correct) return t(r.solver ? 'captcha.testWidgetSolverRight' : 'captcha.testWidgetRight', vars);
  if (r.solver) return t(r.correct ? 'captcha.testSolverRight' : 'captcha.testSolverWrong', vars);
  return t(r.correct ? 'captcha.testRight' : 'captcha.testWrong', vars);
}

export function CaptchaModal() {
  const { t, lang } = useT();
  const { toast } = useToast();

  const [challenges, setChallenges] = useState<Record<string, CaptchaChallenge>>({});
  const [now, setNow] = useState(() => Date.now());
  const [answer, setAnswer] = useState('');
  const [points, setPoints] = useState<ClickPoint[]>([]);
  const [browsing, setBrowsing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [widgetStatus, setWidgetStatus] = useState<'loading' | 'ready' | 'expired' | 'error' | 'unsolvable'>(
    'loading',
  );
  const [widgetError, setWidgetError] = useState<string | null>(null);
  const [widgetKey, setWidgetKey] = useState(0);
  const imgRef = useRef<HTMLImageElement>(null);
  const answerRef = useRef<HTMLInputElement>(null);
  // The widgets this window told the instance it cannot load. Only these are
  // taken back when a widget loads, since another window's report is about a
  // window this one cannot see.
  const reported = useRef(new Set<string>());
  // A test captcha's result comes with the answer's response, which arrives
  // even while the socket is down. The broadcast of a result shown that way
  // is dropped, and one that comes while the answer is on its way is held in
  // case the response is lost.
  const answering = useRef(new Map<string, TestCaptchaResult | null>());
  const shownHere = useRef(new Set<string>());

  useEffect(() => {
    setPhoneTasks(new Set(Object.values(challenges).flatMap((c) => (c.taskId && phoneOnly(c) ? [c.taskId] : []))));
  }, [challenges]);
  useEffect(() => () => setPhoneTasks(new Set()), []);

  const front = useSyncExternalStore(onPick, () => picked);
  const current = useMemo(
    () => (front !== null ? challenges[front] : undefined) ?? pickCurrent(challenges),
    [challenges, front],
  );
  const moreWaiting = Math.max(0, Object.keys(challenges).length - (current ? 1 : 0));

  // A Turnstile waits for a phone, so the window says when none that shows one
  // has called lately. Asked again now and then, since a phone may turn up.
  const waitsForPhone = current !== undefined && phoneOnly(current);
  const [phoneAbout, setPhoneAbout] = useState(true);
  useEffect(() => {
    if (!waitsForPhone) return;
    let live = true;
    const read = () =>
      fetchCaptchaPhone().then(
        (r) => live && setPhoneAbout(r.turnstile === true),
        () => {},
      );
    read();
    const timer = setInterval(read, PHONE_POLL_MS);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [waitsForPhone]);

  // The socket below opens once, and t changes when a language finishes
  // loading or is switched, so its handler reads the current one from here.
  const words = useRef(t);
  words.current = t;

  // "snapshot" arrives on every reconnect without a subscription (Hub.SendTo),
  // and refetching then drops challenges resolved while the socket was down.
  useEffect(() => {
    let live = true;
    const applyList = (list: CaptchaChallenge[]) => {
      // Pending challenges are not arrivals. Seeded regardless of `live`, since
      // the set is module-scoped and must survive a StrictMode remount.
      seedCaptchasSeen(list.map((c) => c.id));
      if (live) setChallenges(Object.fromEntries(list.map((c) => [c.id, c])));
    };
    fetchCaptchas().then(applyList);
    const close = connectWS(
      (type, data) => {
        const t = words.current;
        if (type === 'snapshot') {
          fetchCaptchas().then(applyList);
        } else if (type === 'captcha') {
          const c = data as CaptchaChallenge;
          setChallenges((p) => ({ ...p, [c.id]: c }));
          // The server also broadcasts changed challenges every two seconds,
          // so only a new id notifies.
          if (captchaIsNew(c.id)) toast(t('captcha.waiting', { host: c.host || '?' }), 'info', 'captcha-needs-answer');
        } else if (type === 'captchaResolved') {
          const r = data as CaptchaResolution;
          forgetCaptcha(r.id);
          reported.current.delete(r.id);
          setChallenges((p) => {
            if (!(r.id in p)) return p;
            const n = { ...p };
            delete n[r.id];
            return n;
          });
          // Solved, expired and aborted follow a click that already gave
          // feedback; only a timeout or a resolution elsewhere needs a word,
          // and a test captcha's result, whoever answered it.
          if (r.test) {
            if (answering.current.has(r.id)) answering.current.set(r.id, r.test);
            else if (!shownHere.current.delete(r.id)) {
              toast(testResultText(t, r.test), r.test.correct ? 'ok' : 'fail', 'captcha-resolved');
            }
          } else if (r.reason === 'timedOut') {
            // 'info' styling, but a critical kind that quiet mode never hides:
            // the download is now stuck. Nothing waits on a test captcha.
            const kind = r.testCaptcha ? 'captcha-resolved' : 'captcha-failed';
            toast(t('captcha.timedOut', { host: r.host }), 'info', kind);
          } else if (r.reason === 'resolved') {
            toast(t('captcha.resolvedElsewhere', { host: r.host }), 'info', 'captcha-resolved');
          }
        }
      },
      ['captcha', 'captchaResolved'],
      !isDesktop(),
    );
    return () => {
      live = false;
      close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // A typed answer or clicked point must not carry over to another challenge.
  useEffect(() => {
    setAnswer('');
    setPoints([]);
    setBrowsing(false);
    setWidgetStatus('loading');
    setWidgetError(null);
    setWidgetKey((k) => k + 1);
  }, [current?.id]);

  // A captcha arrives by itself, possibly under a window somebody is typing in,
  // such as the folder chooser or the command palette. The answer box takes the
  // focus only where this window is the top one.
  useEffect(() => {
    const el = answerRef.current;
    if (el && isOnTop(el)) el.focus();
  }, [current?.id, current?.kind]);

  // Ticks only while a real deadline is on screen: the captcha's own, or when
  // a waiting solver takes over.
  const solverWaiting = current?.solver?.state === 'waiting';
  useEffect(() => {
    if (!current || (expiryMs(current.expiresAt) === null && !solverWaiting)) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [current?.id, current?.expiresAt, solverWaiting]);

  // The widget answers by postMessage, trusted only from this origin: the
  // page's frame-ancestors CSP does not protect what this side receives.
  useEffect(() => {
    if (!current || current.kind !== 'widget') return;
    const id = current.id;
    function onMessage(e: MessageEvent) {
      if (e.origin !== window.location.origin) return;
      const d = e.data as { source?: string; id?: string; kind?: string; detail?: string } | null;
      if (!d || d.source !== 'knightloader-captcha-widget' || d.id !== id) return;
      if (d.kind === 'ready') setWidgetStatus('ready');
      else if (d.kind === 'loaded') {
        if (reported.current.delete(id)) withdrawCaptchaUnanswerable(id).catch(() => {});
      } else if (d.kind === 'expired') setWidgetStatus('expired');
      else if (d.kind === 'error' || d.kind === 'unsolvable') {
        setWidgetStatus(d.kind);
        setWidgetError(d.detail ?? null);
        // A widget that will not load here cannot be answered here, so the
        // paid solvers need not wait for this window, until a refresh loads it
        // after all. Reported here rather than from widgetStatus, which still
        // says error for a render once the next captcha is up. The window
        // already says so, which is all a failed report could add.
        if (d.kind === 'error') {
          reported.current.add(id);
          reportCaptchaUnanswerable(id).catch(() => {});
        }
      } else if (d.kind === 'solved' && d.detail) {
        answerCaptcha(id, d.detail).then(
          ({ stillValid }) => {
            if (!stillValid) toast(t('captcha.tooLate'), 'fail', 'captcha-failed');
          },
          () => toast(t('captcha.networkError'), 'fail', 'captcha-failed'),
        );
      }
    }
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [current?.id, current?.kind, toast, t]);

  if (!current) return null;

  const remaining = (() => {
    const em = expiryMs(current.expiresAt);
    return em === null ? null : Math.max(0, Math.round((em - now) / 1000));
  })();

  function submitText(): string {
    if (current!.kind !== 'click') return answer;
    const img = imgRef.current;
    const w = img?.naturalWidth || 0;
    const h = img?.naturalHeight || 0;
    if (points.length <= 1) {
      const p = points[0];
      return JSON.stringify({ x: p ? Math.round(p.xFrac * w) : 0, y: p ? Math.round(p.yFrac * h) : 0 });
    }
    return JSON.stringify({
      x: points.map((p) => Math.round(p.xFrac * w)),
      y: points.map((p) => Math.round(p.yFrac * h)),
    });
  }

  async function handleContinue() {
    setBusy(true);
    const id = current!.id;
    if (current!.test) answering.current.set(id, null);
    try {
      const { stillValid, test } = await answerCaptcha(id, submitText());
      if (test) {
        toast(testResultText(t, test), test.correct ? 'ok' : 'fail', 'captcha-resolved');
        if (!answering.current.get(id)) shownHere.current.add(id);
      } else if (!stillValid) {
        toast(t('captcha.tooLate'), 'fail', 'captcha-failed');
        // Another answer settled the test first; its result came with the
        // broadcast.
        const held = answering.current.get(id);
        if (held) toast(testResultText(t, held), held.correct ? 'ok' : 'fail', 'captcha-resolved');
      }
      // The challenge leaves through the "captchaResolved" broadcast.
    } catch {
      const test = answering.current.get(id);
      if (test) toast(testResultText(t, test), test.correct ? 'ok' : 'fail', 'captcha-resolved');
      else toast(t('captcha.networkError'), 'fail', 'captcha-failed');
    } finally {
      answering.current.delete(id);
      setBusy(false);
    }
  }

  async function handleSkip() {
    setBusy(true);
    try {
      await skipCaptcha(current!.id);
    } catch {
      toast(t('captcha.networkError'), 'fail', 'captcha-failed');
    } finally {
      setBusy(false);
    }
  }

  async function handleRefresh() {
    setBusy(true);
    try {
      const list = await refreshCaptchas();
      setChallenges(Object.fromEntries(list.map((c) => [c.id, c])));
      setWidgetStatus('loading');
      setWidgetError(null);
      setWidgetKey((k) => k + 1);
    } catch {
      toast(t('captcha.networkError'), 'fail', 'captcha-failed');
    } finally {
      setBusy(false);
    }
  }

  const password = current.kind === 'password' ? (current.payload as CaptchaPasswordPayload | undefined) : undefined;
  const typed = current.kind === 'image' || current.kind === 'password';
  const showContinue = typed || current.kind === 'click';
  const continueDisabled = busy || (typed ? answer.trim() === '' : points.length === 0);
  const title =
    moreWaiting > 0
      ? t('captcha.titleMore', { n: moreWaiting })
      : t(
          current.kind === 'password'
            ? 'captcha.passwordTitle'
            : current.kind === 'browser'
              ? 'captcha.browserTitle'
              : 'captcha.title',
        );
  const page = current.kind === 'browser' ? (current.payload as CaptchaBrowserPayload | undefined) : undefined;
  const widget = current.kind === 'widget' ? (current.payload as CaptchaWidgetPayload | undefined) : undefined;
  // Under this instance's address the widget page renders reCAPTCHA and
  // hCaptcha only, so a Turnstile is left to the phone app and the solvers
  // without loading it.
  const turnstile = phoneOnly(current);
  const unsolvable = turnstile || widgetStatus === 'unsolvable';
  const why = turnstile
    ? 'captcha.unsolvableTurnstile'
    : widgetStatus === 'unsolvable' && widgetError
      ? UNSOLVABLE_WHY[widgetError]
      : undefined;
  // A score-based reCAPTCHA has nothing to click: the page asks for the token
  // itself.
  const widgetHint = widget?.v3Action ? t('captcha.widgetScoreHint') : t('captcha.widgetHint');
  const hint =
    current.kind === 'click'
      ? t('captcha.clickHint')
      : current.kind === 'password'
        ? t('captcha.passwordHint')
      : current.kind === 'browser'
        ? t('captcha.browserHint')
      : current.kind === 'widget' && !turnstile
        ? widgetHint
        : current.kind === 'unsupported' || turnstile
          ? t('captcha.unsupportedHint')
          : undefined;

  return (
    <Modal title={title} hint={hint} closeOnBackdrop={false} onClose={() => handleSkip()}
      footer={
        <>
          {/* The forward button ends the row, so the clock goes first. */}
          {remaining !== null && (
            <span className="inline-flex shrink-0 items-center gap-1 text-meta text-stone-textMuted">
              <IconCaptchaTimer width={12} height={12} />
              {fmtCountdown(remaining)}
            </span>
          )}
          <span className="flex-1" />
          <Button
            kind="secondary"
            labelled
            icon={<IconClose />}
            title={t('captcha.cancel')}
            onClick={() => handleSkip()}
            disabled={busy}
          />
          {/* Refresh neither answers nor cancels, so it sits between them. */}
          {current.kind !== 'browser' && (
            <Button
              data-new="captcha-refresh"
              kind="secondary"
              icon={<IconRetry width={16} height={16} />}
              onClick={handleRefresh}
              disabled={busy}
            >
              {t('captcha.refresh')}
            </Button>
          )}
          {page && (
            <Button kind="primary" icon={<IconGlobe />} onClick={() => setBrowsing(true)} disabled={busy || browsing}>
              {t('captcha.browserOpen')}
            </Button>
          )}
          {showContinue && (
            <Button kind="primary" icon={<IconForward />} onClick={handleContinue} disabled={continueDisabled}>
              {t('captcha.continue')}
            </Button>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-1">
        <p className="text-sm text-stone-text" dir="auto">
          {current.test
            ? t(current.kind === 'widget' ? 'captcha.testForWidget' : 'captcha.testFor')
            : current.kind === 'password'
              ? password?.folder
                ? t('captcha.passwordFor', { host: current.host || '?', folder: password.folder })
                : t('captcha.passwordForUnnamed', { host: current.host || '?' })
              : current.kind === 'browser'
                ? t('captcha.browserFor', { host: current.host || '?' })
                : t('captcha.forHost', { host: current.host || '?' })}
        </p>
        {current.prompt && (
          <p className="text-xs text-stone-textSub" dir="auto">
            {current.prompt}
          </p>
        )}
        {current.solver && <SolverStatus report={current.solver} now={now} answerable={!unsolvable} />}
      </div>

      {current.kind === 'image' && (
        <div className="flex flex-col gap-3">
          <div className="flex justify-center overflow-hidden rounded-[var(--radius-control)] bg-white p-2">
            <img
              src={(current.payload as CaptchaImagePayload | undefined)?.dataUrl}
              alt={t('captcha.title')}
              className="max-w-full"
            />
          </div>
          <TextInput
            value={answer}
            onChange={(e) => setAnswer(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !continueDisabled) handleContinue();
            }}
            placeholder={t('captcha.answerPlaceholder')}
            aria-label={t('captcha.answerLabel')}
            ref={answerRef}
          />
        </div>
      )}

      {/* Out to <body>, as the sign-in button opens it: a window drawn
          inside this one would be held to its box. */}
      {page &&
        browsing &&
        createPortal(
          <SignInBrowserWindow
            site={{
              id: page.site,
              name: current.host,
              host: current.host,
              loginUrl: page.url,
              domains: [],
              state: 'signedOut',
              unreadable: [],
              readsBrowsers: false,
              listed: false,
            }}
            title={t('captcha.browserWindowTitle', { host: current.host || '?' })}
            hint={t('captcha.browserHint')}
            onClose={() => setBrowsing(false)}
          />,
          document.body,
        )}

      {current.kind === 'password' && (
        <div className="flex flex-col gap-2">
          {password?.wrong && (
            <p className="text-xs text-statusFail" role="alert">
              {t('captcha.passwordWrong')}
            </p>
          )}
          <TextInput
            type="password"
            autoComplete="off"
            value={answer}
            onChange={(e) => setAnswer(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !continueDisabled) handleContinue();
            }}
            aria-label={t('captcha.passwordLabel')}
            ref={answerRef}
          />
        </div>
      )}

      {current.kind === 'click' && (
        <div className="flex flex-col gap-2">
          <div className="flex justify-center overflow-hidden rounded-[var(--radius-control)] bg-white p-2">
            <div className="relative inline-block">
              <img
                ref={imgRef}
                src={(current.payload as CaptchaImagePayload | undefined)?.dataUrl}
                alt={t('captcha.title')}
                draggable={false}
                className="block max-w-full cursor-crosshair select-none"
                onClick={(e) => {
                  const rect = e.currentTarget.getBoundingClientRect();
                  setPoints((p) => [
                    ...p,
                    { xFrac: (e.clientX - rect.left) / rect.width, yFrac: (e.clientY - rect.top) / rect.height },
                  ]);
                }}
              />
              {points.map((p, i) => (
                <span
                  key={i}
                  className="pointer-events-none absolute h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-[var(--radius-pill)] bg-accent ring-2 ring-white"
                  style={{ left: `${p.xFrac * 100}%`, top: `${p.yFrac * 100}%` }}
                />
              ))}
            </div>
          </div>
          <div className="flex items-center gap-3">
            <span className="text-meta text-stone-textMuted">{t('captcha.clickCount', { n: points.length })}</span>
            {points.length > 0 && (
              <Button kind="secondary" icon={<IconEmpty />} onClick={() => setPoints([])}>
                {t('captcha.clickClear')}
              </Button>
            )}
          </div>
        </div>
      )}

      {current.kind === 'widget' && widgetStatus !== 'error' && !unsolvable && (
        <div className="flex flex-col gap-2">
          <div className="overflow-hidden rounded-[var(--radius-control)] bg-white">
            <iframe
              key={widgetKey}
              src={captchaWidgetUrl(current, lang)}
              title={t('captcha.title')}
              className="h-72 w-full border-0"
              onLoad={() => setWidgetStatus((s) => (s === 'loading' ? 'ready' : s))}
            />
          </div>
          {widgetStatus === 'expired' && <p className="text-meta text-statusFail">{t('captcha.tooLate')}</p>}
        </div>
      )}

      {current.kind === 'widget' && widgetStatus === 'error' && !turnstile && (
        <p className="flex items-center gap-1.5 text-sm text-statusFail">
          {t('captcha.widgetUnavailable')}
          <InfoBubble
            tip={
              !widgetError || UNREACHABLE.includes(widgetError)
                ? t('captcha.widgetUnreachable')
                : t('captcha.widgetRefused', { code: widgetError })
            }
          />
        </p>
      )}

      {current.kind === 'widget' && unsolvable && (
        <p className="flex items-center gap-1.5 text-sm text-stone-text">
          {t(turnstile ? 'captcha.phoneOnly' : 'captcha.unsolvable')}
          {why && <InfoBubble tip={t(why)} />}
        </p>
      )}
      {turnstile && !phoneAbout && <p className="text-sm text-statusFail">{t('captcha.noPhone')}</p>}

      {current.kind === 'unsupported' && (
        <p className="text-sm text-stone-text">
          {t('captcha.unsupported', { vendor: (current.payload as CaptchaUnsupportedPayload | undefined)?.vendor || '?' })}
        </p>
      )}
    </Modal>
  );
}
