// Sizes and speeds as GlimStone's formatFileSize writes them on an English
// page, in steps of 1024 like the web UI and the extension. React Native's
// Intl has no unit style on older Android, so the words are written out here.
//
// It imports nothing at run time, so check-narrowing.mjs can load it in node.

const UNITS = ['byte', 'KB', 'MB', 'GB', 'TB'];

/** sizeText is a byte count in the largest unit that keeps it at one or more. */
export function sizeText(n: number): string {
  let unit = 0;
  let value = Number.isFinite(n) && n > 0 ? n : 0;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${Number(value.toFixed(digits))} ${UNITS[unit]}`;
}

/** rateText is a transfer rate, a size a second. */
export const rateText = (n: number): string => `${sizeText(n)}/s`;
