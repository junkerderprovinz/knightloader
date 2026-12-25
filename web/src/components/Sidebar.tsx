import { NavLink } from 'react-router-dom';
import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { LOGO_SCOPE_ID, logoInline } from '../lib/logoInline';
import { hueVars } from '../lib/appearance';
import { setHidden, useHidden } from '../lib/sidebarPrefs';
import { seedLabelModes, useLabelMode, type LabelMode } from '../lib/labelModes';
import { asSpeedUnit, setSpeedUnit } from '../lib/speedUnit';
import { useTooltip } from './ui';
import { usePhoneLayout } from '../lib/phoneLayout';
import { usePhonePlaces } from '../lib/phonePlaces';
import { useT } from '../lib/i18n';
import { fetchSettings } from '../lib/api';
import { signOut } from '../lib/signin/note';
import { useSignedIn } from '../lib/signin/useSignedIn';
import { useTasks } from '../lib/useTasks';
import { countTasks, openDownloads } from '../lib/needs';
import { useNeeds } from '../lib/useNeeds';
import { useSettled } from '../lib/useSettled';
import { EventBell } from './EventBell';
import {
  IconDashboard,
  IconCollector,
  IconDownloadArrow,
  IconFleet,
  IconAccounts,
  IconGear,
  IconSignOut,
} from '../lib/icons';

/**
 * useDrawAndStrike is the sidebar logo's easter egg: press and hold to draw the
 * blade, release to swing it. A short press still navigates home. The animation
 * is CSS (.kl-egg in index.css), so it follows the motion setting; this hook
 * only picks the state.
 */
function useDrawAndStrike(): {
  state: 'idle' | 'draw' | 'strike';
  onPointerDown: () => void;
  onPointerUp: () => void;
  onPointerCancel: () => void;
  onClick: (e: React.MouseEvent) => void;
} {
  const [state, setState] = useState<'idle' | 'draw' | 'strike'>('idle');
  const hold = useRef<number | undefined>(undefined);
  const done = useRef<number | undefined>(undefined);
  const suppress = useRef(false);

  useEffect(
    () => () => {
      window.clearTimeout(hold.current);
      window.clearTimeout(done.current);
    },
    [],
  );

  // The impact keyframe of .kl-egg's strike: 16% of the 540ms swing.
  const IMPACT_MS = 86;

  // Shudders the rail's rows one after another from the impact, down through
  // the pages and on through the rows at its foot.
  function shove() {
    document.querySelectorAll('[data-nav-rail] > *').forEach((el, i) => {
      window.setTimeout(() => {
        el.classList.add('kl-egg-struck');
        window.setTimeout(() => el.classList.remove('kl-egg-struck'), 400);
      }, IMPACT_MS + i * 45);
    });
  }

  return {
    state,
    onPointerDown: () => {
      suppress.current = false;
      window.clearTimeout(hold.current);
      // Longer than an ordinary click.
      hold.current = window.setTimeout(() => {
        suppress.current = true;
        setState('draw');
      }, 320);
    },
    onPointerUp: () => {
      window.clearTimeout(hold.current);
      setState((cur) => {
        if (cur !== 'draw') return cur;
        window.clearTimeout(done.current);
        done.current = window.setTimeout(() => setState('idle'), 700);
        shove();
        return 'strike';
      });
    },
    onPointerCancel: () => {
      window.clearTimeout(hold.current);
      setState((cur) => (cur === 'draw' ? 'idle' : cur));
    },
    onClick: (e) => {
      // Only the click that ends a hold is swallowed.
      if (!suppress.current) return;
      suppress.current = false;
      e.preventDefault();
    },
  };
}

// The rail's row classes, exported for EventBell.tsx's row. The active row is
// filled with the accent. No `gap` here: the centred modes need none, and two
// gap utilities on one element resolve by stylesheet order.
export const navBase =
  'glim-nav-row relative flex items-center rounded-[var(--radius-pill)] px-3 py-2.5 text-body font-medium transition select-none';
const navActive = 'glim-active bg-accent text-accentContrast';
// The 2px nudge toward the content makes hover readable on a quiet rail.
export const navInactive =
  'text-[var(--sidebar-text)] hover:bg-hover hover:text-stone-text motion-safe:hover:translate-x-0.5 motion-safe:hover:rtl:-translate-x-0.5';

