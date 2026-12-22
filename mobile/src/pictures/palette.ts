// A picture's colours, the web's .glim-art custom properties worked out from
// the app's resolved tokens, since React Native has no color-mix(). The roles
// are the kit's: the accent and its shade, the stone for bodies, the ground for
// an opening, the muted text for small details, the text colour for the
// brightest marks, and the settled green. On the light ramp the accent stands
// pure and its shade sinks toward its deepened ink, since black turns a yellow
// olive; on the dark ramps the accent leans toward its ink and its shade mixes
// toward black, as the green's does. The light ramp's stone and ground take in
// some of the text, or both fade into a card. The stone shade sinks toward the
// ground, since black on the light ramp turns a stripe into a heavy band. On
// the dark ramp it keeps three quarters of the stone, or it lands on a window's
// surface, and on OLED the black ground already holds it under the window.
import { deepen, mixOklab } from '../theme/contrast';
import type { Look } from '../theme/stone';
import type { Palette } from '../theme/tokens';

export type ArtRole = 'accent' | 'accent-shade' | 'stone' | 'stone-shade' | 'deep' | 'detail' | 'cut' | 'ok' | 'ok-shade';

export type ArtPalette = Record<ArtRole, string>;

const BLACK = '#000000';

/**
 * artPalette is the picture palette on `c`, the palette of `look` the picture
 * stands on, with `accentInk` the accent as text on that ground, as the web
 * mixes it.
 */
export function artPalette(
  c: Pick<Palette, 'bg' | 'surface3' | 'textMuted' | 'text' | 'statusOkSolid'>,
  accent: string,
  accentInk: string,
  look: Look,
): ArtPalette {
  const light = look === 'light';
  const art = light ? accent : mixOklab(accent, accentInk);
  const stone = light ? mixOklab(c.surface3, c.text, 0.72) : c.surface3;
  const deep = light ? mixOklab(c.bg, c.text, 0.88) : c.bg;
  return {
    accent: art,
    'accent-shade': light ? mixOklab(accent, deepen(accentInk, 0.8)) : mixOklab(art, BLACK, 0.76),
    stone,
    'stone-shade': mixOklab(stone, deep, look === 'dark' ? 0.75 : 0.55),
    deep,
    detail: c.textMuted,
    cut: c.text,
    ok: c.statusOkSolid,
    'ok-shade': mixOklab(c.statusOkSolid, BLACK, 0.78),
  };
}
