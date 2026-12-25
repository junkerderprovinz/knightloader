import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { errorText } from '../api/client';
import type { Outcome } from '../api/fileIntake';
import {
  CATEGORIES,
  addResult,
  failureText,
  resultLine,
  searchIndexers,
  type CategoryId,
  type IndexerSearch,
} from '../api/indexerSearch';
import { fmtBytes } from '../api/stats';
import type { ServerConnection } from '../api/types';
import { useAppearance } from '../theme/AppearanceContext';
import { NUM, TYPE } from '../theme/tokens';
import { useT } from '../i18n/I18nContext';
import { ButtonRow } from './ButtonRow';
import { GlimButton, WellSelector } from './glim';
import { Plus, Search } from './IconBadge';
import { Text, TextInput } from './Text';

const day = (iso?: string) => {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(d);
};

/**
 * The Add links screen's search over the instance's Newznab indexers. It shows
 * only where the instance has one switched on, and an added result goes where
 * a picked .nzb goes. `pkg` names the package its files land in.
 */
export function IndexerSearchSection({
  conn,
  base,
  pkg = '',
  onAdded,
}: {
  conn: ServerConnection;
  base: string;
  pkg?: string;
  onAdded?: () => void;
}) {
  const { t } = useT();
  const { c, card, corners } = useAppearance();
  const [indexers, setIndexers] = useState<string[]>([]);
  const [open, setOpen] = useState(false);
  const [text, setText] = useState('');
  const [category, setCategory] = useState<CategoryId>('all');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [found, setFound] = useState<IndexerSearch | null>(null);
  const [outcomes, setOutcomes] = useState<Record<string, Outcome>>({});
  const [adding, setAdding] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    searchIndexers(conn, base, '', 'all')
      .then((r) => alive && setIndexers(r.indexers))
      .catch(() => {
        // An instance from before the search, or a refused call: no search then.
      });
    return () => {
      alive = false;
    };
  }, [conn, base]);

  if (indexers.length === 0) return null;

  const search = async () => {
    if (!text.trim() || busy) return;
    setBusy(true);
    setError(null);
    try {
      setFound(await searchIndexers(conn, base, text, category));
    } catch (e) {
      setError(errorText(t, e));
    } finally {
      setBusy(false);
    }
  };

  const add = async (id: string) => {
    const r = found?.results.find((x) => x.id === id);
    if (!r || adding) return;
    setAdding(id);
    const o = await addResult(conn, base, r, pkg);
    setOutcomes((cur) => ({ ...cur, [id]: o }));
    if (o.kind !== 'failed') onAdded?.();
    setAdding(null);
  };

  const tone = { ok: c.statusOkText, muted: c.textMuted, warn: c.statusWarnText, fail: c.statusFailSolid };

  return (
    <View style={styles.box}>
      <View style={styles.row}>
        <GlimButton tone="quiet" label={t('indexerSearch.open')} icon={(ink) => <Search color={ink} />} onPress={() => setOpen(!open)} />
      </View>

      {open && (
        <View style={[styles.panel, { backgroundColor: card.surface, ...corners.card }]}>
          <TextInput
            style={[styles.field, { backgroundColor: c.field, boxShadow: c.fieldSink, color: c.text, ...corners.control }]}
            placeholder={t('indexerSearch.query')}
            placeholderTextColor={c.fieldPlaceholder}
            accessibilityLabel={t('indexerSearch.query')}
            value={text}
            onChangeText={setText}
            onSubmitEditing={() => void search()}
            returnKeyType="search"
            autoCapitalize="none"
            autoCorrect={false}
          />
          <WellSelector
            options={CATEGORIES.map((x) => ({ value: x.id, label: t(x.label) }))}
            value={category}
            onPick={setCategory}
          />
          <ButtonRow>
            <GlimButton
              hue={2}
              label={t('indexerSearch.search')}
              icon={(ink) => <Search color={ink} />}
              busy={busy}
              disabled={!text.trim()}
              onPress={() => void search()}
            />
          </ButtonRow>

          {error && <Text style={[styles.line, { color: c.statusFailSolid }]}>{error}</Text>}
          {found?.failures.map((f) => (
            <Text key={f.indexer} style={[styles.line, { color: c.statusWarnText }]}>
              {failureText(t, f)}
            </Text>
          ))}
          {found && found.results.length === 0 && (
            <Text style={[styles.line, { color: c.textMuted }]}>{t('indexerSearch.none')}</Text>
          )}

          {found?.results.map((r) => {
            const o = outcomes[r.id];
            const line = o && resultLine(t, o);
            const meta = [r.indexer, fmtBytes(r.size), day(r.published), r.grabs !== undefined ? t('indexerSearch.grabs', { n: r.grabs }) : '']
              .filter(Boolean)
              .join(' · ');
            return (
              <View key={r.id} style={styles.result}>
                <View style={styles.resultText}>
                  <Text style={[styles.title, { color: c.text }]} numberOfLines={2}>
                    {r.title}
                  </Text>
                  <Text style={[styles.meta, { color: c.textMuted }]}>{meta}</Text>
                  {line && <Text style={[styles.line, { color: tone[line.tone] }]}>{line.text}</Text>}
                </View>
                <GlimButton
                  tone="quiet"
                  label={t('indexerSearch.add')}
                  icon={(ink) => <Plus color={ink} />}
                  busy={adding === r.id}
                  disabled={!!o && o.kind !== 'failed'}
                  onPress={() => void add(r.id)}
                />
              </View>
            );
          })}
        </View>
      )}
    </View>
  );
}

// Colours and radii are applied inline from the resolved tokens, because a
// stylesheet is built once and cannot follow a theme change.
const styles = StyleSheet.create({
  box: { marginTop: 12, gap: 8 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  panel: { padding: 14, gap: 10 },
  field: { minHeight: 48, paddingHorizontal: 14, fontSize: TYPE.body },
  line: { fontSize: TYPE.subline },
  result: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 6 },
  resultText: { flex: 1, minWidth: 0, gap: 2 },
  title: { fontSize: TYPE.body, fontWeight: '600' },
  meta: { fontSize: TYPE.meta, ...NUM },
});
