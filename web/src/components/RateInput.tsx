import { componentText } from '@glimstone/core/componentTexts';
import { RateField } from '@glimstone/react/RateField';
import { useT } from '../lib/i18n';
import { useSpeedUnit } from '../lib/speedUnit';

/** RateField counts in KB/s, KnightLoader's limits in bytes per second. */
const KB = 1024;

/**
 * RateInput is a speed limit as GlimStone's rate field draws it, in KB/s up to
 * a megabyte and MB/s from there, or in Mbit/s, with no unit to pick. `value` and `onValue`
 * are bytes per second, 0 for no limit, which the field shows empty.
 */
export function RateInput({ value, onValue, label }: { value: number; onValue: (bytes: number) => void; label?: string }) {
  const { lang } = useT();
  return (
    <RateField
      value={Math.round(value / KB)}
      onChange={(kb) => onValue(kb * KB)}
      speed={useSpeedUnit()}
      text={componentText(lang).rateField}
      aria-label={label}
    />
  );
}
