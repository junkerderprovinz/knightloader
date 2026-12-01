import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ActivityIndicator, StyleSheet, TouchableOpacity, View } from 'react-native';
import { fetchListCards, fetchQueue, fetchSpeedHistory, pollTasks, setQueueHalted, stopAll, type Polling } from '../api/client';
import { splitByCard, unpackingByTask, type CardSwitches } from '../api/taskState';
import { needsAddingAgain, type ExtractJob, type Instance, type QueueState, type ServerConnection, type Task } from '../api/types';
import { playTask } from '../api/play';
import { useSaveToPhone } from '../components/SaveCard';
import PackageList from '../components/PackageList';
import { useTaskActions } from '../components/TaskActions';
import { TaskEdit } from '../components/TaskEdit';
import type { EditTarget } from '../api/taskEdit';
import { GlimButton, WellSelector } from '../components/glim';
import { useCaptchas } from '../components/CaptchaWatch';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import IconBadge, { Back, SpeedLimit, Trash } from '../components/IconBadge';
import { Tip } from '../components/InfoTip';
import SpeedGraph from '../components/SpeedGraph';
import { uploadOf } from '../components/speedPlot';
import {
  ApiError,
  errorText,
  fetchTorrentFiles,
  reorderTasks,
  selectTorrentFiles,
  setSeeding,
  setTasksEnabled,
  startTasks,
} from '../api/client';
import { Text } from '../components/Text';
import { Arrive } from '../components/Moving';
import { ListNarrowing } from '../components/ListNarrowing';
import { HeldLinks, SkippedLinks } from '../components/NotAdded';
import { QueueLimits } from '../components/QueueLimits';
import { OfflineQuestion } from '../components/OfflineQuestion';
import { offlineLine, startWithQuestion, type OfflineAnswer } from '../api/startOffline';
import { COLLECTOR_FILTERS, DOWNLOAD_FILTERS, NOTHING_NARROWED, isNarrowed, narrow, type Narrowing } from '../api/narrowing';
import { heldOf, type Held, type SkippedLink } from '../api/notAdded';
import { clearHeld, clearSkipped, fetchSkipped, fetchViews, putViews, restoreHeld } from '../api/listActions';
import { sanitiseViews, type SavedViewLists } from '../api/savedViews';
import { SavedViews } from '../components/SavedViews';
import { usePress } from '../theme/MotionContext';

