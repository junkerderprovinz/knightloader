// How the quick settings' two fields read and write their numbers, the rules
// of the web's speed limit and simultaneous downloads fields
// (UnitNumberInput and NumberInput in web/src/components/ui.tsx).
//
// It imports nothing at run time, so check-narrowing.mjs can load it in node.

import type { SpeedUnit } from '../api/sizeText';

export interface RateUnit {
  label: 'KB/s' | 'MB/s' | 'GB/s' | 'Mbit/s';
  factor: number;
}

/** Steps of 1024, as the speed graph prints rates. Untranslated symbols. */
const RATE_UNITS: RateUnit[] = [
  { label: 'KB/s', factor: 1024 },
  { label: 'MB/s', factor: 1024 ** 2 },
  { label: 'GB/s', factor: 1024 ** 3 },
];

/** Speeds shown in bits have the one unit, as the web's field does. */
const BIT_UNITS: RateUnit[] = [{ label: 'Mbit/s', factor: 1_000_000 / 8 }];

/** rateUnits are the units a limit can be written in. */
export const rateUnits = (speed: SpeedUnit): RateUnit[] => (speed === 'bits' ? BIT_UNITS : RATE_UNITS);

/** The settings page's own bounds for how many downloads run at once. */
export const MAX_CONCURRENT = { min: 1, max: 64 };

/** unitFor is the largest unit the value fills at least once, the smallest for nothing. */
export function unitFor(bytes: number, speed: SpeedUnit = 'bytes'): RateUnit {
  const units = rateUnits(speed);
  let found = units[0];
  for (const u of units) if (u.factor <= bytes) found = u;
  return found;
}

/** amountIn is a value in a unit, with at most two decimals and no trailing zeros. */
export function amountIn(bytes: number, u: RateUnit): string {
  return String(Math.round((bytes / u.factor) * 100) / 100);
}

/**
 * bytesOf reads a typed amount in a unit, a decimal comma included, or null
 * for anything that is no amount, which the field then holds without saving.
 */
export function bytesOf(text: string, u: RateUnit): number | null {
  const m = /^\s*(\d+(?:[.,]\d*)?|[.,]\d+)\s*$/.exec(text);
  if (!m) return null;
  return Math.round(Number(m[1].replace(',', '.')) * u.factor);
}

/** stepCount moves a count by one within the bounds. */
export function stepCount(n: number, by: 1 | -1): number {
  return Math.min(MAX_CONCURRENT.max, Math.max(MAX_CONCURRENT.min, n + by));
}

/** countOf reads a typed count, held to the bounds, or null for anything that is no whole number. */
export function countOf(text: string): number | null {
  if (!/^\s*\d+\s*$/.test(text)) return null;
  return Math.min(MAX_CONCURRENT.max, Math.max(MAX_CONCURRENT.min, Number(text)));
}

/** fitsAmount says whether an amount field may hold `text` while it is typed:
 *  digits with one decimal point or comma, or nothing yet. */
export function fitsAmount(text: string): boolean {
  return /^\d*(?:[.,]\d*)?$/.test(text);
}

/** fitsCount says whether a count field may hold `text` while it is typed. */
export function fitsCount(text: string): boolean {
  return /^\d*$/.test(text);
}
