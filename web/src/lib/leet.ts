/**
 * The 1337 easter egg (docs/easter-eggs.md): with the speed limit at exactly
 * 1337 KB/s, the speed curve runs on the hidden storm motion level. The
 * settings field and the curve both ask this function, so they agree.
 *
 * settings.speedLimit is bytes per second while the egg is counted in the
 * speed field's KB/s, so the value to match is 1337 of them. Nothing is
 * stored: any other number turns the egg off.
 */
const LEET_KB = 1337;

/** Whether a speed limit in bytes per second is the 1337 KB/s the egg listens for. */
export function isLeet(speedLimitBytes: number): boolean {
  return speedLimitBytes === LEET_KB * 1024;
}
