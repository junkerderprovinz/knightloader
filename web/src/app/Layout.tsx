import { useEffect, useRef, useState, type Ref } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Sidebar } from '../components/Sidebar';
import { QueueBar } from '../components/QueueBar';
import { QuickSettings } from '../components/QuickSettings';
import { SpeedMeter } from '../components/SpeedGraph';
import { VolumeMeter } from '../components/VolumeMeter';
import { CaptchaModal } from '../components/CaptchaModal';
import { CommandDispatcher } from '../components/CommandDispatcher';
import { CommandPalette } from '../components/CommandPalette';
import { GlobalIntake } from '../components/GlobalIntake';
import { IdleActionBanner } from '../components/IdleActionBanner';
import { OnboardingWizard } from '../components/OnboardingWizard';
import { WhatsNew } from '../components/whatsnew/WhatsNew';
import { PageActionsProvider, PageActionsSlot } from '../components/PageActions';
import { ShellSideProvider } from '../components/ShellSide';
import { StatusStrip } from '../components/StatusStrip';
import { InfoBubble, SectionTitle } from '../components/ui';
import { PageBoundary } from './PageBoundary';
import { connectWS, fetchSettings, patchSettings, type Task } from '../lib/api';
import {
  applyAccent,
  applyGlyphs,
  applyLayout,
  applyLight,
  applyRainbow,
  applyShape,
  applyTone,
  applyToneStrength,
  cacheAppearance,
  rainbowFromSettings,
  readCachedDisco,
} from '../lib/appearance';
import { onShowPage, onUpdateReady, useTrayWords } from '../lib/desktop';
import { applyDisco } from '../lib/disco';
import { InstanceProvider, useInstanceScope } from '../lib/instance';
import { setListCards } from '../lib/listCards';
import { getTheme, onThemeChange, type Theme } from '../lib/theme';
import { uploadOf } from '../lib/speedHistory';
import { applySpeedLines, linesFromSettings } from '../lib/speedLines';
import { useToast } from '../lib/toast';
import { useExtractionToasts } from '../lib/useExtractionToasts';
import { useTasks } from '../lib/useTasks';
import { useT } from '../lib/i18n';

// Global completion toasts: watch the local task stream and notify when a
// download finishes or fails (transition only, so the initial snapshot is quiet).
function useCompletionToasts() {
  const { toast } = useToast();
  const { t } = useT();
  const prev = useRef<Record<string, string>>({});
  useEffect(() => {
    // The snapshot is a direct send and arrives without being in kinds.
    return connectWS(
      (type, data) => {
        if (type === 'snapshot') {
          prev.current = Object.fromEntries((data ?? []).map((t: Task) => [t.id, t.status]));
        } else if (type === 'task') {
          const before = prev.current[data.id];
          prev.current[data.id] = data.status;
          if (before && before !== data.status) {
            const name = data.name || t('nav.downloads');
            // The task target lets the event log jump to the row. The stream
            // has no base, so the id is always one on this instance.
            if (data.status === 'done')
              toast(t('downloads.finished', { name }), 'ok', 'download-done', undefined, { kind: 'task', id: data.id });
            else if (data.status === 'error')
              toast(t('downloads.failed', { name }), 'fail', 'download-failed', undefined, { kind: 'task', id: data.id });
          }
        } else if (type === 'removed') {
          delete prev.current[data.id];
        }
      },
      ['task', 'removed'],
    );
  }, [toast, t]);
}

// Shape, accent, light, glyph style and layout are server settings, so they
// follow the instance. They are applied here at the top so every page gets
// them, not just the settings page.
// Motion and disco are stored in the browser and applyCachedAppearance has
// already applied them.
function useAppearance() {
  useEffect(() => {
    let live = true;
    fetchSettings()
      .then((s) => {
        if (!live) return;
        const rainbow = rainbowFromSettings(s);
        applyShape(s.shape);
        applyAccent(s.accent);
        applyLight(s.light);
        applyGlyphs(s.glyphs);
        applyLayout(s.layout);
        applyToneStrength(s.toneStrength);
        applyTone(s.tone);
        applySpeedLines(linesFromSettings(s), s.accent);
        applyRainbow(rainbow);
        // A running walk takes up the server's palette where it is.
        applyDisco(readCachedDisco());
        // Cached so the next load paints the chosen look immediately instead of
        // flashing the default while this request is in flight.
        cacheAppearance(s.shape, s.accent, rainbow, undefined, s.light, s.glyphs, s.layout, s.tone, s.toneStrength);
        // An instance older than the switches has both cards on.
        setListCards({ finished: s.finishedCard !== false, torrents: s.torrentCard !== false });
        // An instance that holds no theme yet takes this browser's.
        if (!s.theme) recordTheme(getTheme());
      })
      .catch(() => {
        // The cached look from the last successful load stays.
      });
    return () => {
      live = false;
    };
  }, []);
  useEffect(() => onThemeChange(recordTheme), []);
}