// In rainbow mode the glyph takes the row's hue.
export const navHued = 'glim-hue glim-hue-icon';

// A count wears the colours of the glyph beside it, the accent or the row's
// rainbow hue, with that colour's ink. On the active row, which is filled with
// the colour itself, the two swap.
export const navCount =
  'glim-num rounded-[var(--radius-pill)] bg-accent px-1.5 py-0.5 text-meta font-semibold leading-none text-accentContrast [.glim-active_&]:bg-accentContrast [.glim-active_&]:text-accent';

/**
 * NavLabel renders a row's label for the display mode. In `hover` mode it
 * collapses to zero width inside a centred row and grows back under the
 * pointer, so the glyph slides without anything being measured. The gap comes
 * from its own padding because a collapsed element cannot squeeze a row gap or
 * padding away. The reveal runs on the motion level's label dials
 * (.glim-label-reactive).
 */
export function NavLabel({ label, mode }: { label: string; mode: LabelMode }) {
  if (mode === 'glyph') return null;
  if (mode !== 'hover') return <span className="flex-1">{label}</span>;
  return (
    <span
      className="glim-label-reactive max-w-0 overflow-hidden whitespace-nowrap opacity-0
        group-hover:ps-3 group-hover:max-w-40 group-hover:opacity-100
        group-focus-visible:ps-3 group-focus-visible:max-w-40 group-focus-visible:opacity-100"
    >
      {label}
    </span>
  );
}

// Starting a whole list moves both counts in many small steps; each would
// replay the badge's entrance, so a badge waits for its count to hold still.
const COUNT_SETTLE_MS = 300;

function Item({
  to,
  label,
  icon,
  end,
  badge,
  hue,
  mode,
}: {
  to: string;
  label: string;
  icon: React.ReactNode;
  end?: boolean;
  badge?: number;
  hue: number;
  mode: LabelMode;
}) {
  const centred = mode === 'glyph' || mode === 'hover';
  const count = useSettled(badge ?? 0, COUNT_SETTLE_MS);
  // Only glyph mode gets a tooltip; hover mode reveals the label itself.
  const tip = useTooltip<HTMLAnchorElement>(mode === 'glyph' ? label : undefined);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <NavLink
        to={to}
        end={end}
        style={hueVars(hue) as CSSProperties}
        // Glyph mode has no visible text to name the link, and a name replaces
        // the content, so the badge's count goes into it as well.
        aria-label={mode === 'glyph' ? (count ? `${label} (${count})` : label) : undefined}
        {...(mode === 'glyph' ? tipHoverProps : {})}
        className={({ isActive }) =>
          `${navHued} ${navBase} group ${centred ? 'justify-center' : 'gap-3'} ${isActive ? navActive : navInactive}`
        }
      >
        {mode !== 'text' && icon}
        <NavLabel label={label} mode={mode} />
        {/* In the centred modes the badge pins to the glyph's corner, so the
            glyph stays centred. */}
        {count ? (
          <span
            // A new key per value replays .kl-count's entrance, so the number
            // visibly rolls when it changes.
            key={count}
            className={`kl-count ${navCount} ${centred ? 'absolute end-1 top-1' : ''}`}
          >
            {count}
          </span>
        ) : null}
      </NavLink>
      {tip.node}
    </>
  );
}

