import { useState } from 'react';
import { Animated, Pressable, StyleSheet, View } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { useShake } from '../theme/MotionContext';
import { NUM, TYPE } from '../theme/tokens';
import { Glyph } from './glyphs';
import { WellList } from './glim';
import { Text, TextInput } from './Text';

/**
 * A number with its unit inside the field (GlimStone's num field), as wide as
 * the row gives it. With `units` a tap on the unit picks another one. A
 * character that cannot belong to the number is refused where it is typed: the
 * field keeps what it had and shakes, rather than holding a letter it could
 * never save.
 */
export function NumberField<U extends string>({
  value,
  onChange,
  fits,
  unit,
  units,
  onUnit,
  label,
  decimal,
  onBlur,
}: {
  value: string;
  onChange: (text: string) => void;
  /** Whether the field may hold this text while it is typed. */
  fits: (text: string) => boolean;
  unit?: U;
  /** The units to pick from, for a value that can be written in more than one. */
  units?: readonly U[];
  onUnit?: (unit: U) => void;
  label: string;
  decimal?: boolean;
  /** For a field that puts back its saved value when left holding none. */
  onBlur?: () => void;
}) {
  const { c, corners } = useAppearance();
  const { style: shaking, shake } = useShake();
  const [open, setOpen] = useState(false);
  const word = unit ? <Text style={[styles.unit, { color: c.textSub }]}>{unit}</Text> : null;
  return (
    <Animated.View style={[styles.num, corners.control, shaking, { backgroundColor: c.field, boxShadow: c.fieldSink }]}>
      <TextInput
        style={[styles.fld, NUM, { color: c.text }]}
        value={value}
        onChangeText={(next) => (fits(next) ? onChange(next) : shake())}
        keyboardType={decimal ? 'decimal-pad' : 'number-pad'}
        accessibilityLabel={unit ? `${label}, ${unit}` : label}
        selectTextOnFocus
        onBlur={onBlur}
      />
      {unit && units && onUnit ? (
        <>
          <Pressable
            onPress={() => setOpen(true)}
            accessibilityRole="button"
            accessibilityLabel={unit}
            accessibilityState={{ expanded: open }}
            style={styles.pick}
          >
            {word}
            <View style={styles.caret}>
              <Glyph name="back" color={c.textSub} size={14} />
            </View>
          </Pressable>
          <WellList
            options={units.map((u) => ({ value: u, label: u }))}
            value={unit}
            open={open}
            onClose={() => setOpen(false)}
            onPick={onUnit}
          />
        </>
      ) : (
        word
      )}
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  // Figures and units read left to right in every language.
  num: { direction: 'ltr', flexDirection: 'row', alignItems: 'center', minHeight: 40, paddingEnd: 12 },
  fld: { flex: 1, minWidth: 0, minHeight: 40, paddingStart: 8, paddingEnd: 6, textAlign: 'right', fontSize: TYPE.body },
  unit: { fontSize: TYPE.body },
  pick: { flexDirection: 'row', alignItems: 'center', gap: 4, minHeight: 40 },
  caret: { transform: [{ rotate: '-90deg' }] },
});
