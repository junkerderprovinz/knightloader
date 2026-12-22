import type { Light } from './appearance';
import { contrastOn } from './contrast';

// GlimStone's light engine as React Native box shadows, from tokens.css. A
// card stands off its ground by its step, a light top edge and a short shadow,
// never by a frame. Off keeps the plain shadows, edge adds the top edge, and
// glow and the hidden stone brighten it and let light fall in from the top.

const lit = (light: Light) => light === 'glow' || light === 'stone';

/** The shadow of a raised surface, a card and what sticks to one. */
export function raisedShadow(light: Light, dark: boolean): string {
  if (light === 'off') {
    return dark
      ? '0 1px 2px rgba(0, 0, 0, 0.4), 0 18px 40px -24px rgba(0, 0, 0, 0.85)'
      : '0 1px 2px rgba(0, 0, 0, 0.06), 0 18px 40px -24px rgba(0, 0, 0, 0.35)';
  }
  const edge = lit(light)
    ? dark
      ? 'inset 0 1px 0 0 rgba(255, 255, 255, 0.16), inset 0 18px 28px -22px rgba(255, 255, 255, 0.08)'
      : 'inset 0 1px 0 0 rgba(255, 255, 255, 1), inset 0 18px 28px -22px rgba(255, 255, 255, 0.9)'
    : dark
      ? 'inset 0 1px 0 0 rgba(255, 255, 255, 0.1)'
      : 'inset 0 1px 0 0 rgba(255, 255, 255, 0.9)';
  const lift = dark
    ? '0 1px 2px rgba(0, 0, 0, 0.4), 0 6px 20px -8px rgba(0, 0, 0, 0.7)'
    : '0 1px 2px rgba(0, 0, 0, 0.05), 0 6px 20px -8px rgba(0, 0, 0, 0.12)';
  return `${edge}, ${lift}`;
}

/** The shadow of a lit control, the quiet button, or undefined with the light off. */
export function controlShadow(light: Light, dark: boolean): string | undefined {
  if (light === 'off') return undefined;
  const top = lit(light) ? (dark ? 0.16 : 0.85) : dark ? 0.1 : 0.7;
  return `inset 0 1px 0 0 rgba(255, 255, 255, ${top}), 0 1px 2px rgba(0, 0, 0, ${dark ? 0.3 : 0.08})`;
}

/**
 * The light a fill of `hue` sheds under glow and stone: a bright top edge and
 * a halo of 70% of the fill, GlimStone's `--elevation-accent` and
 * `--light-halo`. The main button, a selection and an on switch take it; the
 * other levels shed none.
 */
export function accentLight(light: Light, hue: string): string | undefined {
  if (!lit(light) || !/^#[0-9a-fA-F]{6}$/.test(hue)) return undefined;
  const n = parseInt(hue.slice(1), 16);
  return `inset 0 1px 0 0 rgba(255, 255, 255, 0.45), 0 0 16px -3px rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, 0.7)`;
}

/**
 * The lift of a chosen tile that keeps a colour of its own, such as a coin:
 * GlimStone's `--elevation-accent` without the halo, which would ring it in a
 * second colour.
 */
export function accentLift(light: Light): string | undefined {
  if (!lit(light)) return undefined;
  return 'inset 0 1px 0 0 rgba(255, 255, 255, 0.45), inset 0 0 0 1px rgba(0, 0, 0, 0.12), 0 1px 2px rgba(0, 0, 0, 0.25)';
}

/**
 * A chosen row, chip or tile: filled with `fill`, the accent or a rainbow
 * position, its words and glyph in the ink the colour engine works out for that
 * fill, so it reads at 4.5:1 whatever accent is picked. Under glow it catches
 * the light as the main button does.
 */
export function selection(fill: string, light: Light): { fill: { backgroundColor: string; boxShadow?: string }; ink: string } {
  return { fill: { backgroundColor: fill, boxShadow: accentLight(light, fill) }, ink: contrastOn(fill) };
}

/** The shadow under what floats over the page at every light level: the
 *  action button, its menu, a sheet and a toast. */
export function floatShadow(dark: boolean): string {
  return dark
    ? '0 4px 8px -2px rgba(0, 0, 0, 0.45), 0 16px 32px -12px rgba(0, 0, 0, 0.75)'
    : '0 4px 8px -2px rgba(0, 0, 0, 0.1), 0 16px 32px -12px rgba(0, 0, 0, 0.22)';
}