// peer, when set, means this screen is showing a federation peer of conn rather
// than conn's own queue, so base becomes the proxy prefix (/api/instances/{name},
// see internal/api/routes_federation.go).
export default function DownloadsScreen({
  conn,
  peer,
  initialTab = 'downloads',
  onAddPress,
  onSwitchConnection,
  onBackToOwn,
  onRemoveConnection,
  onOpenCaptchas,
  isDefault = false,
  onMakeDefault,
  onReached,
}: {
  conn: ServerConnection;
  peer?: Instance;
  /** The collector after a share, so the links that came in are what shows. */
  initialTab?: 'downloads' | 'collector';
  onAddPress: () => void;
  onSwitchConnection: () => void;
  onBackToOwn?: () => void;
  /** Undefined for a federation peer: a peer is not a saved connection, so
   *  there is nothing here to remove. */
  onRemoveConnection?: () => void;
  onOpenCaptchas: () => void;
  /** Whether this is the instance the app opens on and takes its look from. */
  isDefault?: boolean;
  /** Undefined for a federation peer, for the same reason as above. */
  onMakeDefault?: () => void;
  /** Called each time the list comes through after it did not, such as once
   *  the phone was approved, so the app reads again what it was refused. */
  onReached?: () => void;
}) {
  const { t } = useT();
  const { c, card, accent, accentInk, accentContrast, corners } = useAppearance();
  // The watch follows the connection, so a peer's queue shows none of them.
  const { list: captchas } = useCaptchas();
  const waiting = peer ? [] : captchas;
  const base = peer ? `/api/instances/${encodeURIComponent(peer.name)}` : '/api';
  const [tasks, setTasks] = useState<Task[]>([]);
  // Streamed from a directly connected instance, polled from the rest.
  const [jobs, setJobs] = useState<ExtractJob[]>([]);
  const unpacking = useMemo(() => unpackingByTask(jobs), [jobs]);
  const [connected, setConnected] = useState(false);
  // Why the instance turned the list down, such as a phone still waiting for
  // approval. A call that never reached it leaves this empty.
  const [refused, setRefused] = useState<ApiError | null>(null);
  // Counts the times the list came through after it did not. What is read
  // once per screen is read again on each, since a phone waiting for approval
  // is refused everything until then.
  const [reached, setReached] = useState(0);
  const reachedNow = useRef(false);
  const onReachedRef = useRef(onReached);
  onReachedRef.current = onReached;
  const [queue, setQueue] = useState<QueueState | null>(null);
  const [queueBusy, setQueueBusy] = useState(false);
  /** What the last start or stop did, when it did not work. Shown rather than
   *  swallowed, the same line the overview carries: a control that reports
   *  nothing cannot be told apart from one that does nothing. */
  const [startError, setStartError] = useState('');
  /** The question a start is waiting on when a check found some of its links offline. */
  const [offlineAsk, setOfflineAsk] = useState<{
    offline: number;
    others: number;
    settle: (answer: OfflineAnswer | null) => void;
  } | null>(null);
  const saving = useSaveToPhone(conn, base);
  const loadFiles = useCallback((task: Task) => fetchTorrentFiles(conn, task.id, base), [conn, base]);
  // Which half of the instance is on screen. The two are one task list with one
  // status telling them apart, since "collected" means staged and not started,
  // so this is a filter over what already streams rather than a second request.
  const [tab, setTab] = useState<'downloads' | 'collector'>(initialTab);
  // Summed from the task list this screen already streams, so there is no
  // second request and no second truth about the same number.
  const speed = tasks.reduce((n, t) => n + (t.speed || 0), 0);
  const upload = uploadOf(tasks);
  // Only the instance's own record: the route is not forwarded to a peer, whose
  // curve starts from live samples.
  const seedGraph = useCallback(() => fetchSpeedHistory(conn), [conn]);
  // A link a filter rule rejected is staged too, and waits in a card of its
  // own above the list, as on the web's Collector page.
  const held = heldOf(tasks);
  const collected = tasks.filter((x) => x.status === 'collected' && !x.variantOff && !(x as Held).skipped);
  const queued = tasks.filter((x) => x.status !== 'collected');
  // The instance's own trace: the route is not forwarded to a peer.
  const [skipped, setSkipped] = useState<SkippedLink[]>([]);
  const collectorHolds = collected.length > 0 || held.length > 0 || (!peer && skipped.length > 0);
  const shown = tab === 'collector' && collectorHolds ? 'collector' : 'downloads';
  // Each tab keeps its own search and filters, so switching back finds the
  // list as it was left.
  const [narrowings, setNarrowings] = useState<Record<'downloads' | 'collector', Narrowing>>({
    downloads: NOTHING_NARROWED,
    collector: NOTHING_NARROWED,
  });
  const narrowing = narrowings[shown];
  const setNarrowing = (n: Narrowing) => setNarrowings((all) => ({ ...all, [shown]: n }));
  const [limitsOpen, setLimitsOpen] = useState(false);
  const allowed = shown === 'collector' ? COLLECTOR_FILTERS : DOWNLOAD_FILTERS;
  // The views the web keeps, null until read and on a peer, whose views are
  // its own instance's business.
  const [views, setViews] = useState<SavedViewLists | null>(null);
  // Finished packages and torrents leave the download list for parts of their
  // own below it, as on the web's Downloads page, by the instance's switches.
  const [cardsOn, setCardsOn] = useState<CardSwitches>({ finished: true, torrents: true });
  // Split before anything narrows it, because a package's part follows all of
  // its links, and then narrowed alike: a search finds a file wherever it is.
  const whole = splitByCard(queued, cardsOn);
  const parts = {
    downloads: narrow(whole.downloads, narrowings.downloads),
    finished: narrow(whole.finished, narrowings.downloads),
    torrents: narrow(whole.torrents, narrowings.downloads),
  };
  const collectedShown = narrow(collected, narrowings.collector);
  const listed = shown === 'collector' ? collected : queued;
  const listedShown =
    shown === 'collector' ? collectedShown.length : parts.downloads.length + parts.finished.length + parts.torrents.length;
  const fabPress = usePress();
  const [editing, setEditing] = useState<EditTarget | null>(null);

  /** The live handle, kept so an action that just changed something on the
   *  server can ask for the truth immediately instead of waiting out the
   *  polling cycle. */
  const live = useRef<Polling | null>(null);

  const actions = useTaskActions({
    conn,
    base,
    tasks,
    refresh: async () => live.current?.refresh(),
    onError: setStartError,
    // The properties sit in the same sheet as everything else a row offers,
    // so a row keeps one badge for all of it and its name keeps its room.
    extraGroups: (chosen, { pkg }) => [
      {
        id: 'edit',
        entries: [
          {
            id: 'edit',
            label: t('edit.title'),
            onPress: () =>
              setEditing(
                pkg || chosen.length > 1
                  ? { kind: 'package', name: chosen[0].package, tasks: chosen }
                  : { kind: 'link', task: chosen[0] },
              ),
          },
        ],
      },
    ],
  });

  useEffect(() => {
    setConnected(false);
    setRefused(null);
    setTasks([]);
    setJobs([]);
    reachedNow.current = false;
    const onSnapshot = (snapshot: Task[]) => {
      setConnected(true);
      setRefused(null);
      setTasks(snapshot);
      if (reachedNow.current) return;
      reachedNow.current = true;
      setReached((n) => n + 1);
      onReachedRef.current?.();
    };
    const onError = (e: unknown) => {
      setConnected(false);
      setRefused(e instanceof ApiError ? e : null);
      reachedNow.current = false;
    };
    const handle = pollTasks(conn, base, onSnapshot, onError, setJobs);
    live.current = handle;
    return () => {
      live.current = null;
      handle();
    };
  }, [conn, base, peer]);

  // The switches of the instance this app is connected to, a peer's list
  // included, the way a browser shows a peer by its own instance's settings.
  useEffect(() => {
    if (reached === 0) return;
    let alive = true;
    void fetchListCards(conn).then((on) => alive && setCardsOn(on));
    return () => {
      alive = false;
    };
  }, [conn, reached]);

  useEffect(() => {
    let alive = true;
    setQueue(null);
    const load = () => fetchQueue(conn, base).then((q) => alive && setQueue(q)).catch(() => {});
    load();
    const iv = setInterval(load, 5000);
    return () => {
      alive = false;
      clearInterval(iv);
    };
  }, [conn, base]);

  // Read now and then while the collector is on screen, since a link folded
  // into another leaves no trace in the task list.
  const collectorOnScreen = tab === 'collector';
  useEffect(() => setSkipped([]), [conn, peer]);

  useEffect(() => setViews(null), [conn, peer]);
  useEffect(() => {
    if (peer || reached === 0) return;
    let alive = true;
    fetchViews(conn).then(
      (v) => alive && setViews({ downloads: sanitiseViews(v.downloads), collector: sanitiseViews(v.collector) }),
      () => {},
    );
    return () => {
      alive = false;
    };
  }, [conn, peer, reached]);
  useEffect(() => {
    if (peer || reached === 0) return;
    let alive = true;
    const load = () => fetchSkipped(conn).then((s) => alive && setSkipped(s)).catch(() => {});
    load();
    const iv = collectorOnScreen ? setInterval(load, 10000) : undefined;
    return () => {
      alive = false;
      clearInterval(iv);
    };
  }, [conn, peer, collectorOnScreen, reached]);

  // try/finally with no catch clears the spinner and sends the rejection
  // nowhere, so a queue call the instance refused looks like a button that was
  // never wired up.
  //
  // Stopping calls /api/queue/stop rather than /api/queue with halted:true.
  // Halting stops the dispatcher and lets whatever is already downloading run
  // to the end, which is the right default for the server and the wrong verb
  // for this button, because the bar somebody is watching keeps moving. See
  // stopAll() in api/client.ts. Starting is the plain release, since there is
  // no second kind of start.
  const toggleHalted = async (nextHalted: boolean) => {
    setQueueBusy(true);
    setStartError('');
    try {
      setQueue(nextHalted ? await stopAll(conn, base) : await setQueueHalted(conn, false, base));
    } catch (e) {
      setStartError(errorText(t, e));
    } finally {
      setQueueBusy(false);
    }
  };

  // Not optimistic: the rows move once the list is read again, which happens
  // at once rather than at the next poll.
  const runHeld = async (run: () => Promise<void>, failed: 'collector.filtered.restoreFailed' | 'collector.filtered.clearFailed') => {
    setStartError('');
    try {
      await run();
    } catch {
      setStartError(t(failed));
      return;
    }
    await live.current?.refresh().catch(() => {
      /* the next tick brings it */
    });
  };

  return (
    <View style={[styles.container, { backgroundColor: c.bg }]}>
      <View style={styles.topBar}>
        {/* The way out is a badge to the left of the name, as in Settings. A
            text button naming a destination is a second shape for the one
            meaning this app already draws one way. */}
        <IconBadge icon={<Back color={c.textSub} />} onPress={peer && onBackToOwn ? onBackToOwn : onSwitchConnection} accessibilityLabel={t('settings.back')} />
        <View style={styles.topBarLeft}>
          <Text style={[styles.title, { color: c.text }]}>{peer ? (peer.displayName ?? peer.name) : conn.name}</Text>
          {/* Only while it is not connected. Connected is the ordinary case, so
              a label saying so is one nobody reads. Still connecting, or
              dropped, is worth saying, though not for a connection that will
              never connect and says why below. */}
          {!connected && !needsAddingAgain(conn) && (
            <Text style={[styles.connState, { color: c.statusWarnSolid }]}>
              {t('downloads.connecting')}
            </Text>
          )}
          {!connected && !needsAddingAgain(conn) && refused && (
            <Text style={[styles.connState, { color: c.textSub }]}>{errorText(t, refused)}</Text>
          )}
        </View>
        <View style={styles.topBarRight}>
          {/* Removing this connection belongs here, on the thing being removed.
              On the overview it would sit on every row of a list somebody taps
              to open, which is a mis-tap waiting to happen.

              Settings are not a property of one instance, so the gear lives
              on the overview alone. */}
          {/* Filled while this is the default, so the badge says what the
              instance is and a press on it changes nothing. */}
          {!peer && onMakeDefault && (
            <Tip
              text={t('connections.default')}
              label={isDefault ? undefined : t('connections.makeDefault')}
              onPress={() => {
                if (!isDefault) onMakeDefault();
              }}
            >
              <IconBadge
                symbol={isDefault ? '★' : '☆'}
                accent={isDefault}
                onPress={() => {}}
                accessibilityLabel=""
              />
            </Tip>
          )}
          {!peer && onRemoveConnection && (
            <IconBadge
              icon={<Trash color={c.textSub} />}
              onPress={onRemoveConnection}
              accessibilityLabel={t('connections.remove')}
            />
          )}
        </View>
      </View>

      {/* Grouped into packages rather than one row per link. A container is one
          thing somebody added, and a flat list of its hundred files says
          nothing about what was added, which is why the web interface and
          JDownloader group the same way.

          Everything above the rows travels as this list's header rather than as
          its siblings. As siblings, each piece carries its own copy of the
          list's width cap, centring and margins, four places to keep in step;
          inside the content container there are none. */}
      <PackageList
        tasks={shown === 'collector' ? collectedShown : parts.downloads}
        unpacking={unpacking}
        sections={
          shown === 'collector'
            ? []
            : [
                { key: 'finished', title: t('status.finished'), hue: 1, tasks: parts.finished },
                { key: 'torrents', title: t('downloads.torrentsTitle'), hue: 2, tasks: parts.torrents },
              ]
        }
        lineKey={shown}
        empty={
          !connected
            ? needsAddingAgain(conn)
              ? t('error.addAgain')
              : t('downloads.emptyConnecting')
            : listed.length > 0 && isNarrowed(narrowing)
              ? t('downloads.noMatch')
              : shown === 'collector'
                ? t('empty.collectorTitle')
                : t('downloads.empty')
        }
        header={
          <>
            {/* First, because a download is stuck until somebody answers. */}
            {waiting.length > 0 && (
              <Arrive style={[styles.captchaCard, { backgroundColor: c.statusWarnBg, ...corners.card }]}>
                <View style={styles.captchaText}>
                  <Text style={[styles.captchaTitle, { color: c.text }]}>
                    {waiting.length > 1 ? t('captcha.titleMore', { n: waiting.length - 1 }) : t('captcha.title')}
                  </Text>
                  <Text style={[styles.captchaHosts, { color: c.textSub }]} numberOfLines={1}>
                    {[...new Set(waiting.map((ch) => ch.host || '?'))].join(', ')}
                  </Text>
                </View>
                <GlimButton label={t('captcha.open')} onPress={onOpenCaptchas} />
              </Arrive>
            )}

            {/* One card, figures and curve together. A graph sitting below the
                queue bar with a surface and a radius of its own is a second
                card by every property that makes something look like one, and
                on a tablet the two stand side by side. The overview's summary
                card holds both in one box, and this is the same reading of the
                same instance. */}
            <Arrive style={[styles.queueCard, { backgroundColor: card.surface, ...corners.card }]}>
              <View style={styles.queueBar}>
                <Text style={[styles.queueLabel, { color: c.textMuted }]}>
                  {queue ? (queue.halted ? t('downloads.queueHalted') : t('downloads.queueRunning')) : '-'}
                  {queue && queue.running > 0 ? ` · ${t('downloads.queueActive', { n: queue.running })}` : ''}
                </Text>
                {/* BOTH options, always on screen, with only the one in force
                    filled - the same control the overview's own summary card
                    uses, and the same one the browser extension has drawn since
                    it shipped (shared.js: start and stop as two separate
                    actions).

                    It was ONE badge whose glyph flipped with the state, and the
                    argument written here for it - that such a badge can never
                    offer the thing that is already true - is the argument the
                    design language answers directly: the person is then asked
                    to infer the alternative from a glyph that is not on the
                    screen, which is fine for a preference and not for anything
                    with a consequence. Stopping a download queue has one. Two
                    surfaces of one product also disagreed about it, which is
                    how it was found.

                    Filled means "this is what the queue is doing", not "press
                    me": a two-option pair is a selector with icon-only
                    segments, and in a selector the fill marks the value that is
                    in force. Pressing the filled one is a no-op. Stopping is
                    the HARD stop: see toggleHalted. */}
                {queueBusy ? (
                  <ActivityIndicator color={accentInk} size="small" />
                ) : (
                  <View style={styles.queueActions}>
                    {/* How fast and how many, beside the switch they qualify,
                        on the instance's own list alone. */}
                    {!peer && (
                      <IconBadge
                        icon={<SpeedLimit color={accentInk} />}
                        onPress={() => setLimitsOpen(true)}
                        accessibilityLabel={t('quick.title')}
                      />
                    )}
                    <IconBadge
                      symbol="▶"
                      accent={queue?.halted === false}
                      onPress={() => queue?.halted && toggleHalted(false)}
                      accessibilityLabel={t('downloads.start')}
                    />
                    <IconBadge
                      symbol="■"
                      accent={queue?.halted === true}
                      onPress={() => queue?.halted === false && toggleHalted(true)}
                      accessibilityLabel={t('downloads.stop')}
                    />
                  </View>
                )}
              </View>

              {/* Always drawn, as on the web's Downloads page: an idle instance
                  shows the flat ground, which is an answer too. */}
              <SpeedGraph
                key={base}
                speed={speed}
                upload={upload}
                limit={queue?.limit ?? 0}
                uploadLimit={queue?.uploadLimit ?? 0}
                seed={peer ? undefined : seedGraph}
              />
            </Arrive>

            {/* Why the last start or stop did not take. One line, in the fail
                colour, only when there is something to say. Outside the card,
                because it is about the last press rather than about the queue,
                the placement the overview gives its own. */}
            {startError !== '' && (
              <Text style={[styles.queueError, { color: c.statusFailSolid }]} numberOfLines={2}>
                {startError}
              </Text>
            )}

            {shown === 'downloads' && actions.retryFailed}
            {saving.card}

            {/* The strip only appears once there is something staged: a tab
                that is always empty teaches people to ignore the strip. */}
            {collectorHolds && (
              <View style={styles.tabs}>
                <WellSelector
                  options={[
                    { value: 'downloads', label: t('downloads.tabDownloads') },
                    { value: 'collector', label: `${t('downloads.tabCollector')} (${collected.length})` },
                  ]}
                  value={tab}
                  onPick={(v) => setTab(v)}
                />
              </View>
            )}

            {shown === 'collector' && (
              <>
                <HeldLinks
                  held={held}
                  onRestore={peer ? undefined : (ids) => runHeld(() => restoreHeld(conn, ids), 'collector.filtered.restoreFailed')}
                  onClear={peer ? undefined : (ids) => runHeld(() => clearHeld(conn, ids), 'collector.filtered.clearFailed')}
                />
                {!peer && (
                  <SkippedLinks
                    skipped={skipped}
                    onClear={async () => {
                      setStartError('');
                      try {
                        await clearSkipped(conn);
                        setSkipped([]);
                      } catch {
                        setStartError(t('skipped.clearFailed'));
                      }
                    }}
                  />
                )}
              </>
            )}

            {(listed.length > 0 || isNarrowed(narrowing) || (views?.[shown].length ?? 0) > 0) && (
              <ListNarrowing
                key={shown}
                tasks={listed}
                shown={listedShown}
                narrowing={narrowing}
                onChange={setNarrowing}
                filters={allowed}
                facets={shown === 'collector' ? ['host', 'fileType', 'package'] : []}
                views={
                  views && (
                    <SavedViews
                      views={views[shown]}
                      narrowing={narrowing}
                      allowed={allowed}
                      keepFacets={shown === 'collector'}
                      onApply={setNarrowing}
                      onViews={async (next) => {
                        try {
                          const v = await putViews(conn, shown, next);
                          setViews({ downloads: sanitiseViews(v.downloads), collector: sanitiseViews(v.collector) });
                        } catch (e) {
                          throw new Error(errorText(t, e));
                        }
                      }}
                    />
                  )
                }
              />
            )}
          </>
        }
        onStartPackage={
          shown === 'collector'
            ? async (pkg) => {
                // Straight into the queue and out of this tab. Switching tabs
                // first would leave somebody looking at a collector one package
                // emptier for no visible reason.
                //
                // A refused start is a line, and the tab only changes when
                // there is something to see in it. Swallowing the rejection
                // would switch the tab while the package stayed where it was,
                // with nothing on screen knowing why.
                setStartError('');
                try {
                  const ids = pkg.tasks.map((x) => x.id);
                  const r = await startWithQuestion(
                    (choice) => startTasks(conn, ids, base, choice),
                    (offline, others) => new Promise((settle) => setOfflineAsk({ offline, others, settle })),
                  );
                  if (!r) return;
                  const gone = offlineLine(r);
                  // The ways a start can do nothing, each said out loud. The
                  // server reports which one it was, and leaving that unread
                  // here would put the silence back one layer down.
                  if (r.blocked) setStartError(t('downloads.startBlocked'));
                  else if (r.started === 0 && r.skipped > 0) setStartError(t('downloads.startHeld', { n: r.skipped }));
                  else if (gone) setStartError(t(gone));
                  // The switch flipped on the server, so show it now rather
                  // than at the next five-second poll.
                  if (r.released) setQueue((q) => (q ? { ...q, halted: false } : q));
                  if (r.started > 0) {
                    // Pull once before switching, so the package is there when
                    // the tab arrives. Nothing optimistic is invented: this
                    // asks the server and shows what it answers. On a direct
                    // connection the socket has usually delivered it already
                    // and this costs one request; over the relay it is the
                    // difference between seeing the move now and waiting out
                    // the polling cycle plus a round trip.
                    await live.current?.refresh().catch(() => {
                      /* the next tick will get it; a failed refresh is not a
                         reason to leave somebody on the wrong tab */
                    });
                    setTab('downloads');
                  }
                } catch (e) {
                  setStartError(errorText(t, e));
                }
              }
            : undefined
        }
        onLoadFiles={loadFiles}
        onSelectFiles={async (task, paths) => {
          setStartError('');
          // A torrent with no file left would be read as all of them.
          if (paths.length === 0) {
            setStartError(t('torrent.lastFile'));
            return null;
          }
          try {
            return await selectTorrentFiles(conn, task.id, paths, base);
          } catch (e) {
            setStartError(errorText(t, e));
            return null;
          }
        }}
        onPlay={async (task) => {
          setStartError('');
          try {
            await playTask(conn, task, t('task.playing'), base);
          } catch (e) {
            setStartError(t('task.playFailed', { reason: errorText(t, e) }));
          }
        }}
        onSave={saving.save}
        onSaveFile={saving.saveFile}
        onSetEnabled={async (links, enabled) => {
          setStartError('');
          try {
            await setTasksEnabled(conn, links.map((x) => x.id), enabled, base);
          } catch (e) {
            setStartError(errorText(t, e));
            return;
          }
          await live.current?.refresh().catch(() => {
            /* the next tick brings it */
          });
        }}
        onSeeding={async (links, seed) => {
          setStartError('');
          try {
            await setSeeding(conn, links.map((x) => x.id), seed, base);
          } catch (e) {
            setStartError(errorText(t, e));
            return;
          }
          await live.current?.refresh().catch(() => {
            /* the next tick brings it */
          });
        }}
        // Both tabs rather than only the collector: a package in the queue is
        // as likely to be the one somebody wants rid of. The list asks first,
        // so this runs only on a yes.
        //
        // The files stay: this removes the entries rather than what has already
        // been downloaded, and the line it leaves offers the undo. Erasing the
        // files is a second, differently dangerous decision, and a folder's bin
        // badge is not the place to offer it.
        onDeletePackage={(pkg) => void actions.remove(pkg.tasks.map((x) => x.id))}
        onActions={actions.open}
        /* Both tabs reorder. A band is every task that is neither done nor
           failed (movable, app_queue.go), a staged one included, and it carries
           a position like any other, so the collector has an order to write.
           Passing `undefined` here arms the gesture, lifts the row and moves
           the neighbours aside, and then drops the result with nothing on
           screen to say so. */
        onReorder={async (ids) => {
          setStartError('');
          try {
            await reorderTasks(conn, ids, base);
          } catch (e) {
            setStartError(errorText(t, e));
            // Passed on as well as shown: the list holds the dropped order
            // until this settles, and a refusal is what tells it to let go.
            throw e;
          }
          // The list holds that order until the live one agrees, and over a
          // relay or to a peer the live one would agree only at the next poll.
          await live.current?.refresh().catch(() => {
            /* the next tick brings it */
          });
        }}
      />

      <TaskEdit
        conn={conn}
        base={base}
        target={editing}
        packages={[...new Set(tasks.map((x) => x.package))]}
        onClose={() => setEditing(null)}
        onSaved={() => void live.current?.refresh().catch(() => undefined)}
      />
      {!peer && (
        <QueueLimits
          conn={conn}
          visible={limitsOpen}
          onClose={() => setLimitsOpen(false)}
          onSaved={() => void fetchQueue(conn, base).then(setQueue, () => {})}
        />
      )}

      <TouchableOpacity
        style={[styles.fab, { backgroundColor: accent, ...corners.pill, transform: [{ scale: fabPress.scale }] }]}
        onPress={onAddPress}
        onPressIn={fabPress.onPressIn}
        onPressOut={fabPress.onPressOut}
      >
        <Text style={[styles.fabText, { color: accentContrast }]}>+</Text>
      </TouchableOpacity>

      {offlineAsk && (
        <OfflineQuestion
          offline={offlineAsk.offline}
          others={offlineAsk.others}
          onAnswer={(answer) => {
            offlineAsk.settle(answer);
            setOfflineAsk(null);
          }}
        />
      )}

      {actions.layer}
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
    // Centre rather than flex-start: the back badge and the title share this
    // row, and a badge top-aligned against a 20px line reads as a mistake.
    alignItems: 'center',
    gap: 12,
    padding: 16,
    paddingTop: 56,
  },
  topBarLeft: { flex: 1, minWidth: 0 },
  topBarRight: { flexDirection: 'row', gap: 12, alignItems: 'center' },
  title: { fontSize: TYPE.status, fontWeight: '600' },
  connState: { fontSize: TYPE.subline, marginTop: 2 },
  // No horizontal margin: these live inside the list's own content container,
  // which carries the padding, the cap and the centring, and a margin here
  // would inset them from the cards by another 16. Same padding and gap as the
  // overview's summary card, so the two readings of one instance are drawn in
  // one box on both screens.
  queueCard: { padding: 14, gap: 10, marginBottom: 12 },
  captchaCard: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 14, marginBottom: 12 },
  captchaText: { flex: 1, minWidth: 0, gap: 2 },
  captchaTitle: { fontSize: TYPE.body, fontWeight: '600' },
  captchaHosts: { fontSize: TYPE.subline },
  // The top line inside it: state on the left, the start/stop pair on the right.
  queueBar: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  queueActions: { flexDirection: 'row', gap: 8 },
  // A count, so meta. It is rewritten as downloads start and end, so it takes
  // tabular numerals; without them the line shifts sideways as digits change
  // width.
  queueLabel: { fontSize: TYPE.meta, fontVariant: ['tabular-nums'] },
  queueError: { marginBottom: 8, fontSize: TYPE.subline },
  tabs: { marginBottom: 10 },
  empty: { textAlign: 'center', marginTop: 48 },
  fab: {
    position: 'absolute',
    // The trailing edge rather than right: under a right-to-left language the
    // whole layout mirrors while a physical edge stays put, leaving the button
    // on the side the thumb has stopped expecting.

    insetInlineEnd: 20,
    bottom: 32,
    width: 56,
    height: 56,
    alignItems: 'center',
    justifyContent: 'center',
    elevation: 4,
  },
  fabText: { fontSize: 28, lineHeight: 30, fontWeight: '400' },
});
