import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';
import type { GlyphProps } from '../lib/glyphs';
import logoUrl from '../assets/logo.svg';
import { ApiError, fetchAbout, fetchTasks, pairedBetweenCalls, type InstanceAbout, type Task } from '../lib/api';
import { inRemoteWindow } from '../lib/basePath';
import { fmtDate, fmtSpeed } from '../lib/format';
import { hueVars } from '../lib/appearance';
import { useT, type TranslationKey } from '../lib/i18n';
import { Button, LabelBadge, Modal, useTooltip } from './ui';
import {
  IconBrowser,
  IconClose,
  IconContainer,
  IconEye,
  IconInfo,
  IconPhone,
  IconServer,
  IconTabApp,
} from '../lib/icons';
import { StatePill } from './StatePill';
import { RemoteWindow } from './RemoteWindow';
import { RemovalButton, type Removal } from './InstanceRemoval';

// What each kind of instance calls itself, keyed by what an instance reports
// (api.instanceKind) and by what the two clients announce themselves as,
// "mobile" and "extension".
const KINDS: Record<string, TranslationKey> = {
  mobile: 'instances.kind.mobile',
  desktop: 'instances.kind.desktop',
  container: 'instances.kind.container',
  server: 'instances.kind.server',
  extension: 'instances.kind.extension',
};

interface Stats {
  online: boolean;
  /**
   * The peer answered with 401 or 403, typically because changing its password
   * revoked the pairing token. The fix is re-pairing, not checking cables.
   */
  /** Whether the instance answered that it has not approved this one yet. */
  waiting: boolean;
  /** Whether it is a desktop app whose window waits for the master password. */
  locked: boolean;
  active: number;
  total: number;
  speed: number;
}

// usePeerStats polls one instance for its live figures; a null base polls nothing.
export function usePeerStats(base: string | null): Stats | null {
  const [stats, setStats] = useState<Stats | null>(null);
  useEffect(() => {
    if (base === null) return;
    let alive = true;
    const load = async () => {
      try {
        const list: Task[] = await fetchTasks(base);
        if (!alive) return;
        const running = list.filter((x) => x.status === 'running' || x.status === 'extracting').length;
        const speed = list.reduce((s, x) => s + (x.status === 'running' ? x.speed : 0), 0);
        setStats({ online: true, waiting: false, locked: false, active: running, total: list.length, speed });
      } catch (e) {
        const waiting = e instanceof ApiError && e.code === 'memberPending';
        const locked = e instanceof ApiError && e.code === 'desktopLocked';
        if (alive) setStats({ online: false, waiting, locked, active: 0, total: 0, speed: 0 });
      }
    };
    load();
    const iv = setInterval(load, 3000);
    return () => {
      alive = false;
      clearInterval(iv);
    };
  }, [base]);
  return stats;
}

// InstanceRow is the quiet form used where instances are a summary rather than
// the subject of the page: the name and the state badge the Instances page shows.
export function InstanceRow({
  name,
  base,
  onOpen,
  local = false,
}: {
  name: string;
  base: string;
  onOpen?: () => void;
  /** The row of this instance, which answers whoever shows the page. */
  local?: boolean;
}) {
  const { t } = useT();
  // This instance answers whoever shows the row, and a remote window may not
  // ask another one, so there the list of reachable instances has to do.
  const known = local || inRemoteWindow();
  const stats = usePeerStats(known ? null : base);
  const online = known || (stats?.online ?? false);
  const waiting = !local && (stats?.waiting ?? false);
  const locked = !local && (stats?.locked ?? false);
  const checking = !known && stats === null;
  const state = online
    ? t('instances.connected')
    : checking
      ? t('instances.checking')
      : waiting
        ? t('instances.notApproved')
        : locked
          ? t('instances.locked')
          : t('instances.notReachable');

  const body = (
    <>
      <span className="min-w-0 flex-1 truncate text-[14px] text-stone-text">{name}</span>
      <LabelBadge
        label={state}
        tip={waiting ? t('instances.notApprovedTip') : locked ? t('instances.lockedTip') : undefined}
        tone={online ? 'ok' : checking || waiting || locked ? undefined : 'fail'}
        hue={waiting || locked ? 3 : undefined}
      />
    </>
  );
  return (
    <>
      {onOpen ? (
        <button
          onClick={onOpen}
          className="flex w-full items-center gap-2.5 px-4 py-4 text-start transition-colors hover:bg-hover"
        >
          {body}
        </button>
      ) : (
        <div className="flex items-center gap-2.5 px-4 py-4">{body}</div>
      )}
    </>
  );
}