/**
 * recordTheme tells the instance which theme was chosen here. Each browser
 * keeps its own, but the instance holds the one chosen last for the clients
 * that follow its look; a failed write leaves it on the one before.
 */
function recordTheme(theme: Theme): void {
  patchSettings({ theme }).catch(() => {});
}

/**
 * ShellSpeed is the shell bar's speed curve, summed over the running tasks of
 * the shell's scope, with what its torrents upload. Its own component, so a
 * websocket frame redraws the curve and not the whole bar.
 */
function ShellSpeed({ instance }: { instance: string }) {
  const tasks = useTasks(instance);
  let speed = 0;
  for (const id in tasks) {
    if (tasks[id].status === 'running') speed += tasks[id].speed;
  }
  // The history is seeded only for the local instance, since /api/stats/speed
  // is not forwarded; a peer's curve starts live.
  return <SpeedMeter value={speed} upload={uploadOf(Object.values(tasks))} instance={instance} />;
}

// The page's side padding. Beside the rail the start tops the frame's 1rem
// gutter up to the 2rem GlimStone keeps between the settings list and its page
// (--space-12), so every page stands as far from the rail as that page from
// its list.
const pageInset = 'sm:px-6 md:ps-[calc(var(--space-12)-var(--page-gutter))] md:pe-8';

/**
 * The download page's head card with the transport controls and the speed
 * curve. It sits above the keyed page div, which remounts on navigation, so
 * the controls keep their state; outside Downloads it is hidden rather than
 * unmounted for the same reason.
 *
 * It is as tall as its content: the squares, or the meter with its two lines of
 * figures, whichever is taller. The meter sets a height of its own and reaches
 * into the card's padding (SpeedGraph.tsx); the curve inside it takes none
 * (check-stretched-svg-height.mjs), so a wider card is not a taller one. In a
 * narrow window the meter wraps under the squares, and the row gap makes up
 * for the part of the padding it takes.
 *
 * The page's totals card stands to its right through `side` (ShellSide.tsx), as
 * wide as its figures need, while the graph takes the rest of the row; it
 * wraps under the graph where the row is too narrow for both.
 */
function ShellBar({ visible, side }: { visible: boolean; side: Ref<HTMLDivElement> }) {
  const { t } = useT();
  const { instance } = useInstanceScope();
  // The settings and volume routes are not forwarded to peers.
  const local = instance === '';
  return (
    <div className={`mb-6 flex-wrap gap-6 md:mb-8 ${pageInset} ${visible ? 'flex' : 'hidden'}`}>
      <div
        role="region"
        aria-label={t('shell.bar')}
        className="glim-card relative flex min-w-0 flex-[1_1_36rem] flex-wrap items-center gap-6 p-5"
      >
        {/* Out of the flow, so the badge takes no place in the row. */}
        <div className="absolute start-5 top-0">
          <SectionTitle hue={2}>{t('shell.speedBadge')}</SectionTitle>
        </div>
        {/* Named only when it is not this machine, so it stands out when it
            matters. */}
        {instance && (
          <span className="flex items-center gap-2">
            <span className="glim-eyebrow">{t('shell.scope')}</span>
            {/* dir="auto": the peer's name may be in a right-to-left script. */}
            <span className="text-xs font-medium text-stone-text" dir="auto">
              {instance}
            </span>
            <InfoBubble tip={t('shell.scopeHint')} />
          </span>
        )}

        <div className="flex flex-col gap-2">
          {/* The squares wrap rather than run out of a very narrow card. */}
          <div className="flex flex-wrap items-center gap-2">
            <QueueBar />
            {local && <QuickSettings />}
          </div>
          {local && <VolumeMeter />}
        </div>

        {/* The curve takes the rest of the row, up to the card's end edge. */}
        <ShellSpeed instance={instance} />
      </div>
      <div ref={side} className="flex max-w-full flex-none flex-col empty:hidden" />
    </div>
  );
}

// The desktop build downloads a newer release in the background and says so
// once it waits for the next start, which reaches people who never open
// Settings.
function useUpdateReadyToast() {
  const { toast } = useToast();
  const { t } = useT();
  useEffect(() => onUpdateReady((version) => toast(t('settings.look.updatesReady', { version }), 'info')), [toast, t]);
}

