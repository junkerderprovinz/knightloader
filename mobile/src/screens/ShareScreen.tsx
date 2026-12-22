import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, View } from 'react-native';
import { addSharedText, errorText } from '../api/client';
import type { ServerConnection } from '../api/types';
import { addVideo, fetchLinkMenus } from '../api/videoLink';
import { offersChoice, singleLink, type LinkChoice, type LinkMenus } from '../api/videoPick';
import { listConnections } from '../storage/connections';
import { useAppearance } from '../theme/AppearanceContext';
import { useScreenTop } from '../theme/layout';
import { TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import { DefaultBadge, GlimButton } from '../components/glim';
import { Connect, Cross, Plus, Retry } from '../components/IconBadge';
import { InfoTip } from '../components/InfoTip';
import { Arrive } from '../components/Moving';
import { Conn } from '../components/rows';
import { Text } from '../components/Text';
import { VideoPicker } from '../components/VideoChoice';

/** What plugins/withSharedText.js passes on for a shared file that gave no text, empty or not readable. */
export const UNREADABLE_FILE = 'knightloader:unreadable-shared-file';

type Phase =
  | { kind: 'unreadable' }
  | { kind: 'loading' }
  | { kind: 'unpaired' }
  | { kind: 'pick'; list: ServerConnection[] }
  | { kind: 'probing'; conn: ServerConnection }
  | { kind: 'choose'; conn: ServerConnection; menus: LinkMenus }
  | { kind: 'busy'; conn: ServerConnection }
  | { kind: 'done'; conn: ServerConnection; count: number; opening: number }
  | { kind: 'error'; conn: ServerConnection; message: string };

/**
 * Where text shared from another app lands. Nothing is sent until an instance
 * is tapped, also with only one paired: any app can open this screen with an
 * explicit intent, so the share sheet may never have been shown.
 */
export default function ShareScreen({
  text,
  title,
  passwords,
  cnl,
  defaultId,
  onOpen,
  onConnect,
  onClose,
}: {
  text: string;
  title?: string;
  /** Archive passwords a Click'n'Load submission brought along. */
  passwords?: string[];
  /** The links came from a page through Click'n'Load rather than a share. */
  cnl?: boolean;
  defaultId?: string;
  onOpen: (conn: ServerConnection) => void;
  onConnect: () => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const { c, card, corners, hueAt } = useAppearance();
  const top = useScreenTop();
  const unreadable = text === UNREADABLE_FILE;
  const [phase, setPhase] = useState<Phase>({ kind: unreadable ? 'unreadable' : 'loading' });

  const video = unreadable ? null : singleLink(text);
  const choice = useRef<LinkChoice | null>(null);
  const setChoice = useCallback((c: LinkChoice) => {
    choice.current = c;
  }, []);

  const add = useCallback(
    async (conn: ServerConnection, picked: LinkChoice | null) => {
      setPhase({ kind: 'busy', conn });
      try {
        const { tasks, opening } =
          video && picked
            ? { tasks: await addVideo(conn, video, picked, '/api', title), opening: [] }
            : await addSharedText(conn, text, title, cnl ? { passwords, origin: 'cnl' } : undefined);
        setPhase({ kind: 'done', conn, count: tasks.length, opening: opening.length });
      } catch (err) {
        setPhase({ kind: 'error', conn, message: errorText(t, err) });
      }
    },
    [video, text, title, passwords, cnl, t],
  );

  // A shared video asks the instance what it offers first, and the choice of
  // format comes before anything is added. Anything else goes straight in.
  const send = useCallback(
    async (conn: ServerConnection) => {
      if (!video) return add(conn, null);
      setPhase({ kind: 'probing', conn });
      const menus = await fetchLinkMenus(conn, video).catch(() => null);
      if (!menus || !offersChoice(menus)) return add(conn, null);
      choice.current = null;
      setPhase({ kind: 'choose', conn, menus });
    },
    [video, add],
  );

  useEffect(() => {
    if (unreadable) return;
    listConnections().then((list) => setPhase(list.length === 0 ? { kind: 'unpaired' } : { kind: 'pick', list }));
  }, [unreadable]);

  const result = (p: Extract<Phase, { kind: 'done' }>) => {
    if (p.count === 0) return p.opening ? t('share.opening', { name: p.conn.name }) : t('share.none');
    if (p.count === 1) return t('share.added', { name: p.conn.name });
    return t('share.addedCount', { n: p.count, name: p.conn.name });
  };

  return (
    <View style={[styles.container, { paddingTop: top, backgroundColor: c.bg }]}>
      <View style={styles.titleRow}>
        <Text style={[styles.title, { color: c.text }]}>{t('share.title')}</Text>
        <InfoTip text={t('share.hint')} />
      </View>

      {!unreadable && (
        <Text style={[styles.shared, { color: c.textMuted }]} numberOfLines={3}>
          {text}
        </Text>
      )}

      {phase.kind === 'unreadable' && (
        <>
          <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
            <Text style={[styles.message, { color: c.textMuted }]}>{t('share.fileUnreadable')}</Text>
          </Arrive>
          <View style={styles.actions}>
            <GlimButton tone="quiet" grow label={t('share.close')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
          </View>
        </>
      )}

      {phase.kind === 'loading' && <ActivityIndicator color={c.textMuted} />}

      {phase.kind === 'unpaired' && (
        <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
          <Connect color={c.textMuted} />
          <Text style={[styles.message, { color: c.textMuted }]}>{t('share.noConnection')}</Text>
          <GlimButton
            hue={0}
            label={t('connections.emptyButton')}
            icon={(ink) => <Plus color={ink} />}
            onPress={onConnect}
          />
        </Arrive>
      )}

      {phase.kind === 'pick' && (
        <>
          <Text style={[styles.pick, { color: c.text }]}>{t(phase.list.length === 1 ? 'share.pickOne' : 'share.pick')}</Text>
          <ScrollView contentContainerStyle={styles.list}>
            {phase.list.map((conn, i) => (
              <Arrive key={conn.id}>
                <Conn
                  name={conn.name}
                  fill={hueAt(i) ?? undefined}
                  end={conn.id === defaultId && <DefaultBadge />}
                  onPress={() => void send(conn)}
                  style={styles.pickRow}
                />
              </Arrive>
            ))}
          </ScrollView>
          <View style={styles.actions}>
            <GlimButton tone="quiet" grow label={t('share.cancel')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
          </View>
        </>
      )}

      {phase.kind === 'probing' && (
        <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
          <ActivityIndicator color={c.textMuted} />
          <Text style={[styles.message, { color: c.textMuted }]}>{t('video.probing')}</Text>
        </Arrive>
      )}

      {phase.kind === 'choose' && (
        <>
          <VideoPicker menus={phase.menus} onChoice={setChoice} />
          <View style={styles.actions}>
            <GlimButton tone="quiet" grow label={t('share.cancel')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
            <GlimButton
              hue={1}
              grow
              label={t('addDownload.button')}
              icon={(ink) => <Plus color={ink} />}
              onPress={() => void add(phase.conn, choice.current)}
            />
          </View>
        </>
      )}

      {phase.kind === 'busy' && (
        <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
          <ActivityIndicator color={c.textMuted} />
          <Text style={[styles.message, { color: c.textMuted }]}>{t('share.adding')}</Text>
        </Arrive>
      )}

      {phase.kind === 'done' && (
        <>
          <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
            <Text style={[styles.message, { color: phase.count > 0 ? c.statusOkText : c.textMuted }]}>{result(phase)}</Text>
          </Arrive>
          <View style={styles.actions}>
            <GlimButton tone="quiet" grow label={t('share.close')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
            <GlimButton hue={1} grow label={t('share.openCollector')} onPress={() => onOpen(phase.conn)} />
          </View>
        </>
      )}

      {phase.kind === 'error' && (
        <>
          <Arrive style={[styles.card, { backgroundColor: card.surface, ...corners.card }]}>
            <Text style={[styles.message, { color: c.statusFailSolid }]}>
              {t('share.failed', { error: phase.message })}
            </Text>
          </Arrive>
          <View style={styles.actions}>
            <GlimButton tone="quiet" grow label={t('share.close')} icon={(ink) => <Cross color={ink} />} onPress={onClose} />
            <GlimButton
              hue={1}
              grow
              label={t('share.retry')}
              icon={(ink) => <Retry color={ink} />}
              onPress={() => void send(phase.conn)}
            />
          </View>
        </>
      )}
    </View>
  );
}

// Colours and radii are applied inline from the resolved tokens, because a
// stylesheet is built once and cannot follow a theme change.
const styles = StyleSheet.create({
  container: { flex: 1, padding: 24, gap: 16 },
  titleRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  title: { fontSize: TYPE.status, fontWeight: '600', flexShrink: 1 },
  shared: { fontSize: TYPE.subline },
  pick: { fontSize: TYPE.body, fontWeight: '600' },
  list: { gap: 8 },
  card: { alignItems: 'center', gap: 14, paddingVertical: 24, paddingHorizontal: 20 },
  message: { fontSize: TYPE.body, textAlign: 'center' },
  // Nothing but a name to show, so the card is no taller than its mark needs.
  pickRow: { minHeight: 72 },
  actions: { flexDirection: 'row', gap: 12, marginTop: 'auto' },
});