export function Sidebar() {
  const { t } = useT();
  const tasks = useTasks('');
  // The overview's own list, so the count here is the number of rows there.
  const needs = useNeeds(tasks).needs.length;

  const locked = useSignedIn();

  // Live stores that the settings tabs update directly; the fetch below only
  // seeds them after a reload.
  const hideAccounts = useHidden('accounts');
  const hideInstances = useHidden('instances');
  const hideOverview = useHidden('overview');
  const mode = useLabelMode('sidebar');
  const egg = useDrawAndStrike();
  useEffect(() => {
    fetchSettings()
      .then((s) => {
        setHidden('accounts', s.hideAccountsFromSidebar);
        setHidden('instances', s.hideInstancesFromSidebar);
        setHidden('overview', s.hideOverviewFromSidebar);
        seedLabelModes(s);
        setSpeedUnit(asSpeedUnit(s.speedUnit));
      })
      .catch(() => {});
  }, []);

  // The overview's own counting, so a badge here and a figure there agree.
  const { collected, active } = useMemo(() => {
    const counts = countTasks(Object.values(tasks), Date.now());
    return { collected: counts.collected, active: openDownloads(counts) };
  }, [tasks]);

  // Only glyph mode narrows the rail; hover mode keeps its width so nothing
  // moves under the pointer.
  const narrow = mode === 'glyph';

  // Hues are counted in render order, so a hidden row leaves no gap in the
  // rainbow.
  let hue = 0;
  const nextHue = () => hue++;

  // Declared outside the conditional sign-out row, since hooks cannot be.
  const signOutTip = useTooltip<HTMLButtonElement>(mode === 'glyph' ? t('auth.signOut') : undefined);
  const { role: _signOutRole, tabIndex: _signOutTabIndex, ...signOutTipProps } = signOutTip.triggerProps;

  // Beside a phone's page the rail would take more than half its width.
  const phone = usePhoneLayout();
  if (phone) return <PhoneBar needs={needs} active={active} collected={collected} />;

  return (
    // GlimStone's rail: the card radius on a stone of its own, with the light
    // engine's edge and no shadow. overflow-hidden keeps the logo inside the rounded
    // corner, which also makes the rail a scroller: anything that opens beside
    // it must portal to <body> (see EventBell.tsx). The narrow width, 85px, is
    // GlimStone's.
    <aside
      className={`glim-sidebar flex h-full shrink-0 flex-col overflow-hidden ${narrow ? 'w-[85px]' : 'w-56'}`}
    >
      {/* The logo above the name; the narrow rail drops the name and shrinks
          the logo to fit. */}
      <NavLink
        to={hideOverview ? '/downloads' : '/'}
        end
        className={`flex flex-col items-center gap-2 ${narrow ? 'px-2 py-4' : 'px-4 py-6'}`}
        onPointerDown={egg.onPointerDown}
        onPointerUp={egg.onPointerUp}
        onPointerLeave={egg.onPointerCancel}
        onPointerCancel={egg.onPointerCancel}
        onClick={egg.onClick}
      >
        {/* Inline SVG rather than <img> so the egg's CSS can move the sword
            alone; see lib/logoInline for the catch. */}
        <span
          className={`kl-egg shrink-0 ${narrow ? 'h-11' : 'h-26'}`}
          id={LOGO_SCOPE_ID}
          data-egg={egg.state}
          dangerouslySetInnerHTML={{ __html: logoInline }}
        />
        {!narrow && <span className="text-xl font-bold tracking-tight text-stone-text">KnightLoader</span>}
      </NavLink>

      <nav data-nav-rail className={`flex flex-col gap-1 flex-1 ${narrow ? 'p-2' : 'p-3'}`}>
        {/* Downloads before the collector, where people look first. */}
        {!hideOverview && <Item to="/" end hue={nextHue()} mode={mode} label={t('nav.overview')} icon={<IconDashboard />} badge={needs} />}
        <Item to="/downloads" hue={nextHue()} mode={mode} label={t('nav.downloads')} icon={<IconDownloadArrow />} badge={active} />
        <Item to="/collector" hue={nextHue()} mode={mode} label={t('nav.collector')} icon={<IconCollector />} badge={collected} />
        {!hideInstances && <Item to="/instances" hue={nextHue()} mode={mode} label={t('nav.instances')} icon={<IconFleet />} />}
        {!hideAccounts && <Item to="/accounts" hue={nextHue()} mode={mode} label={t('nav.accounts')} icon={<IconAccounts />} />}
      </nav>

      <div data-nav-rail className={`flex flex-col gap-1 ${narrow ? 'p-2' : 'p-3'}`}>
        {/* The bell opens a panel rather than a route, so it sits down here. */}
        <EventBell hue={nextHue()} />
        {locked && (
          <>
            <button
              aria-label={mode === 'glyph' ? t('auth.signOut') : undefined}
              {...(mode === 'glyph' ? signOutTipProps : {})}
              onClick={() => void signOut()}
              // Not an Item, since it navigates nowhere, but styled as a rail
              // row. text-start because a <button> centres its text.
              className={`${navHued} ${navBase} ${navInactive} group w-full text-start ${mode === 'glyph' || mode === 'hover' ? 'justify-center' : 'gap-3'}`}
              style={hueVars(nextHue()) as CSSProperties}
            >
              {mode !== 'text' && <IconSignOut />}
              <NavLabel label={t('auth.signOut')} mode={mode} />
            </button>
            {signOutTip.node}
          </>
        )}
        <Item to="/settings" hue={nextHue()} mode={mode} label={t('nav.settings')} icon={<IconGear />} />
      </div>
    </aside>
  );
}

