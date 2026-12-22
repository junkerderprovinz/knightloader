import { Animated, StyleSheet } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { useShake } from '../theme/MotionContext';
import { NUM, TYPE } from '../theme/tokens';
import { Text, TextInput } from './Text';

/**
 * A number with its unit beside it (GlimStone's num field). A character that
 * cannot belong to the number is refused where it is typed: the field keeps
 * what it had and shakes, rather than holding a letter it could never save.
 */
export function NumberField({
  value,
  onChange,
  fits,
  unit,
  label,
  decimal,
  width = 52,
  onBlur,
}: {
  value: string;
  onChange: (text: string) => void;
  /** Whether the field may hold this text while it is typed. */
  fits: (text: string) => boolean;
  unit?: string;
  label: string;
  decimal?: boolean;
  width?: number;
  /** For a field that puts back its saved value when left holding none. */
  onBlur?: () => void;
}) {
  const { c, corners } = useAppearance();
  const { style: shaking, shake } = useShake();
  return (
    <Animated.View
      style={[styles.num, corners.control, shaking, { backgroundColor: c.field, boxShadow: c.fieldSink }, !unit && styles.bare]}
    >
      <TextInput
        style={[styles.fld, NUM, { width, color: c.text }]}
        value={value}
        onChangeText={(next) => (fits(next) ? onChange(next) : shake())}
        keyboardType={decimal ? 'decimal-pad' : 'number-pad'}
        accessibilityLabel={unit ? `${label}, ${unit}` : label}
        selectTextOnFocus
        onBlur={onBlur}
      />
      {unit ? <Text style={[styles.unit, { color: c.textSub }]}>{unit}</Text> : null}
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  // Figures and units read left to right in every language.
  num: { direction: 'ltr', flexDirection: 'row', alignItems: 'center', minHeight: 40, paddingEnd: 12 },
  bare: { paddingEnd: 6 },
  fld: { minHeight: 40, paddingStart: 8, paddingEnd: 6, textAlign: 'right', fontSize: TYPE.body },
  unit: { fontSize: TYPE.body },
});
