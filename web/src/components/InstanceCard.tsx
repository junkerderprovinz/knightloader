import { useEffect, useState, type ReactNode } from 'react';
import { InstanceCard as GlimInstanceCard } from '@glimstone/react/InstanceCard';
import { fetchAbout, pairedBetweenCalls, type InstanceAbout } from '../lib/api';
import { inRemoteWindow } from '../lib/basePath';
import { fmtDate, fmtSpeed } from '../lib/format';
import { useT, type TranslationKey } from '../lib/i18n';
import { IconClose, IconInfo } from '../lib/icons';
import { askPeer, type PeerStats } from '../lib/peerStats';
import { usePhoneLayout } from '../lib/phoneLayout';
import { RemovalButton, type Removal } from './InstanceRemoval';
import { LogoMark } from './LogoMark';
import { RemoteWindow } from './RemoteWindow';
import { StatePill } from './StatePill';
import { Button, Modal } from './ui';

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

// usePeerStats polls one instance for its live figures; a null base polls nothing.
function usePeerStats(base: string | null): PeerStats | null {
  const [stats, setStats] = useState<PeerStats | null>(null);
  useEffect(() => {
    if (base === null) return;
    let alive = true;
    const load = async () => {
      const got = await askPeer(base);
      if (alive) setStats(got);
    };
    void load();
    const iv = setInterval(load, 3000);
    return () => {
      alive = false;
      clearInterval(iv);
    };
  }, [base]);
  return stats;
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
function CheckingState() {
  const { t } = useT();
  return (
    <span data-new="checking-state" className="inline-flex">
      <StatePill label={t('instances.checking')} tone="neutral" />
    </span>
  );
}

const lastSeenOf = (t: ReturnType<typeof useT>['t'], unix: number) =>
  t('instances.lastSeen', { time: fmtDate(new Date(unix * 1000).toISOString()) });

/** The state with the way to the instance before it: directly, through the
 *  relay or over Yggdrasil. */
function StateWithRoute({ route, children }: { route?: string; children: ReactNode }) {
  return (
    <span data-new="instance-badges" className="contents">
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
  const phone = usePhoneLayout();
  const online = local || listed || stats?.reach === 'online';
  const open = remote && online ? () => setWindowed(true) : onOpen;
  const waiting = !local && stats?.reach === 'waiting';
  const locked = !local && stats?.reach === 'locked';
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
  const figures = listed
    ? []
    : [
        { value: String(stats?.active ?? '-'), label: t('instances.metricActive') },
        { value: String(stats?.total ?? '-'), label: t('instances.metricTasks') },
        { value: stats ? fmtSpeed(stats.speed) || '0' : '-', label: t('instances.metricSpeed') },
      ];

  return (
    <>
      <GlimInstanceCard
        data-nk={entry}
        {...(remote ? { 'data-new': 'remote-window' } : { 'data-new': 'instance-cards' })}
        lit={hot}
        hueIndex={hue}
        logo={<LogoMark data-new="card-logo" />}
        name={name}
        eyebrow={kind}
        system={about?.system}
        badges={
          <>
            {isSelf && <StatePill label={t('instances.thisInstance')} tone="neutral" />}
            <StateWithRoute route={route}>{state}</StateWithRoute>
          </>
        }
        facts={[about?.version]}
        figures={figures}
        actions={
          !isSelf && (
            <>
              <Button kind="secondary" icon={<IconInfo />} onClick={() => setDetails(true)}>
                {t('instances.details')}
              </Button>
              {removal && onRemoved && <RemovalButton removal={removal} onRemoved={onRemoved} />}
            </>
          )
        }
        onOpen={open}
        opensWhole={phone}
        text={{ open: t('instances.open') }}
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
          {figures.length > 0 && (
            <dl className="glim-instance-figures">
              {figures.map(({ value, label }) => (
                <div key={label}>
                  <dt>{label}</dt>
                  <dd className="glim-num">
                    <bdi>{value}</bdi>
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </Modal>
      )}
    </>
  );
}

// AppCard shows a phone or browser extension that joined the group with the
// phrase: its name, whether it is there now and when it last was. It serves no
// downloads, so it has no figures and nothing to open.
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
    <GlimInstanceCard
      data-nk={entry}
      lit={hot}
      hueIndex={hue}
      logo={<LogoMark data-new="app-logo" />}
      name={name}
      eyebrow={system || (KINDS[deployment] ? t(KINDS[deployment]) : '')}
      badges={<StateWithRoute>{state}</StateWithRoute>}
      facts={[version, lastSeenOf(t, lastSeen)]}
      actions={<RemovalButton removal={removal} onRemoved={onRemoved} />}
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
    <GlimInstanceCard
      data-nk={entry}
      lit={hot}
      hueIndex={hue}
      logo={<LogoMark />}
      name={name}
      eyebrow={KINDS[deployment] ? t(KINDS[deployment]) : ''}
      badges={<StateWithRoute><NotReachableState /></StateWithRoute>}
      facts={[lastSeenOf(t, lastSeen)]}
      actions={<RemovalButton removal={removal} onRemoved={onRemoved} />}
    />
  );
}