/**
 * Tile is the shape every card of the instance grid shares: the mark at the
 * start edge, the name with its state and the badge of its kind, one line of
 * facts, the figures in a row and the buttons at the bottom end. It is a card
 * of its own on the page, so it owns a place in the palette. The grid gives
 * every card one height, so the buttons line up. Nothing lifts under the
 * pointer, since the card is no control (check-card-hover.mjs).
 */
function Tile({
  entry,
  hot,
  hue,
  mark,
  name,
  eyebrow,
  state,
  facts,
  figures,
  actions,
}: {
  /** The key the card shares with its node in the net (`data-nk`). */
  entry: string;
  hot: boolean;
  hue: number;
  mark: ReactNode;
  name: string;
  eyebrow?: string;
  state: ReactNode;
  facts: string[];
  figures?: ReactNode;
  actions?: ReactNode;
}) {
  const said = facts.filter(Boolean);
  return (
    <div
      data-nk={entry}
      data-new="instance-cards"
      // An outline, since a shadow utility would take the card's own away.
      className={`glim-card glim-hue flex flex-col overflow-hidden ${hot ? 'outline-2 -outline-offset-2 outline-accent' : ''}`}
      style={hueVars(hue) as CSSProperties}
    >
      <div className="flex items-start">
        {/* Level with the name rather than centred, so the mark stands in one
            place on every card whatever the card holds. */}
        <div data-new="card-logo" className="flex shrink-0 ps-4 pt-7 max-sm:pt-5">
          {mark}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-4 p-7 max-sm:p-5">
          {/* The name is never cut short: the badges move under it when the
              two do not fit one line. */}
          <div data-new="card-names" className="flex flex-wrap items-start gap-x-2.5 gap-y-1.5">
            <span className="min-w-0 max-w-full font-semibold text-stone-text [overflow-wrap:anywhere]">{name}</span>
            <span className="ms-auto flex py-px">{state}</span>
          </div>
          {(eyebrow || said.length > 0) && (
            <div className="-mt-3 flex flex-col gap-1">
              {eyebrow && <span className="glim-eyebrow">{eyebrow}</span>}
              {said.length > 0 && (
                <div className="text-xs text-stone-textMuted">
                  {said.map((fact, i) => (
                    <span key={i}>
                      {i > 0 && ' · '}
                      <span dir="auto">{fact}</span>
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}
          {/* A figure that does not fit moves to the next line rather than
              running into its neighbour's label. */}
          {figures && <div className="flex flex-wrap items-baseline gap-x-7 gap-y-3">{figures}</div>}
        </div>
      </div>
      {actions && <div className="mx-5 mb-5 mt-auto flex flex-wrap items-center justify-end gap-2">{actions}</div>}
    </div>
  );
}

/** The KnightLoader mark at the card's start edge, the same on every card of an
 *  instance. */
function CardLogo() {
  // h-26 matches the sidebar's brand mark (check-mark-scale.mjs); a larger
  // mark squeezes the figures together.
  return <img src={logoUrl} alt="" aria-hidden className="h-26 w-auto" />;
}

/** The state of an instance or a device that is in the group but not there
 *  now. It is grey rather than red, since being closed is no fault. */
function NotReachableState() {
  const { t } = useT();
  return (
    <span data-new="inactive-state" className="inline-flex">
      <StatePill label={t('instances.notReachable')} tone="neutral" />
    </span>
  );
}

/** The state of an instance that has not answered its first call yet. */
export function CheckingState() {
  const { t } = useT();
  return (
    <span data-new="checking-state" className="inline-flex">
      <StatePill label={t('instances.checking')} tone="neutral" />
    </span>
  );
}

const lastSeenOf = (t: ReturnType<typeof useT>['t'], unix: number) =>
  t('instances.lastSeen', { time: fmtDate(new Date(unix * 1000).toISOString()) });

/** The state pill with the way to the instance before it: directly, through
 *  the relay or over Yggdrasil. */
function StateWithRoute({ route, children }: { route?: string; children: ReactNode }) {
  return (
    <span data-new="instance-badges" className="flex shrink-0 items-center gap-1.5">
      {route && (
        <span data-new="instance-route" className="inline-flex">
          <StatePill label={route} tone="neutral" />
        </span>
      )}
      {children}
    </span>
  );
}

// useAbout asks an instance once what it is, what it runs on and which release
// it runs. An instance on a release without the route answers nothing, and its
// card names it by what it announced to the group.
function useAbout(base: string | null): InstanceAbout | null {
  const [about, setAbout] = useState<InstanceAbout | null>(null);
  useEffect(() => {
    if (base === null) return;
    let alive = true;
    fetchAbout(base)
      .then((got) => alive && setAbout(got))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [base]);
  return about;
}

function Figure({ value, label }: { value: ReactNode; label: string }) {
  return (
    <div className="shrink-0">
      <div className="glim-num text-sm font-semibold text-stone-text">{value}</div>
      <div className="glim-eyebrow">{label}</div>
    </div>
  );
}

function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-t border-stone-border py-2.5 first:border-t-0 first:pt-0">
      <dt className="shrink-0 text-sm text-stone-textSub">{label}</dt>
      <dd className="min-w-0 break-words text-end text-sm text-stone-text">{children}</dd>
    </div>
  );
}

// InstanceCard shows one instance: its state, how it is reached, and three
// live figures. What does not fit a compact card opens in a window.
export function InstanceCard({
  entry,
  name,
  route,
  base,
  onOpen,
  remote,
  removal,
  onRemoved,
  onReach,
  hot = false,
  hue = 0,
  isSelf = false,
  local = false,
  deployment,
}: {
  /** The key the card shares with its node in the net. */
  entry: string;
  /** A peer's displayName or name, never the raw relay address. */
  name: string;
  /** What the instance is, "container", "server" or "desktop", when it is known. */
  deployment?: string;
  /** How this instance reaches it, directly or through the relay. Empty on
   *  the card of the instance being viewed. */
  route?: string;
  base: string;
  onOpen?: () => void;
  /** The member id whose whole interface Open shows in a window here while the
   *  instance answers. onOpen stays the way while it does not. */
  remote?: string;
  /** What its Remove takes out; without it the card has no such button, as
   *  the card of this instance has none. */
  removal?: Removal;
  /** Called once the instance is out of the group. */
  onRemoved?: () => void;
  /** Tells the page whether the instance answers, for its node in the net. */
  onReach?: (online: boolean) => void;
  /** The pointer or the focus is on the instance's node in the net. */
  hot?: boolean;
  /** The card's place in the palette, counted along the grid. */
  hue?: number;
  /** Marks the card of the instance being viewed. */
  isSelf?: boolean;
  /** The card of this instance, which answers whoever shows the page, so its
   *  state needs no call. */
  local?: boolean;
}) {
  const { t } = useT();
  // A remote window may not ask another instance, and the list that names it
  // holds only those within reach.
  const listed = !local && inRemoteWindow();
  const stats = usePeerStats(listed ? null : base);
  const about = useAbout(listed ? null : base);
  const [details, setDetails] = useState(false);
  const [windowed, setWindowed] = useState(false);
  const online = local || listed || (stats?.online ?? false);
  const open = remote && online ? () => setWindowed(true) : onOpen;
  const waiting = !local && (stats?.waiting ?? false);
  const locked = !local && (stats?.locked ?? false);
  const answered = listed || stats !== null;
  useEffect(() => {
    if (answered) onReach?.(online);
  }, [answered, online]);

  // "Not approved yet" and "Locked" are neither up nor down: the instance is
  // there and waits for its owner, which the pill's bubble says.
  const state = online ? (
    <StatePill label={t('instances.connected')} tone="ok" />
  ) : !answered ? (
    <CheckingState />
  ) : waiting ? (
    <StatePill label={t('instances.notApproved')} tone="warn" tip={t('instances.notApprovedTip')} />
  ) : locked ? (
    <StatePill label={t('instances.locked')} tone="warn" tip={t('instances.lockedTip')} />
  ) : (
    <StatePill label={t('instances.notReachable')} tone="fail" />
  );
  const kindKey = KINDS[about?.kind || deployment || ''];
  const kind = kindKey ? t(kindKey) : '';
  const figures = !listed && (
    <>
      <Figure value={stats?.active ?? '-'} label={t('instances.metricActive')} />
      <Figure value={stats?.total ?? '-'} label={t('instances.metricTasks')} />
      <Figure value={stats ? fmtSpeed(stats.speed) || '0' : '-'} label={t('instances.metricSpeed')} />
    </>
  );

  const openButton = open && (
    <Button kind="secondary" icon={<IconEye />} onClick={open}>
      {t('instances.open')}
    </Button>
  );

  return (
    <>
      <Tile
        entry={entry}
        hot={hot}
        hue={hue}
        mark={<CardLogo />}
        name={name}
        eyebrow={isSelf ? t('instances.thisInstance') : undefined}
        state={<StateWithRoute route={route}>{state}</StateWithRoute>}
        facts={[about?.system ?? '', kind, about?.version ?? '']}
        figures={figures}
        actions={
          <>
            {!isSelf && (
              <Button kind="secondary" icon={<IconInfo />} onClick={() => setDetails(true)}>
                {t('instances.details')}
              </Button>
            )}
            {removal && onRemoved && <RemovalButton removal={removal} onRemoved={onRemoved} />}
            {open &&
              (remote ? (
                <span data-new="remote-window" className="inline-flex">
                  {openButton}
                </span>
              ) : (
                openButton
              ))}
          </>
        }
      />
      {windowed && remote && <RemoteWindow memberId={remote} name={name} onClose={() => setWindowed(false)} />}
      {details && (
        <Modal
          title={name}
          onClose={() => setDetails(false)}
          footer={
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.close')} onClick={() => setDetails(false)} />
          }
        >
          <dl className="flex flex-col">
            <DetailRow label={t('columns.status')}>
              <span className="inline-flex">{state}</span>
            </DetailRow>
            {kind && <DetailRow label={t('events.filterLabel')}>{kind}</DetailRow>}
            {route && <DetailRow label={t('columns.connection')}>{route}</DetailRow>}
          </dl>
          {waiting && <p className="text-sm text-stone-textSub">{t('instances.notApprovedTip')}</p>}
          {figures && (
            <div className="flex flex-wrap items-baseline gap-x-7 gap-y-3 rounded-[var(--radius-control)] bg-stone-surface2 px-4 py-3">
              {figures}
            </div>
          )}
        </Modal>
      )}
    </>
  );
}

// AppCard shows a phone or browser extension that joined the group with the
// phrase: its name, whether it is there now and when it last was. It serves no
// downloads, so it has no figures and nothing to open. It wears the
// KnightLoader mark like every card, since it is KnightLoader's own app, and
// its glyph beside the state.
export function AppCard({
  entry,
  name,
  deployment,
  connected,
  approved,
  lastSeen,
  system,
  version,
  removal,
  onRemoved,
  hot = false,
  hue = 0,
}: {
  /** The key the card shares with its node in the net. */
  entry: string;
  name: string;
  /** "mobile" or "extension". */
  deployment: string;
  connected: boolean;
  /** Whether its key was let into the group. */
  approved: boolean;
  /** Unix seconds. */
  lastSeen: number;
  /** A phone's Android and app version, where it said them. */
  system?: string;
  version?: string;
  removal: Removal;
  onRemoved: () => void;
  hot?: boolean;
  /** The card's place in the palette, counted along the grid. */
  hue?: number;
}) {
  const { t } = useT();
  const state = connected ? (
    <StatePill label={t('instances.connected')} tone="ok" />
  ) : pairedBetweenCalls({ deployment, connected, approved }) ? (
    <StatePill label={t('instances.paired')} tone="ok" tip={t('instances.extensionPairedTip')} />
  ) : (
    <NotReachableState />
  );
  return (
    <Tile
      entry={entry}
      hot={hot}
      hue={hue}
      mark={
        <span data-new="app-logo" className="flex">
          <CardLogo />
        </span>
      }
      name={name}
      state={<StateWithRoute>{state}</StateWithRoute>}
      facts={[system || (KINDS[deployment] ? t(KINDS[deployment]) : ''), version ?? '', lastSeenOf(t, lastSeen)]}
      actions={
        <RemovalButton removal={removal} onRemoved={onRemoved} />
      }
    />
  );
}

// AwayCard shows an instance of the group that is not there now, such as a
// desktop app that was closed: what it last said about itself and when it was
// last seen. It has nothing to open or count until it comes back.
export function AwayCard({
  entry,
  name,
  deployment,
  lastSeen,
  removal,
  onRemoved,
  hot = false,
  hue = 0,
}: {
  /** The key the card shares with its node in the net. */
  entry: string;
  name: string;
  deployment: string;
  /** Unix seconds. */
  lastSeen: number;
  removal: Removal;
  onRemoved: () => void;
  hot?: boolean;
  /** The card's place in the palette, counted along the grid. */
  hue?: number;
}) {
  const { t } = useT();
  return (
    <Tile
      entry={entry}
      hot={hot}
      hue={hue}
      mark={<CardLogo />}
      name={name}
      state={
        <StateWithRoute>
          <NotReachableState />
        </StateWithRoute>
      }
      facts={[KINDS[deployment] ? t(KINDS[deployment]) : '', lastSeenOf(t, lastSeen)]}
      actions={
        <RemovalButton removal={removal} onRemoved={onRemoved} />
      }
    />
  );
}
