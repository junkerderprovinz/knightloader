import { useState, type ReactNode } from 'react';
import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { TYPE } from '../theme/tokens';
import { FIELD_GAP, fieldsBelow } from './fieldFit';
import { InfoTip } from './InfoTip';
import { Text } from './Text';

/** How wide a box stands beside its name where the card names no width. */
const BOX = 160;
const HINT = 15;
const HINT_GAP = 6;

/**
 * The fields of one card (GlimStone, "Fields"): all boxes are equally wide,
 * beside their names while every name has room there, and otherwise all under
 * them at the card's width.
 */
export function FieldRows({
  fields,
  box = BOX,
  rowStyle,
  style,
}: {
  fields: { label: string; info?: string; field: ReactNode }[];
  box?: number;
  /** Each row's own ground, where it has one. */
  rowStyle?: StyleProp<ViewStyle>;
  style?: StyleProp<ViewStyle>;
}) {
  const { c } = useAppearance();
  const [room, setRoom] = useState(0);
  const [widths, setWidths] = useState<Record<string, number>>({});
  const names = fields.map((f) => (widths[f.label] ?? 0) + (f.info ? HINT_GAP + HINT : 0));
  const below = fieldsBelow(room, names, box);
  return (
    <View style={[styles.rows, style]}>
      {/* The names at full width, out of sight, so a wrapped one is still known at its whole length. */}
      <View
        style={styles.measure}
        pointerEvents="none"
        importantForAccessibility="no-hide-descendants"
        accessibilityElementsHidden
      >
        {fields.map((f) => (
          <Text
            key={f.label}
            style={styles.name}
            onLayout={(e) => {
              const w = Math.ceil(e.nativeEvent.layout.width);
              setWidths((was) => (was[f.label] === w ? was : { ...was, [f.label]: w }));
            }}
          >
            {f.label}
          </Text>
        ))}
      </View>
      {fields.map((f) => (
        <View key={f.label} style={rowStyle}>
          <View onLayout={(e) => setRoom(e.nativeEvent.layout.width)} style={below ? styles.below : styles.beside}>
            <View style={styles.nameLine}>
              <Text style={[styles.name, { color: c.text }]}>{f.label}</Text>
              {f.info ? <InfoTip text={f.info} size={HINT} /> : null}
            </View>
            <View style={below ? null : { width: box }}>{f.field}</View>
          </View>
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  rows: { gap: 12 },
  measure: { position: 'absolute', top: 0, left: 0, width: 4000, flexDirection: 'row', opacity: 0 },
  beside: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: FIELD_GAP },
  below: { gap: 6 },
  nameLine: { flexDirection: 'row', alignItems: 'center', gap: HINT_GAP, flexShrink: 1 },
  name: { fontSize: TYPE.body, flexShrink: 1 },
});
