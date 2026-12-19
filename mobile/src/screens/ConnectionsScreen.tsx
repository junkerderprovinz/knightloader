import { useCallback, useRef, useState, type ReactNode } from 'react';
import { AppState, Image, StyleSheet, View, type StyleProp, type TextStyle } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import { ApiError, errorText, fetchAbout, setQueueHalted, type InstanceAbout } from '../api/client';
import { desktopLocked } from '../api/refusal';
import type { GroupApp } from '../api/groupApps';
import { followGroups, type Reach } from '../api/groupSync';
import { awayFor, type AwayInstance, type BehindDevice, type Route } from '../api/away';
import { subscribeAllRelays, wakeRelayClients } from '../api/relayClient';
import { memberOptions } from '../storage/relayIdentity';
import { isolate } from '../i18n/bidi';
import { InfoTip } from '../components/InfoTip';
import { listConnections, loadDefaultConnection, setActiveConnectionId } from '../storage/connections';
import type { ServerConnection } from '../api/types';
import { useAppearance } from '../theme/AppearanceContext';
import { contentMax, useScreenTop, useWide } from '../theme/layout';
import { TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import IconBadge, { Gear, Plus, Restore } from '../components/IconBadge';
import { useSettingsBackup } from '../components/BackupCard';
import SpeedGraph from '../components/SpeedGraph';
import { CardButton, DefaultBadge, EmptyState, GlimButton, QuietBadge, StatusBadge, ThisDeviceBadge } from '../components/glim';
import { aggregate, fetchInstanceStats, fmtBytes, fmtSpeed, type InstanceStats } from '../api/stats';
import { Text } from '../components/Text';
import { Arrive, MovingList } from '../components/Moving';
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

// The app's own mark, beside the name it belongs to.
//
// The adaptive icon's foreground layer rather than icon.png, which is the
// finished launcher tile with mark and ground baked together and reads on a
// card as a little app icon pasted onto the page. The foreground layer is the
// mark alone, on nothing.
//
// require() rather than a URI: a shipped asset resolved by the bundler is on
// screen at first paint with nothing to fetch.
const MARK = require('../../assets/android-icon-foreground.png');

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

// What a device left behind is: a phone or an extension by its kind, an
// instance by its deployment, as the connect screen lists the group's instances.
function behindKind(t: ReturnType<typeof useT>['t'], d: BehindDevice): string {
  if (d.kind === 'mobile') return t('devices.kindMobile');
  if (d.kind === 'extension') return t('devices.kindExtension');
  return d.deployment;
}

/** The card of a phone, an extension or a device left behind. */
function DeviceCard({ name, hue, badges, line }: { name: string; hue?: string; badges: ReactNode; line: string }) {
  const { c, card, corners, rainbow } = useAppearance();
  return (
    <View
      style={[
        styles.row,
        { backgroundColor: card.surface, ...corners.card },
        hue && !rainbow.reactive ? { backgroundColor: blend(card.surface, hue, 0.16) } : null,
      ]}
    >
      <View style={styles.rowMark}>
        <Image source={MARK} style={styles.rowMarkImg} resizeMode="contain" />
      </View>
      <View style={styles.rowText}>
        <View style={styles.rowTop}>
          <Text style={[styles.rowName, { color: c.text }]} numberOfLines={1}>
            {name}
          </Text>
          <View style={styles.rowBadges}>{badges}</View>
        </View>
        {line !== '' && (
          <Text style={[styles.rowUrl, { color: c.textMuted }]} numberOfLines={1}>
            {line}
          </Text>
        )}
      </View>
    </View>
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
  const { c, card, accent, corners, hueAt, rainbow, dark } = useAppearance();
  const top = useScreenTop();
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
      const failed = results.filter((r) => r.status === 'rejected') as PromiseRejectedResult[];
      if (failed.length > 0) {
        const reason = failed[0].reason;
        setQueueError(`${failed.length}/${list.length}: ${errorText(t, reason)}`);
      }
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
      await openRemoteWindow(via.opener, conn.instanceId, {
        title: t('instance.remoteTitle', { name: conn.name }),
        close: t('common.close'),
        background: c.bg,
        surface: card.surface,
        text: c.text,
        accent,
        light: !dark,
      });
    } catch (e) {
      setOpenFailed((was) => ({ ...was, [conn.id]: openFailure(t, e) }));
    } finally {
      setOpening(null);
    }
  };


  return (
    <View style={[styles.container, { backgroundColor: c.bg }]}>
      <View style={[styles.topBar, { paddingTop: top }]}>
        <View style={styles.brand}>
          <Image source={MARK} style={styles.mark} resizeMode="contain" />
          <Text style={[styles.title, { color: c.text }]}>KnightLoader</Text>
        </View>
        <View style={styles.badgeRow}>
          <IconBadge symbol="+" accent onPress={onAddPress} accessibilityLabel={t('connections.addButton')} />
          <IconBadge
            icon={<Gear color={c.textSub} />}
            onPress={onOpenSettings}
            accessibilityLabel={t('settings.title')}
          />
        </View>
      </View>

      <MovingList
        keyboardShouldPersistTaps="handled"
        data={connections}
        /* The rows read `stats` and `why`, two pieces of state the
           list knows nothing about, while `connections` is set once and never
           again. Without this, VirtualizedList never redraws a cell, so every
           status badge and every figure freezes at what it said on the first
           paint while the five-second poll updates state nobody redraws. A cell
           that reads state outside `data` has to say so, and the colour it
           takes from hueAt and the rainbow is such state: without them a
           palette change, or disco's walk, leaves the rows in their old
           colours. */
        extraData={[stats, why, locked, away, behind, hueAt, rainbow.reactive, defaultId, about, reach, opening, openFailed]}
        // The group's phones and extensions under the instances, in the same
        // cards. They are not pressable: there is nothing to open on a phone,
        // and taking one out of the group is done on an instance.
        ListFooterComponent={
          apps.length > 0 || behind.length > 0 ? (
            <>
              {apps.length > 0 && (
                <View style={styles.devices}>
                  <Text style={[styles.devicesTitle, { color: c.textMuted }]}>{t('devices.title')}</Text>
                  <View style={wide ? styles.deviceGrid : styles.deviceColumn}>
                    {apps.map((a, i) => {
                      const status = deviceStatus(a);
                      const facts = [a.deployment === 'mobile' ? t('devices.kindMobile') : t('devices.kindExtension')];
                      if (!a.connected && a.lastSeen > 0) facts.push(t('devices.lastSeen', { time: seenAt(lang, a.lastSeen) }));
                      return (
                        <Arrive key={a.id} style={wide ? styles.deviceCellWide : undefined}>
                          <DeviceCard
                            name={a.name || a.id}
                            hue={hueAt(connections.length + i)}
                            line={facts.join(' · ')}
                            badges={
                              <>
                                {selfIds.includes(a.id) && <ThisDeviceBadge />}
                                <StatusBadge status={status} />
                                {status === 'paired' && <InfoTip text={t('devices.pairedHint')} />}
                              </>
                            }
                          />
                        </Arrive>
                      );
                    })}
                  </View>
                </View>
              )}
              {/* Instances, phones and extensions alike, once each. Taking one
                  out of the group is done in the web interface, so the cards
                  offer nothing to press. */}
              {behind.length > 0 && (
                <View style={styles.devices}>
                  <View style={styles.devicesHead}>
                    <Text style={[styles.devicesTitle, styles.devicesHeadTitle, { color: c.textMuted }]}>
                      {t('devices.behind')}
                    </Text>
                    <InfoTip text={t('devices.behindHint')} />
                  </View>
                  <View style={wide ? styles.deviceGrid : styles.deviceColumn}>
                    {behind.map((d, i) => (
                      <Arrive key={d.id} style={wide ? styles.deviceCellWide : undefined}>
                        <DeviceCard
                          name={d.name || d.id}
                          hue={hueAt(connections.length + apps.length + i)}
                          line={behindKind(t, d)}
                          badges={<StatusBadge status="inactive" />}
                        />
                      </Arrive>
                    ))}
                  </View>
                </View>
              )}
            </>
          ) : undefined
        }
        // The summary, the failure line and the graph travel as the list's own
        // header rather than as siblings above it. As a sibling the card carries
        // its own copy of the list's width cap plus a horizontal margin, and
        // `width: '100%'` with a margin does not shrink the way padding inside a
        // container does, so it comes out wider than the cards it summarises.
        //
        // On a tablet the header spans both columns: it is the group's own line
        // rather than a third card competing for a slot.
        ListHeaderComponent={
          connections.length > 0 ? (
            <View style={styles.header}>
              {/* A column rather than a row: the figures and the badge share
                  the top line and the graph sits under them inside the same
                  card, so the group's numbers and the group's curve are one
                  object rather than two saying the same thing. */}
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
                  {/* Only offered when at least one instance answered: a start
                      button over a group that is entirely unreachable promises
                      something it cannot do.

                      Both options, with only the one in force filled, the pair
                      the instance screen draws and the one the browser
                      extension has drawn since it shipped. A single badge whose
                      glyph flips with the state asks the person to infer the
                      alternative from a glyph that is not on screen, and
                      halting the queues of every instance at once is no
                      preference. Filled says what the group is doing rather
                      than what the press would do, since a two-option pair is a
                      selector with icon-only segments, so pressing the filled
                      one does nothing. */}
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
            </View>
          ) : undefined
        }
        // Two columns on a tablet, one on a phone. key is tied to the count
        // because FlatList cannot change numColumns on an existing list - it
        // throws rather than re-laying out - so the list is remounted on a
        // rotation instead, which is cheap for a handful of cards and is the
        // documented way to do this.
        key={wide ? 'zwei' : 'eins'}
        numColumns={wide ? 2 : 1}
        columnWrapperStyle={wide ? styles.columns : undefined}
        keyExtractor={(conn) => conn.id}
        contentContainerStyle={[styles.list, { maxWidth: contentMax(wide) }]}
        renderItem={({ item, index }) => {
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
          /* This list is a set of equal members, so each card owns a position
             in the palette - the thing that turns "rainbow mode" from one
             wired list into a property of the app. It is also the longest list
             here and the first screen anybody sees, and it was the one set in
             the app that had never been wired: the settings screen next door
             hands positions to five cards and four buttons, so the difference
             showed up inside one product.

             The position sits on the CARD, not on something inside it, which
             is what makes it reach the whole row.

             The wash is TaskRow's, number for number: 16% at rest, 22% for a
             card whose instance is actually downloading. Without a wash the
             colour would reach the row through nothing at all here - there is
             no progress bar on this card - and 16 rather than the 7 this
             family started with is the figure GlimStone names as the one
             people can actually see. Under the reactive reading the rest
             colour goes away and only what is running is lit; there is no
             hover on a phone, so "running" is this list's active state. */
          const laeuft = st != null && !st.halted && st.running > 0;
          const hue = hueAt(index);
          const via = reach[item.instanceId];
          const facts = aboutLine(t, about[item.id]);
          return (
            <Arrive style={styles.cell}>
              <CardButton
                style={[
                  styles.row,
                  { backgroundColor: card.surface, ...corners.card },
                  hue && (!rainbow.reactive || laeuft)
                    ? { backgroundColor: blend(card.surface, hue, laeuft ? 0.22 : 0.16) }
                    : null,
                ]}
                onPress={() => activate(item)}
              >
                {/* The same card the extension draws: logo, name, what it is
                    doing. The mark is bare, because the tile the extension puts
                    behind it is there for a page ground; inside a card it would be
                    a second surface on a first one, drawing a grey square around
                    a logo rather than a logo. */}
                <View style={styles.rowMark}>
                  <Image source={MARK} style={styles.rowMarkImg} resizeMode="contain" />
                </View>
                <View style={styles.rowText}>
                  <View style={styles.rowTop}>
                    <Text style={[styles.rowName, { color: c.text }]} numberOfLines={1}>
                      {item.name}
                    </Text>
                    {/* A badge with the word on it rather than a coloured dot: a
                        dot asks the reader to know the colour code and says
                        nothing to somebody who cannot tell the green from the
                        red. The word carries the meaning and the colour carries
                        the urgency. */}
                    <View style={styles.rowBadges}>
                      {item.id === defaultId && <DefaultBadge />}
                      {via && <QuietBadge label={t(ROUTES[via.route])} />}
                      <StatusBadge status={s} />
                    </View>
                  </View>
                  {facts !== '' && (
                    <Text style={[styles.rowUrl, { color: c.textMuted }]} numberOfLines={1}>
                      {facts}
                    </Text>
                  )}
                  {/* What the instance is doing rather than where the connection
                      goes. The relay address is the same for every card in the
                      list, so it distinguishes nothing while taking the one line
                      that could. Same four figures and the same order as the
                      extension's card. */}
                  <FiguresLine style={[styles.rowUrl, { color: c.textMuted }]} speed={st?.speed ?? 0}>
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
                        : st === null && why[item.id]
                          ? why[item.id]
                          : statusLine(t, st)}
                  </FiguresLine>
                  {openFailed[item.id] && (
                    <Text style={[styles.rowUrl, { color: c.statusFailSolid }]} numberOfLines={3}>
                      {openFailed[item.id]}
                    </Text>
                  )}
                  {/* The instance's whole interface, seen from the instance the
                      group is read from, as its card on the web opens it. A
                      tap anywhere else on the card opens the downloads. */}
                  {windowsOpen && via && s === 'online' && (
                    <View style={styles.rowActions}>
                      <GlimButton
                        tone="quiet"
                        label={t('instance.open')}
                        busy={opening === item.id}
                        onPress={() => void openWindow(item, via)}
                      />
                    </View>
                  )}
                </View>
                {/* No delete here. A bin on every row of a list somebody taps to
                    open is a mis-tap waiting to happen, and it competes with what
                    the row opens. It lives inside the instance, where
                    the thing being removed is what is on screen; see
                    DownloadsScreen. */}
              </CardButton>
            </Arrive>
          );
        }}
        /* What a fresh install shows, with the one way on from it. */
        ListEmptyComponent={
          loaded ? (
            <EmptyState
              art="server"
              title={t('connections.empty')}
              hint={backup.said || t('welcome.before')}
              style={styles.empty}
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
                {backup.dialogs}
                </>
              }
            />
          ) : undefined
        }
      />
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
  topBar: { ...capped,
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    padding: 16,
  },
  // The list's header block. No width, cap or horizontal margin: it lives
  // inside the list's own content container, which carries all three, and a
  // second copy of any of them is a chance to disagree.
  header: { marginBottom: 8 },
  summary: {
    // The same box as a row below it: same padding, same radius, same width,
    // the last one by construction rather than by matching numbers. A column,
    // so the graph can live under the figures inside the same card.
    padding: 14,
    gap: 10,
  },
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
  brand: { flexDirection: 'row', alignItems: 'center', gap: 0, flexShrink: 1, minWidth: 0 },
  // 44 with negative margins on both sides.
  //
  // The asset is the adaptive icon's foreground layer, and an adaptive icon
  // carries a safe zone: roughly a quarter of the box on each side is
  // transparent by specification, because every launcher crops into it. So the
  // mark is drawn at 44 to come out the right visual size, and about eleven
  // points of that 44 are nothing on each side. A `gap` measures the box rather
  // than the ink, so a gap of 10 reads as 21 and the name looks adrift.
  //
  // The negative margins take back what the safe zone padded out, and the gap
  // is 0 because eleven invisible points are already there.
  //
  // Logical edges rather than left and right: under a right-to-left language
  // the mark and the name swap sides with the rest of the layout, and a
  // physical margin would take back the safe zone on the wrong side.
  mark: { width: 44, height: 44, marginStart: -10, marginEnd: -6 },
  // The brand block's name (GlimStone 2.8.0), set beside the mark rather than
  // under it because this top bar also holds the badges. A wordmark stands
  // outside the type scale, and 20 is the size the web interface's rail gives
  // the same name.
  title: { fontSize: 20, fontWeight: '600', letterSpacing: -0.5 },
  badgeRow: { flexDirection: 'row', gap: 10 },
  list: { ...capped, paddingHorizontal: 16, paddingBottom: 32, gap: 8 },
  // The cell is what two cards on a tablet's line share. The card fills it, so
  // the two stand the same height; in a one-column list neither flex does
  // anything.
  cell: { flex: 1 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    padding: 14,
    gap: 12,
    flex: 1,
  },
  columns: { gap: 8 },
  devices: { marginTop: 16 },
  devicesTitle: { fontSize: TYPE.section, fontWeight: '600', marginBottom: 8 },
  devicesHead: { flexDirection: 'row', alignItems: 'center', gap: 6, marginBottom: 8 },
  devicesHeadTitle: { marginBottom: 0 },
  deviceColumn: { gap: 8 },
  // Two to a line on a tablet, as the instances above them, with a last odd
  // card taking the line the way the list's own last cell does.
  deviceGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  deviceCellWide: { flexGrow: 1, flexBasis: '40%' },
  // The logo's box. No ground of its own: see the comment at the call site.
  //
  // The shield stands about as tall as the card's text, as on the web's
  // instance cards. The asset is the adaptive icon's foreground, whose ink
  // fills only the middle 60% of its height and 38% of its width, so the box is
  // drawn at 80 and the margins take back the empty safe zone: the card keeps
  // its padding before the ink and a gap of about 20 after it.
  rowMark: { width: 80, height: 80, marginVertical: -15, marginStart: -25, marginEnd: -17 },
  rowMarkImg: { width: 80, height: 80 },
  rowText: { flex: 1, minWidth: 0, gap: 2 },
  rowTop: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  rowName: { fontSize: TYPE.body, fontWeight: '600', flexShrink: 1 },
  rowBadges: { marginStart: 'auto', flexDirection: 'row', alignItems: 'center', gap: 6 },
  // File counts, bytes left and a speed, refreshed every five seconds down a
  // stacked list: both halves of the tabular-numerals rule.
  rowUrl: { fontSize: TYPE.subline, marginTop: 2, fontVariant: ['tabular-nums'] },
  figures: { flexDirection: 'row' },
  rowActions: { flexDirection: 'row', justifyContent: 'flex-end', marginTop: 8 },
  figuresRest: { flexShrink: 1 },
  figuresSpeed: { flexShrink: 0 },
  empty: { marginTop: 48 },
});
