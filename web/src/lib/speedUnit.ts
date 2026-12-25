// Whether speeds read in MB/s or Mbit/s. The choice belongs to the instance, so
// the phone app shows the same, and this browser keeps a copy because the first
// figures are drawn before the settings have arrived.
import { useSyncExternalStore } from 'react';
import type { SpeedUnit } from '@glimstone/core/speedUnit';

const CACHE = 'kl-speed-unit';

/** asSpeedUnit narrows a value from the server or from storage, bytes for anything unknown. */
export const asSpeedUnit = (v: unknown): SpeedUnit => (v === 'bits' ? 'bits' : 'bytes');

function read(): SpeedUnit {
  try {
    return asSpeedUnit(localStorage.getItem(CACHE));
  } catch {
    return 'bytes';
  }
}

let current: SpeedUnit | undefined;
const listeners = new Set<() => void>();

/** speedUnit is what speeds are counted in. */
export function speedUnit(): SpeedUnit {
  current ??= read();
  return current;
}

/** setSpeedUnit takes the instance's choice and keeps this browser's copy of it. */
export function setSpeedUnit(next: SpeedUnit): void {
  if (speedUnit() === next) return;
  current = next;
  try {
    if (next === 'bytes') localStorage.removeItem(CACHE);
    else localStorage.setItem(CACHE, next);
  } catch {
    // Without storage the next load starts in bytes until the settings arrive.
  }
  for (const fn of listeners) fn();
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** The unit in force, re-rendering the caller when it changes. */
export function useSpeedUnit(): SpeedUnit {
  return useSyncExternalStore(subscribe, speedUnit, speedUnit);
}
