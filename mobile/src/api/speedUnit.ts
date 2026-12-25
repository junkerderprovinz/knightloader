import AsyncStorage from '@react-native-async-storage/async-storage';
import type { SpeedUnit } from './sizeText';

// The unit is chosen in the instance's own settings. This phone keeps a copy,
// because the watch writes its notification without asking for the look.
const KEY = 'kl-speed-unit';

let current: SpeedUnit | undefined;

void AsyncStorage.getItem(KEY)
  .then((raw) => {
    current ??= raw === 'bits' ? 'bits' : 'bytes';
  })
  .catch(() => {});

/** speedUnit is what speeds are counted in. */
export const speedUnit = (): SpeedUnit => current ?? 'bytes';

/** takeSpeedUnit follows what an instance answered, bytes for one too old to say. */
export function takeSpeedUnit(answer: string | undefined): void {
  const next: SpeedUnit = answer === 'bits' ? 'bits' : 'bytes';
  if (current === next) return;
  current = next;
  void AsyncStorage.setItem(KEY, next).catch(() => {});
}
