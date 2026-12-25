import { useCallback, useRef, useState, type ReactNode } from 'react';
import { AppState, StyleSheet, View, type StyleProp, type TextStyle } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import Constants from 'expo-constants';
import { ApiError, errorText, fetchAbout, setQueueHalted, type InstanceAbout } from '../api/client';
import { desktopLocked } from '../api/refusal';
import { androidName } from '../api/deviceName';
import type { GroupApp } from '../api/groupApps';
import { followGroups, type Reach } from '../api/groupSync';
import { awayFor, type AwayInstance, type BehindDevice, type Route } from '../api/away';
import { subscribeAllRelays, wakeRelayClients } from '../api/relayClient';
import { memberOptions } from '../storage/relayIdentity';
import { isolate } from '../i18n/bidi';
import { Tip } from '../components/InfoTip';
import { listConnections, loadDefaultConnection, setActiveConnectionId } from '../storage/connections';
import type { ServerConnection } from '../api/types';
import { useAppearance } from '../theme/AppearanceContext';
import { contentMax, useWide } from '../theme/layout';
import { TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import IconBadge, { Plus, Restore } from '../components/IconBadge';
import { Conn } from '../components/rows';
import { AppHead, FAB_ROOM, Fab } from '../components/shell';
import { useSettingsBackup } from '../components/BackupCard';
import SpeedGraph from '../components/SpeedGraph';
import { DefaultBadge, EmptyState, GlimButton, NotchCard, StatusBadge, ThisDeviceBadge, WordBadge } from '../components/glim';
import { aggregate, fetchInstanceStats, fmtBytes, fmtSpeed, type InstanceStats } from '../api/stats';
import { Text } from '../components/Text';
import { Arrive, MovingScroll } from '../components/Moving';
import { openRemoteWindow, windowsOpen } from '../remote/openWindow';

/**
 * The one line under an instance's name: the same four figures, in the same
 * order, as the browser extension's own instance card - state, file count,
 * bytes left, speed. The speed is left to FiguresLine, which keeps it out of
 * the ellipsis. The file count is always shown, zero included, so the row
 * cannot change height the moment a download appears.
 *
 * `undefined` means the numbers have not arrived yet, `null` means they were
 * asked for and did not come. Those are different facts and the line says so
 * rather than drawing zeroes for an instance that is not there.
 */
function statusLine(
  // The catalogue's own key union rather than a loose `string`: a typo in a key
  // would otherwise compile and show an empty line in 42 languages.
  t: ReturnType<typeof useT>['t'],
  s: InstanceStats | null | undefined,
): string {
  if (s === undefined) return '…';
  if (s === null) return t('instance.notReachable');
  const parts: string[] = [];
  if (s.halted) parts.push(t('downloads.queueHalted'));
  else if (s.running > 0) parts.push(t('downloads.queueRunning'));
  parts.push(s.files === 1 ? t('instance.filesOne') : t('instance.files', { n: s.files }));
  if (s.remaining > 0) parts.push(`${fmtBytes(s.remaining)} ${t('instance.left')}`);
  return parts.join(' · ');
}

/**
 * A line of figures that ends in the speed. The figures give way to an
 * ellipsis and the speed never does: in German or Finnish the line is longer
 * than a phone's card, and the speed is the one figure somebody is watching.
 */
function FiguresLine({
  style,
  speed,
  children,
}: {
  style: StyleProp<TextStyle>;
  speed: number;
  children: ReactNode;
}) {
  return (
    <View style={styles.figures}>
      <Text style={[style, styles.figuresRest]} numberOfLines={1}>
        {children}
      </Text>
      {speed > 0 && (
        <Text style={[style, styles.figuresSpeed]} numberOfLines={1}>
          {` · ${fmtSpeed(speed)}`}
        </Text>
      )}
    </View>
  );
}

/**
 * blend lays `over` on `base` at `alpha`, returning an opaque colour.
 *
 * A copy of the one in components/TaskRow.tsx, which carries the reasoning for
 * computing the mix rather than layering a translucent view. The pair belongs
 * beside the palette in theme/tokens.ts, with both call sites reading it from
 * there.
 */
function blend(base: string, over: string, alpha: number): string {
  const b = rgb(base);
  const o = rgb(over);
  if (!b || !o) return base;
  const mix = (x: number, y: number) => Math.round(x + (y - x) * alpha);
  return `rgb(${mix(b.r, o.r)}, ${mix(b.g, o.g)}, ${mix(b.b, o.b)})`;
}

function rgb(hex: string): { r: number; g: number; b: number } | null {
  if (!/^#[0-9a-fA-F]{6}$/.test(hex)) return null;
  const n = parseInt(hex.slice(1), 16);
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

type ConnStatus = 'checking' | 'online' | 'offline' | 'inactive' | 'locked';

type T = ReturnType<typeof useT>['t'];

const ROUTES: Record<Route, Parameters<T>[0]> = {
  direct: 'instance.routeDirect',
  relay: 'instance.routeRelay',
  yggdrasil: 'instance.routeYggdrasil',
};

const KINDS: Partial<Record<string, Parameters<T>[0]>> = {
  container: 'instance.kindContainer',
  server: 'instance.kindServer',
  desktop: 'instance.kindDesktop',
};

/** The line the web interface's card has under an instance's name: what it
 *  runs on, what it is and its release. */
function aboutLine(t: T, a: InstanceAbout | undefined): string {
  if (!a) return '';
  const kind = KINDS[a.kind];
  return [a.system, kind ? t(kind) : '', a.version].filter(Boolean).join(' · ');
}

function openFailure(t: T, e: unknown): string {
  if (e instanceof ApiError && e.code === 'instanceTooOld') return t('instance.remoteTooOld');
  if (e instanceof ApiError && e.code === 'phoneNeedsPassword') return t('instance.remoteNeedsPassword');
  return t('instance.remoteFailed', { reason: errorText(t, e) });
}

// An extension dials the relay only while somebody uses it, so one that is not
// live but approved is paired, not lost. A phone that is not live is away,
// which is no fault.
function deviceStatus(a: GroupApp): 'online' | 'paired' | 'pending' | 'inactive' {
  if (a.connected) return 'online';
  if (!a.approved) return 'pending';
  return a.deployment === 'extension' ? 'paired' : 'inactive';
}

/** What stands under a phone's or an extension's name: the Android and the app
 *  version of a phone, which this one knows of itself, else its kind. */
function deviceLine(t: T, lang: string, a: GroupApp, self: boolean): string {
  const kind = a.deployment === 'mobile' ? t('devices.kindMobile') : t('devices.kindExtension');
  const system = self ? androidName() : a.system;
  const version = self ? Constants.expoConfig?.version : a.version;
  const seen = !a.connected && a.lastSeen > 0 ? t('devices.lastSeen', { time: seenAt(lang, a.lastSeen) }) : '';
  return [system || kind, version, seen].filter(Boolean).join(' · ');
}

// What a device left behind is: a phone or an extension by its kind, an
// instance by its deployment, as the connect screen lists the group's instances.
function behindKind(t: ReturnType<typeof useT>['t'], d: BehindDevice): string {
  if (d.kind === 'mobile') return t('devices.kindMobile');
  if (d.kind === 'extension') return t('devices.kindExtension');
  return d.deployment;
}

/** The card of a phone, an extension or a device left behind, which has nothing to open. */
function DeviceCard({ name, hue, badges, line }: { name: string; hue?: string; badges: ReactNode; line: string }) {
  const { c, card, rainbow } = useAppearance();
  return (
    <Conn
      name={name}
      fill={hue}
      end={<View style={styles.rowBadges}>{badges}</View>}
      lines={line !== '' && <Text style={[styles.rowUrl, { color: c.textMuted }]}>{line}</Text>}
      style={hue && !rainbow.reactive ? { backgroundColor: blend(card.surface2, hue, 0.16) } : null}
    />
  );
}

function seenAt(lang: string, unix: number): string {
  const when = new Date(unix * 1000).toLocaleString(lang, {
    day: 'numeric',
    month: 'numeric',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
  return isolate(when);
}

// The home screen, opened straight from a fresh install rather than the connect
// form, so somebody lands in the app first, empty state included, with the
// connect screen and Settings a badge tap away. A tap on a row makes that
// connection active and opens its Downloads screen; this screen shows no tasks,
// so it stays fast to scan with several boxes on flaky Wi-Fi.
export default function ConnectionsScreen({
  onActivate,
  onAddPress,
  onOpenSettings,
  onRestored,
}: {
  onActivate: (conn: ServerConnection) => void;
  onAddPress: () => void;
  onOpenSettings: () => void;
  /** After a backup replaced the connections and the settings. */
  onRestored: () => void;
}) {
  const { t, lang } = useT();
  const { c, card, accent, corners, hueAt, rainbow, dark, oled } = useAppearance();
  const wide = useWide();
  const [connections, setConnections] = useState<ServerConnection[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [stats, setStats] = useState<Record<string, InstanceStats | null>>({});
  const [why, setWhy] = useState<Record<string, string>>({});
  const [locked, setLocked] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false);
  /** What the last start or stop did, when it did not work. Shown rather than
   *  swallowed: a control that reports nothing cannot be told apart from a
   *  control that does nothing. */

  const [queueError, setQueueError] = useState('');

  const [defaultId, setDefaultId] = useState<string | null>(null);
  // The group's phones and browser extensions, listed by an instance, and
  // this phone's own ids among them, one for each group it is in.
  const [apps, setApps] = useState<GroupApp[]>([]);
  // The instances approved in the group that are not there now, such as a
  // desktop app that was closed.
  const [away, setAway] = useState<AwayInstance[]>([]);
  // The devices that did not follow the group into its fortress before the
  // old pairing closed.
  const [behind, setBehind] = useState<BehindDevice[]>([]);
  const [selfIds, setSelfIds] = useState<string[]>([]);
  // What each instance says it is, asked once it answers, and how the
  // instance the phone sees its group from reaches it, which opens its window.
  const [about, setAbout] = useState<Record<string, InstanceAbout>>({});
  const asked = useRef(new Set<string>());
  const [reach, setReach] = useState<Record<string, Reach>>({});
  const [opening, setOpening] = useState<string | null>(null);
  const [openFailed, setOpenFailed] = useState<Record<string, string>>({});

  // The numbers behind every card and behind the summary above them. Polled
  // rather than streamed, since a socket per instance is a lot of machinery for
  // a five-second refresh of a list somebody glances at. Two calls each: the
  // queue for whether it is halted, /api/queue/counters for the figures and
  // how many captchas are waiting.
  //
  // The list itself is read again on every round too. This screen stays
  // mounted under the stack, so instances paired or removed on another screen
  // would otherwise be missing here, or shown with a badge nobody updates.
  const load = useCallback(async () => {
    const [list, standard] = await Promise.all([listConnections(), loadDefaultConnection()]);
    const mine = await Promise.all([...new Set(list.map((c) => c.relayKey))].map((key) => memberOptions(key)));
    setConnections(list);
    setDefaultId(standard?.id ?? null);
    setSelfIds(mine.map((m) => m.selfId));
    setLoaded(true);
    const figures = async (conns: ServerConnection[]) => {
      const results = await Promise.all(conns.map((conn) => fetchInstanceStats(conn)));
      return conns.map((conn, i) => {
        const r = results[i];
        // The reason, kept rather than dropped: see stats.ts. A swallowed
        // failure leaves a button that refuses looking like a button that
        // does nothing.
        return r.ok
          ? { conn, stats: r.stats, why: '', locked: false }
          : { conn, stats: null, why: errorText(t, r.error), locked: desktopLocked(r.error) };
      });
    };
    const show = (rows: Awaited<ReturnType<typeof figures>>) => {
      setStats((was) => ({ ...was, ...Object.fromEntries(rows.map((r) => [r.conn.id, r.stats])) }));
      setWhy((was) => ({ ...was, ...Object.fromEntries(rows.map((r) => [r.conn.id, r.why])) }));
      setLocked((was) => ({ ...was, ...Object.fromEntries(rows.map((r) => [r.conn.id, r.locked])) }));
    };
    const rows = await figures(list);
    show(rows);
    const reachable = rows.filter((r) => r.stats !== null).map((r) => r.conn);
    for (const conn of reachable) {
      if (asked.current.has(conn.id)) continue;
      asked.current.add(conn.id);
      fetchAbout(conn).then(
        (a) => setAbout((was) => ({ ...was, [conn.id]: a })),
        // An instance on a release without the route says nothing, as on the web.
        () => {},
      );
    }
    reachable.sort((a, b) => Number(b.id === standard?.id) - Number(a.id === standard?.id));
    const groups = await followGroups(list, reachable);
    setApps(groups.apps);
    setAway(groups.away);
    setBehind(groups.behind);
    setReach(groups.reach);
    if (!groups.changed) return;
    // The group gained or lost an instance, so the list is shown as it is now
    // and the new cards get their figures at once rather than in a round.
    const now = await listConnections();
    setConnections(now);
    show(await figures(now.filter((c) => !list.some((o) => o.id === c.id))));
  }, [t]);

  // One round at a time. A relay call can take twenty seconds to fail, longer
  // than the poll's step, and overlapping rounds let a late "not connected"
  // from before an approval land on top of the answer after it. A round asked
  // for while one runs follows it once.
  const running = useRef(false);
  const again = useRef(false);
  const refresh = useCallback(() => {
    if (running.current) {
      again.current = true;
      return;
    }
    running.current = true;
    void load().finally(() => {
      running.current = false;
      if (again.current) {
        again.current = false;
        refresh();
      }
    });
  }, [load]);

  const backup = useSettingsBackup(() => {
    refresh();
    onRestored();
  });

  // Only while the screen is in front, and at once when it comes back: from
  // another screen, from the background, or when a relay connects or sees an
  // instance arrive or go. An approval sends this phone nothing, so the poll
  // is what notices it.
  useFocusEffect(
    useCallback(() => {
      wakeRelayClients();
      refresh();
      const id = setInterval(refresh, 5000);
      const stopRelays = subscribeAllRelays(refresh);
      const foreground = AppState.addEventListener('change', (state) => {
        if (state !== 'active') return;
        wakeRelayClients();
        refresh();
      });
      return () => {
        clearInterval(id);
        stopRelays();
        foreground.remove();
      };
    }, [refresh]),
  );

  const alle = connections.map((conn) => stats[conn.id] ?? null);
  const gesamt = aggregate(alle);

  // One button for the whole group, following the group's own state rather than
  // two controls that are wrong half the time. Halted everywhere means the
  // offer is start; anything else means stop.
  const toggleAll = async () => {
    setBusy(true);
    setQueueError('');
    try {
      const list = await listConnections();
      // Settled rather than all, so one unreachable instance does not cancel
      // the others, and every failure is collected rather than swallowed: a
      // button that fails every time otherwise looks like one that does
      // nothing.
      const results = await Promise.allSettled(list.map((conn) => setQueueHalted(conn, !gesamt.halted)));
      const away: string[] = [];
      const refused: unknown[] = [];
      results.forEach((r, i) => {
        if (r.status === 'fulfilled') return;
        if (r.reason instanceof ApiError) refused.push(r.reason);
        else away.push(list[i].name);
      });
      const lines: string[] = [];
      if (away.length > 0) lines.push(`${t('instance.notReachable')}: ${away.join(', ')}`);
      if (refused.length > 0) lines.push(`${refused.length}/${list.length}: ${errorText(t, refused[0])}`);
      setQueueError(lines.join('\n'));
      refresh();
    } catch (e) {
      setQueueError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const activate = async (conn: ServerConnection) => {
    await setActiveConnectionId(conn.id);
    onActivate(conn);
  };

  const openWindow = async (conn: ServerConnection, via: Reach) => {
    setOpening(conn.id);
    setOpenFailed(({ [conn.id]: _, ...rest }) => rest);
    try {
      const frame = {
        title: t('instance.remoteTitle', { name: conn.name }),
        close: t('common.close'),
        background: c.bg,
        surface: card.surface,
        text: c.text,
        accent,
      };
      await openRemoteWindow(via.opener, conn.instanceId, frame, { dark, oled, lang });
    } catch (e) {
      setOpenFailed((was) => ({ ...was, [conn.id]: openFailure(t, e) }));
    } finally {
      setOpening(null);
    }
  };

  const instanceCard = (item: ServerConnection, index: number) => {
    const st = stats[item.id];
    const gone = st === null ? awayFor(item, away) : undefined;
    const left = st === null && behind.some((d) => d.id === item.instanceId);
    // The same poll as the figures beside it, so an instance that comes
    // back reads Connected with its next answer and the badge never
    // contradicts the line under it.
    const s: ConnStatus =
      st === undefined
        ? 'checking'
        : gone || left
          ? 'inactive'
          : st === null
            ? locked[item.id]
              ? 'locked'
              : 'offline'
            : 'online';
    // Each card owns a position in the palette. The wash is TaskRow's, 16% at
    // rest and 22% while the instance downloads, since the card has no progress
    // bar to carry the colour. Under the reactive reading only a running one is
    // lit.
    const laeuft = st != null && !st.halted && st.running > 0;
    const hue = hueAt(index);
    const via = reach[item.instanceId];
    const facts = aboutLine(t, about[item.id]);
    const reason = st === null && !gone && !left ? why[item.id] : '';
    const quiet = [styles.rowUrl, { color: c.textMuted }];
    return (
      <View key={item.id} style={wide && styles.cellWide}>
        <Conn
          fill={hue ?? undefined}
          name={item.name}
          /* A badge with the word on it rather than a coloured dot: a dot
             asks the reader to know the colour code and says nothing to
             somebody who cannot tell the green from the red. */
          end={
            <View style={styles.rowBadges}>
              {item.id === defaultId && <DefaultBadge />}
              {via && <WordBadge label={t(ROUTES[via.route])} />}
              <StatusBadge status={s} />
            </View>
          }
          lines={
            <>
              {facts !== '' && (
                <Text style={quiet} numberOfLines={1}>
                  {facts}
                </Text>
              )}
              {/* What the instance is doing rather than where the connection
                  goes. The relay address is the same for every card in the
                  list, so it distinguishes nothing while taking the one line
                  that could. Same four figures and the same order as the
                  extension's card. */}
              {!reason && (
                <FiguresLine style={quiet} speed={st?.speed ?? 0}>
                  {/* Ahead of the figures and in the warn colour: a captcha
                      holds a download until somebody answers it. */}
                  {st && st.captchas > 0 ? (
                    <>
                      <Text style={{ color: c.statusWarnText }}>
                        {st.captchas === 1 ? t('instance.captchasOne') : t('instance.captchas', { n: st.captchas })}
                      </Text>
                      {' · '}
                    </>
                  ) : null}
                  {left
                    ? t('devices.behind')
                    : gone
                      ? t('devices.lastSeen', { time: seenAt(lang, gone.lastSeen) })
                      : statusLine(t, st)}
                </FiguresLine>
              )}
              {/* A locked desktop app waits for its owner, so its line stays quiet. */}
              {reason && s === 'locked' ? (
                <Text style={quiet} numberOfLines={3}>
                  {reason}
                </Text>
              ) : null}
            </>
          }
          problem={openFailed[item.id] || (s === 'offline' ? reason : undefined)}
          acts={
            windowsOpen && via && s === 'online' ? (
              <GlimButton
                tone="quiet"
                label={t('instance.open')}
                busy={opening === item.id}
                onPress={() => void openWindow(item, via)}
              />
            ) : undefined
          }
          onPress={() => activate(item)}
          style={
            hue && (!rainbow.reactive || laeuft)
              ? { backgroundColor: blend(card.surface2, hue, laeuft ? 0.22 : 0.16) }
              : null
          }
        />
      </View>
    );
  };

  return (
    <View style={[styles.container, { backgroundColor: c.bg }]}>
      <AppHead title="KnightLoader" onSettings={onOpenSettings} />

      <MovingScroll
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={[styles.list, { maxWidth: contentMax(wide) }]}
      >
        {connections.length > 0 && (
          <>
            <Arrive style={[styles.summary, { backgroundColor: card.surface, ...corners.card }]}>
              <View style={styles.summaryTop}>
                <View style={styles.summaryText}>
                  <Text style={[styles.summaryTitle, { color: c.text }]}>{t('overview.title')}</Text>
                  {/* The graph below carries the speed, so the figures may
                      take a second line and never lose a word. */}
                  <Text style={[styles.summaryLine, { color: c.textMuted }]} numberOfLines={2}>
                    {[
                      t('overview.connected', { n: gesamt.online, total: gesamt.total }),
                      gesamt.files === 1 ? t('instance.filesOne') : t('instance.files', { n: gesamt.files }),
                      gesamt.remaining > 0 ? `${fmtBytes(gesamt.remaining)} ${t('instance.left')}` : null,
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </Text>
                </View>
                {/* Only offered when at least one instance answered. Both options
                    stand there with the one in force filled, since halting
                    the queues of every instance at once is nothing to infer
                    from a glyph that flips. */}
                {gesamt.online > 0 && (
                  <View style={styles.summaryActions}>
                    <IconBadge
                      symbol="▶"
                      accent={!gesamt.halted}
                      onPress={() => {
                        if (!busy && gesamt.halted) void toggleAll();
                      }}
                      accessibilityLabel={t('downloads.start')}
                    />
                    <IconBadge
                      symbol="■"
                      accent={gesamt.halted}
                      onPress={() => {
                        if (!busy && !gesamt.halted) void toggleAll();
                      }}
                      accessibilityLabel={t('downloads.stop')}
                    />
                  </View>
                )}
              </View>

              {/* Shown whenever the group has anything queued rather than
                  only while bytes move: a line flat at zero beside a queue
                  that says "running" is the answer, not an empty row. */}
              {(gesamt.speed > 0 || gesamt.files > 0) && (
                <View style={styles.summaryGraph}>
                  <SpeedGraph speed={gesamt.speed} />
                </View>
              )}
            </Arrive>

            {/* Why the last start/stop did not take. One line, in the fail
                colour, and only when there is something to say. Outside the
                card: it is about the last click, not about the group. */}
            {queueError !== '' && (
              <Text style={[styles.queueError, { color: c.statusFailSolid }]} numberOfLines={2}>
                {queueError}
              </Text>
            )}
          </>
        )}

        {loaded && (
          <NotchCard title={t('instances.title')} hue={0} info={connections.length === 0 ? t('welcome.before') : undefined}>
            {connections.length > 0 ? (
              <View style={wide ? styles.grid : styles.column}>
                {connections.map(instanceCard)}
              </View>
            ) : (
              <EmptyState
                art="server"
                nested
                title={t('connections.empty')}
                foot={
                  <>
                    <GlimButton
                      tone="quiet"
                      label={t('welcome.restore')}
                      icon={(ink) => <Restore color={ink} />}
                      busy={backup.busy}
                      onPress={backup.restore}
                    />
                    <GlimButton
                      hue={0}
                      label={t('connections.emptyButton')}
                      icon={(ink) => <Plus color={ink} />}
                      onPress={onAddPress}
                    />
                  </>
                }
              />
            )}
            {backup.said && connections.length === 0 ? (
              <Text style={[styles.said, { color: c.textSub }]}>{backup.said}</Text>
            ) : null}
          </NotchCard>
        )}
        {backup.dialogs}

        {/* The group's phones and extensions, in the same cards. They are not
            pressable: there is nothing to open on a phone, and taking one out
            of the group is done on an instance. */}
        {apps.length > 0 && (
          <NotchCard title={t('devices.title')} hue={1}>
            <View style={wide ? styles.grid : styles.column}>
              {apps.map((a, i) => {
                const status = deviceStatus(a);
                const self = selfIds.includes(a.id);
                return (
                  <View key={a.id} style={wide && styles.cellWide}>
                    <DeviceCard
                      name={a.name || a.id}
                      hue={hueAt(connections.length + i)}
                      line={deviceLine(t, lang, a, self)}
                      badges={
                        <>
                          {self && <ThisDeviceBadge />}
                          {status === 'paired' ? (
                            <Tip text={t('devices.pairedHint')} label={`${t('devices.paired')}. ${t('devices.pairedHint')}`}>
                              <StatusBadge status={status} />
                            </Tip>
                          ) : (
                            <StatusBadge status={status} />
                          )}
                        </>
                      }
                    />
                  </View>
                );
              })}
            </View>
          </NotchCard>
        )}

        {/* Instances, phones and extensions alike, once each. Taking one out of
            the group is done in the web interface, so the cards offer nothing to
            press. */}
        {behind.length > 0 && (
          <NotchCard title={t('devices.behind')} hue={2} info={t('devices.behindHint')}>
            <View style={wide ? styles.grid : styles.column}>
              {behind.map((d, i) => (
                <View key={d.id} style={wide && styles.cellWide}>
                  <DeviceCard
                    name={d.name || d.id}
                    hue={hueAt(connections.length + apps.length + i)}
                    line={behindKind(t, d)}
                    badges={<StatusBadge status="inactive" />}
                  />
                </View>
              ))}
            </View>
          </NotchCard>
        )}
      </MovingScroll>
      {connections.length > 0 && <Fab actions={[{ label: t('connections.addButton'), glyph: 'add', onPress: onAddPress }]} />}
    </View>
  );
}

// Colours and radii are applied inline from the resolved tokens rather than
// baked in here: a stylesheet is built once and cannot follow a theme change.
//
// One column stretched across a tablet is a card 900 points wide with its text
// at one edge and its badge at the other. A cap plus centring costs a phone
// nothing, since 640 is wider than every phone, and makes a tablet readable.
const capped = { width: '100%' as const, maxWidth: 640, alignSelf: 'center' as const };

const styles = StyleSheet.create({
  container: { flex: 1 },
  summary: { padding: 14, gap: 10 },
  summaryTop: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  summaryActions: { flexDirection: 'row', gap: 8 },
  summaryText: { flex: 1, minWidth: 0, gap: 2 },
  // Body, off the scale in theme/tokens.ts: 15 is a rung between dense and body
  // that the table does not have.
  summaryTitle: { fontSize: TYPE.body, fontWeight: '600' },
  // Counts, bytes and a speed, all rewritten every five seconds, so the figures
  // take tabular numerals. Otherwise the line shuffles sideways as digits change
  // width while somebody is reading it.
  summaryLine: { fontSize: TYPE.subline, fontVariant: ['tabular-nums'] },
  queueError: { marginTop: 8, fontSize: TYPE.subline },
  summaryGraph: {},
  list: { ...capped, paddingHorizontal: 16, paddingBottom: FAB_ROOM },
  column: { gap: 8 },
  // Two to a line on a tablet, with a last odd card taking the whole line.
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  cellWide: { flexGrow: 1, flexBasis: '40%' },
  rowBadges: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: 6 },
  // File counts, bytes left and a speed, refreshed every five seconds down a
  // stacked list: both halves of the tabular-numerals rule.
  rowUrl: { fontSize: TYPE.subline, marginTop: 2, fontVariant: ['tabular-nums'] },
  figures: { flexDirection: 'row' },
  figuresRest: { flexShrink: 1 },
  figuresSpeed: { flexShrink: 0 },
  said: { marginTop: 10, fontSize: TYPE.body, lineHeight: 20 },
});
