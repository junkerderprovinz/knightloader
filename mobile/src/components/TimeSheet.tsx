import { useEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { NUM, TYPE } from '../theme/tokens';
import { GlimButton } from './glim';
import { Glyph } from './glyphs';
import { Sheet } from './Sheet';
import { Text } from './Text';

const ITEM = 40;
const SHOWN = 5;

const two = (n: number) => String(n).padStart(2, '0');

/** A column of the time wheel, opened on the value it holds. */
function Wheel({ count, step, at, label, onPick }: { count: number; step: number; at: number; label: string; onPick: (i: number) => void }) {
  const { c, accentSoft, accentInk, corners } = useAppearance();
  return (
    <ScrollView
      style={styles.wheel}
      contentContainerStyle={styles.wheelInner}
      contentOffset={{ x: 0, y: Math.max(0, at - 2) * ITEM }}
      showsVerticalScrollIndicator={false}
      accessibilityLabel={label}
    >
      {Array.from({ length: count }, (_, i) => (
        <Pressable
          key={i}
          onPress={() => onPick(i)}
          accessibilityRole="button"
          accessibilityState={{ selected: i === at }}
          style={[styles.item, corners.control, i === at && { backgroundColor: accentSoft }]}
        >
          <Text style={[styles.itemText, NUM, { color: i === at ? accentInk : c.text }]}>{two(i * step)}</Text>
        </Pressable>
      ))}
    </ScrollView>
  );
}

/** TimeSheet picks an hour and a minute in steps of five, as "HH:MM". */
export function TimeSheet({ visible, value, onClose, onPick }: { visible: boolean; value: string; onClose: () => void; onPick: (at: string) => void }) {
  const { t } = useT();
  const { c } = useAppearance();
  const [h, setH] = useState(0);
  const [m, setM] = useState(0);
  useEffect(() => {
    if (!visible) return;
    const [hh, mm] = value.split(':').map(Number);
    setH(hh);
    setM(Math.round(mm / 5) % 12);
  }, [visible, value]);
  return (
    <Sheet
      visible={visible}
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
        <Wheel count={24} step={1} at={h} label={t('backup.hour')} onPick={setH} />
        <Text style={[styles.colon, { color: c.textSub }]}>:</Text>
        <Wheel count={12} step={5} at={m} label={t('backup.minute')} onPick={setM} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  wheels: { flexDirection: 'row', justifyContent: 'center', alignItems: 'center', gap: 8, direction: 'ltr' },
  wheel: { height: ITEM * SHOWN, flexGrow: 0, width: 72 },
  wheelInner: { gap: 2 },
  item: { height: ITEM - 2, alignItems: 'center', justifyContent: 'center' },
  itemText: { fontSize: TYPE.status },
  colon: { fontSize: TYPE.status, fontWeight: '600' },
});