// A segment of the phone's bar. flex-1 and min-w-0 make the segments equal, so
// the filled one keeps its shape from page to page (GlimStone, "The bottom bar").
const barSegment =
  'relative flex min-w-0 flex-1 items-center justify-center rounded-[var(--radius-pill)] transition-colors select-none';
const barIdle = 'text-[var(--sidebar-text)] hover:bg-hover hover:text-stone-text';

/**
 * BarBody is a segment's glyph with its count on the corner. A quarter of a
 * phone holds no page name in German or Greek, so every segment shows its
 * glyph alone, a size larger than the rail's, and takes its word as its name
 * and its tooltip from the caller.
 */
function BarBody({ icon, badge = 0 }: { icon: ReactNode; badge?: number }) {
  // The bar's count is grey and takes the accent on the current segment, as
  // ink on the accent's own contrast, since the segment is filled with the
  // accent.
  const settled = useSettled(badge, COUNT_SETTLE_MS);
  return (
    <span className="relative flex [&>svg]:h-7 [&>svg]:w-7">
      {icon}
      {settled > 0 && (
        <span
          key={settled}
          className={`kl-count glim-num absolute -top-1.5 start-3.5 rounded-[var(--radius-pill)] bg-stone-textSub px-1 py-px text-meta
            font-semibold leading-none text-stone-ground [.glim-active_&]:bg-accentContrast [.glim-active_&]:text-accent`}
        >
          {settled > 99 ? '99+' : settled}
        </span>
      )}
    </span>
  );
}

/** barName is a segment's accessible name. It carries the count, since a name replaces what the segment shows. */
function barName(label: string, count: number): string {
  return count > 0 ? `${label} (${count})` : label;
}

/** BarItem is one destination of the phone's bar. */
function BarItem({
  to,
  end,
  label,
  icon,
  badge = 0,
  hue,
}: {
  to: string;
  end?: boolean;
  label: string;
  icon: ReactNode;
  badge?: number;
  hue: number;
}) {
  const tip = useTooltip<HTMLAnchorElement>(label);
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <NavLink
        to={to}
        end={end}
        style={hueVars(hue) as CSSProperties}
        aria-label={barName(label, badge)}
        {...tipHoverProps}
        className={({ isActive }) => `${navHued} ${barSegment} ${isActive ? navActive : barIdle}`}
      >
        <BarBody icon={icon} badge={badge} />
      </NavLink>
      {tip.node}
    </>
  );
}

/**
 * PhoneBar is the rail at phone width: a card along the bottom, where a thumb
 * reaches it (GlimStone, "The bottom bar"). Every place keeps the colour it
 * has in the rail.
 */
function PhoneBar({ needs, active, collected }: { needs: number; active: number; collected: number }) {
  const { t } = useT();
  const places = usePhonePlaces();
  const items: Record<string, { label: string; icon: ReactNode; badge?: number }> = {
    '/': { label: t('nav.overview'), icon: <IconDashboard />, badge: needs },
    '/downloads': { label: t('nav.downloads'), icon: <IconDownloadArrow />, badge: active },
    '/collector': { label: t('nav.collector'), icon: <IconCollector />, badge: collected },
    '/instances': { label: t('nav.instances'), icon: <IconFleet /> },
    '/accounts': { label: t('nav.accounts'), icon: <IconAccounts /> },
  };
  return (
    // order-last draws it under the page while it stays ahead of the page in
    // the document, where the rail is.
    <nav data-new="phone-bar" className="order-last flex h-12 shrink-0 gap-0.5 rounded-[var(--radius-card)] bg-stone-sidebar p-1">
      {places.map((to, hue) => (
        <BarItem key={to} to={to} end={to === '/'} hue={hue} {...items[to]} />
      ))}
    </nav>
  );
}
