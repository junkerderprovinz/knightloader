import { useRef, useState } from 'react';
import { Pressable, ScrollView, type ScrollViewInstance, StyleSheet, View } from 'react-native';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { NUM, TYPE } from '../theme/tokens';
import { GlimButton } from './glim';
import { Glyph } from './glyphs';
import { Sheet } from './Sheet';
import { Text } from './Text';

const ROW = 48;
const SHOWN = 5;
/** How often a wheel repeats its values, so it turns past midnight both ways. */
const ROUNDS = 5;
/** A row's opacity by its distance from the middle, which stands in for the web's fading edges. */
const FADE = [1, 0.65, 0.3];

const two = (n: number) => String(n).padStart(2, '0');

/** A wheel that turns its values through the band in the middle, opened on the value it holds. */
function Wheel({ count, step, at, label, onPick }: { count: number; step: number; at: number; label: string; onPick: (i: number) => void }) {
  const { c } = useAppearance();
  // Held apart from the row, or every turn would hand the list a new offset to jump to.
  const [start] = useState(Math.floor(ROUNDS / 2) * count + at);
  const [row, setRow] = useState(start);
  const list = useRef<ScrollViewInstance>(null);
  const turnTo = (next: number) => list.current?.scrollTo({ y: next * ROW, animated: true });
  return (
    <View style={styles.half}>
      <ScrollView
        ref={list}
        style={styles.wheel}
        contentContainerStyle={styles.wheelInner}
        contentOffset={{ x: 0, y: start * ROW }}
        snapToInterval={ROW}
        decelerationRate="fast"
        nestedScrollEnabled
        showsVerticalScrollIndicator={false}
        scrollEventThrottle={16}
        onScroll={(e) => {
          const next = Math.min(Math.max(Math.round(e.nativeEvent.contentOffset.y / ROW), 0), count * ROUNDS - 1);
          if (next === row) return;
          setRow(next);
          onPick(next % count);
        }}
        accessible
        accessibilityRole="adjustable"
        accessibilityLabel={label}
        accessibilityValue={{ text: two(at * step) }}
        accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]}
        onAccessibilityAction={(e) => turnTo(row + (e.nativeEvent.actionName === 'increment' ? 1 : -1))}
      >
        {Array.from({ length: count * ROUNDS }, (_, i) => {
          const away = Math.abs(i - row);
          return (
            <Pressable key={i} onPress={() => turnTo(i)} style={[styles.row, { opacity: FADE[away] ?? 0.15 }]}>
              <Text style={[styles.rowText, NUM, { color: away ? c.textMuted : c.text }, !away && styles.chosen]}>{two((i % count) * step)}</Text>
            </Pressable>
          );
        })}
      </ScrollView>
      <Text style={[styles.name, { color: c.textSub }]}>{label}</Text>
    </View>
  );
}

/** TimeSheet picks an hour and a minute in steps of five, as "HH:MM". */
export function TimeSheet({ value, onClose, onPick }: { value: string; onClose: () => void; onPick: (at: string) => void }) {
  const { t } = useT();
  const { accentSoft, corners } = useAppearance();
  const [hh, mm] = value.split(':').map(Number);
  const [h, setH] = useState(hh);
  const [m, setM] = useState(Math.round(mm / 5) % 12);
  return (
    <Sheet
      visible
      title={t('backup.time')}
      onClose={onClose}
      foot={
        <>
          <GlimButton tone="quiet" label={t('settings.cancel')} onPress={onClose} />
          <GlimButton
            label={t('backup.apply')}
            icon={(ink) => <Glyph name="check" color={ink} size={18} />}
            onPress={() => onPick(`${two(h)}:${two(m * 5)}`)}
          />
        </>
      }
    >
      <View style={styles.wheels}>
        <View style={[styles.band, corners.control, { backgroundColor: accentSoft }]} />
        <Wheel count={24} step={1} at={h} label={t('backup.hour')} onPick={setH} />
        <Wheel count={12} step={5} at={m} label={t('backup.minute')} onPick={setM} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  wheels: { flexDirection: 'row', justifyContent: 'center', direction: 'ltr' },
  band: { position: 'absolute', top: 2 * ROW, height: ROW, left: 0, right: 0 },
  half: { width: 96, gap: 8 },
  wheel: { height: ROW * SHOWN, flexGrow: 0 },
  wheelInner: { paddingVertical: 2 * ROW },
  row: { height: ROW, alignItems: 'center', justifyContent: 'center' },
  rowText: { fontSize: TYPE.status },
  chosen: { fontWeight: '600' },
  name: { fontSize: TYPE.meta, textAlign: 'center' },
});
