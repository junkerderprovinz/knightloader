// Sizes and speeds as GlimStone's formatFileSize writes them on an English
// page, in steps of 1024 like the web UI and the extension. React Native's
// Intl has no unit style on older Android, so the words are written out here.
//
// It imports nothing at run time, so check-narrowing.mjs can load it in node.

const UNITS = ['byte', 'KB', 'MB', 'GB', 'TB'];

/** sizeText is a byte count in the largest unit that keeps it at one or more. */
export function sizeText(n: number): string {
  return figure(n, 1024, UNITS);
}

function figure(n: number, step: number, units: string[]): string {
  let unit = 0;
  let value = Number.isFinite(n) && n > 0 ? n : 0;
  while (value >= step && unit < units.length - 1) {
    value /= step;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${Number(value.toFixed(digits))} ${units[unit]}`;
}

/** What a speed is counted in, the instance's setting: MB/s or Mbit/s. */
export type SpeedUnit = 'bytes' | 'bits';

const BIT_RATES = ['bit/s', 'Kbit/s', 'Mbit/s', 'Gbit/s'];

/** rateText is a transfer rate from bytes a second: a size a second, or bits in steps of 1000. */
export function rateText(n: number, unit: SpeedUnit = 'bytes'): string {
  if (unit === 'bytes') return `${sizeText(n)}/s`;
  return figure(n * 8, 1000, BIT_RATES);
}