// A click on the desktop app's corner popup brings the window up on the
// collector, whichever page it was left on.
function useShowPage() {
  const navigate = useNavigate();
  useEffect(() => onShowPage((path) => navigate(path)), [navigate]);
}

export function Layout() {
  const location = useLocation();
  useCompletionToasts();
  // Here rather than per page, so unpacking is watched on every page.
  useExtractionToasts();
  useUpdateReadyToast();
  useShowPage();
  // The desktop app draws the tray menu in the language shown here.
  useTrayWords(useT().t);
  useAppearance();
  // Keyed on the section, not the path: the key replays the enter animation
  // by remounting, which would throw away a section's state on every click
  // between its own sub-pages, such as the settings tabs.
  const section = location.pathname.split('/')[1] ?? '';
  // Settings owns its frame: its tab rail is a full-height column flush with
  // the sidebar, which the padded, page-scrolling wrapper below cannot give.
  // pages/Settings.tsx scrolls its own content column.
  const ownsFrame = section === 'settings';
  const [actionSlot, setActionSlot] = useState<HTMLDivElement | null>(null);
  const [sideSlot, setSideSlot] = useState<HTMLDivElement | null>(null);
  // The download list and the link collector scroll inside their own cards, so
  // those pages get exactly the height left under the shell bar, which only
  // Downloads shows. With min-h-full instead, a long list pushes the page past
  // the frame and the list never scrolls itself. On a phone the collector's
  // form, figures and filters stack above its list and would leave it two
  // rows, so below `md` that page scrolls as a whole (Collector.tsx).
  const height =
    section === 'downloads'
      ? 'min-h-0 flex-1'
      : section === 'collector'
        ? 'min-h-full shrink-0 md:min-h-0 md:flex-1'
        : 'min-h-full shrink-0';
  return (
    // Wraps the bar and the outlet, so both agree on the instance.
    <InstanceProvider>
      {/* The frame holds the spacing (GlimStone 1.8.0: the rail is a card, 1rem
          all round), so the gap between rail and content and the gap around
          both are one number. On a phone the rail is a bar under the page,
          and the dynamic height keeps it above the browser's own toolbar. */}
      <div className="glim-shell flex h-[calc(100dvh-var(--window-bar))] flex-col gap-[var(--page-gutter)] overflow-hidden bg-stone-ground p-[var(--page-gutter)] md:flex-row">
        <Sidebar />
        <main
          className={`-mt-[var(--page-gutter)] flex min-w-0 flex-1 flex-col ${ownsFrame ? 'overflow-hidden' : 'overflow-y-auto pt-[var(--page-gutter)]'}`}
        >
          <ShellBar visible={section === 'downloads'} side={setSideSlot} />
          {/* flex flex-col lets a fitted page fill the height with flex-grow
              (Downloads.tsx, Collector.tsx), which a percentage height would
              not do reliably through an auto-height parent. The frame still
              scrolls past a fitted page whose content is taller than the
              window.

              The column reaches up through the gutter and pads its top by
              the same 1rem, so the first card's edge meets the sidebar's top
              line and the badge rising over that edge stays whole. No bottom
              padding, so the last card ends level with the sidebar. Settings
              pads its own scrolling column the same way. */}
          <PageActionsProvider slot={actionSlot}>
            <ShellSideProvider slot={sideSlot}>
              <div
                key={section}
                className={
                  ownsFrame
                    ? 'glim-page-enter flex h-full w-full min-h-0 flex-col'
                    : `glim-page-enter flex w-full flex-col ${pageInset} ${height}`
                }
              >
                <PageBoundary>
                  <Outlet />
                </PageBoundary>
              </div>
            </ShellSideProvider>
          </PageActionsProvider>
          {/* The page's floating actions, with the page's own side padding so
              they end where its cards end. No height: every page here reaches
              the foot of the column. Settings holds a slot of its own in the
              column it scrolls. */}
          {!ownsFrame && <PageActionsSlot ref={setActionSlot} className={`h-0 ${pageInset}`} />}
        </main>
      </div>
      {/* Mounted once, outside the keyed page div, so navigation does not
          remount them: the captcha dialog, the paste and drop listeners, the
          activity strip, the end-of-queue banner, the first-run tour, what an
          update brought, the command palette and the keyboard dispatcher. */}
      <CaptchaModal />
      <GlobalIntake />
      <StatusStrip />
      <IdleActionBanner />
      <OnboardingWizard />
      <WhatsNew />
      <CommandPalette />
      {/* Handles every command shortcut except the palette's own mod+k, which
          CommandPalette listens for itself. */}
      <CommandDispatcher />
    </InstanceProvider>
  );
}
