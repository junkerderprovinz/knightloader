// The contrast arithmetic of WCAG 2 and the inks the colour engine computes
// with it (GlimStone's rule 45). Every ink handed out here reaches 4.5:1, the
// minimum for body text, whatever colour somebody picked or the system gave.

/** The ratio body text needs, and the floor of every ink computed here. */
export const MIN_TEXT_CONTRAST = 4.5;

/** The ratio a coloured mark needs against its ground to be told apart from it (WCAG 1.4.11). */
export const MIN_MARK_CONTRAST = 3;

// Carbon's own ink: on a yellow accent a brown-tinted black reads as a smudge.
const DARK_INK = '#161616';
const WHITE = '#FFFFFF';
const BLACK = '#000000';

/**
 * The stone steps of index.css the inks are measured on, as the lightness, the
 * share of the accent's chroma and its cap: each theme's card, where accent
 * text mostly sits, and each theme's text, which a filled control's hover
 * moves toward. OLED's darker card only adds to the dark figure, so the dark
 * ink holds there as well.
 */
export const STONE = {
  lightCard: [0.997, 0.01, 0.002],
  darkCard: [0.235, 0.07, 0.011],
  lightText: [0.2, 0.05, 0.009],
  darkText: [0.95, 0.03, 0.005],
} as const;
// The share of the accent in --accent-soft, which applyAccent writes.
const SOFT_SHARE = 0.14;

type Rgb = [number, number, number];

export function validHex(hex: string | undefined): hex is string {
  return !!hex && /^#[0-9a-fA-F]{6}$/.test(hex);
}

function rgb(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function hexOf(c: Rgb): string {
  return '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('').toUpperCase();
}

/** `amount` of `to` in `from`, the way color-mix() in srgb mixes. */
function mix(from: Rgb, to: Rgb, amount: number): Rgb {
  return [0, 1, 2].map((i) => from[i] + (to[i] - from[i]) * amount) as Rgb;
}

// Relative luminance. The channels are linearised first, since raw sRGB
// overstates blue and understates green.
function luminance(c: Rgb): number {
  const lin = (v: number) => {
    const s = v / 255;
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2]);
}

function ratio(a: Rgb, b: Rgb): number {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** contrastRatio is the WCAG ratio of two `#rrggbb` colours, from 1 to 21. */
export function contrastRatio(a: string, b: string): number {
  return ratio(rgb(a), rgb(b));
}

/**
 * pushed moves `from` toward `to` just far enough to reach the minimum against
 * `ground`. The ratio only grows on the way while `to` lies on the far side of
 * `from` from the ground, so halving finds the least amount that does it.
 */
function pushed(from: Rgb, to: Rgb, ground: Rgb): string {
  const reaches = (t: number) => ratio(mix(from, to, t).map(Math.round) as Rgb, ground) >= MIN_TEXT_CONTRAST;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 16; i++) {
    const mid = (lo + hi) / 2;
    if (reaches(mid)) hi = mid;
    else lo = mid;
  }
  return hexOf(mix(from, to, hi));
}

/**
 * contrastOn is the ink for text or a glyph on a fill of the given colour:
 * white or Carbon's near-black, whichever reads better. On the mid-tones where
 * neither reaches 4.5:1 the near-black goes on toward black until it does,
 * which it always can.
 */
export function contrastOn(hex: string): string {
  if (!validHex(hex)) return WHITE;
  const fill = rgb(hex);
  const onWhite = ratio(fill, rgb(WHITE));
  const onDark = ratio(fill, rgb(DARK_INK));
  if (onWhite > onDark && onWhite >= MIN_TEXT_CONTRAST) return WHITE;
  if (onDark >= MIN_TEXT_CONTRAST) return DARK_INK;
  return pushed(rgb(DARK_INK), rgb(BLACK), fill);
}

/**
 * The lightness steps of the accent as ink, index.css's --ink-l-light and
 * --ink-l-dark: on the light theme the ink sits at this OKLab lightness or
 * below, on the dark ones at this one or above. index.css's contrast step
 * (prefers-contrast: more) takes the second pair.
 */
export const INK_LIGHTNESS = { light: 0.5, dark: 0.74, lightMore: 0.4, darkMore: 0.84 } as const;

/**
 * The lightness a glyph comes down to on the light theme, index.css's
 * --glyph-l-light. A glyph is a shape and not text, so it keeps the accent
 * clean and only a paler colour darkens to stay visible on white. The contrast
 * step takes the ink's.
 */
export const GLYPH_LIGHTNESS = { light: 0.86, lightMore: 0.4 } as const;

export type Oklab = [number, number, number];

const linear = (v: number) => {
  const s = v / 255;
  return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
};
const gamma = (v: number) => (v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055);

// OKLab's lightness follows what the eye sees, so one step gives every hue
// nearly the same contrast, where a mix toward black in sRGB lands blue far
// darker than yellow.
export function oklabOf(hex: string): Oklab {
  const [r, g, b] = rgb(hex).map(linear) as Rgb;
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

// Each channel is clipped into sRGB, as the browser does: a step toward white
// can leave it by a hair.
export function srgbOf([L, a, b]: Oklab): string {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const c = [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
  return hexOf(c.map((v) => Math.round(Math.min(1, Math.max(0, gamma(v))) * 255)) as Rgb);
}

/**
 * stoneOf is a stone step as index.css paints it for the accent `hex`:
 * `lightness` in OKLab, in the accent's hue, with `share` of its chroma and at
 * most `cap`.
 */
export function stoneOf(hex: string, lightness: number, share: number, cap: number): string {
  const [, a, b] = oklabOf(hex);
  const c = Math.hypot(a, b);
  const k = c === 0 ? 0 : Math.min(c * share, cap) / c;
  return srgbOf([lightness, a * k, b * k]);
}

/** darkenTo is `hex` moved toward black in OKLab until its lightness is at most `lightness`. */
export function darkenTo(hex: string, lightness: number): string {
  const [l, a, b] = oklabOf(hex);
  if (l <= lightness) return hex.toUpperCase();
  const k = lightness / l;
  return srgbOf([lightness, a * k, b * k]);
}

/** lightenTo is `hex` moved toward white in OKLab until its lightness is at least `lightness`. */
export function lightenTo(hex: string, lightness: number): string {
  const [l, a, b] = oklabOf(hex);
  if (l >= lightness) return hex.toUpperCase();
  const k = (1 - lightness) / (1 - l);
  return srgbOf([lightness, a * k, b * k]);
}

/**
 * markColours is `hex` as a mark on each theme's card: its own colour where it
 * stands out there, else lifted on the dark card or deepened on the light one
 * in OKLab lightness just far enough to reach 3:1.
 */
export function markColours(hex: string): { light: string; dark: string } {
  const card = (lightness: number) => srgbOf([lightness, 0, 0]);
  const reach = (ground: string, step: number) => {
    let at = hex.toUpperCase();
    for (let l = oklabOf(hex)[0]; contrastRatio(at, ground) < MIN_MARK_CONTRAST && l > 0 && l < 1; l += step) {
      at = step > 0 ? lightenTo(hex, l) : darkenTo(hex, l);
    }
    return at;
  };
  return { light: reach(card(STONE.lightCard[0]), -0.01), dark: reach(card(STONE.darkCard[0]), 0.01) };
}

/**
 * inkCss is the CSS that moves `colour` onto each theme's step the way
 * darkenTo and lightenTo do, for an ink the stylesheet derives from a colour it
 * only knows at run time, such as a rainbow position.
 */
export function inkCss(colour: string): string {
  return rampCss(colour, 'var(--ink-l-light)');
}

/** glyphCss is the same for a glyph, which stays clean on the light theme. */
export function glyphCss(colour: string): string {
  return rampCss(colour, 'var(--glyph-l-light)');
}

function rampCss(colour: string, down: string): string {
  const up = 'var(--ink-l-dark)';
  const light = `oklab(from ${colour} min(l, ${down}) calc(a * min(1, ${down} / l)) calc(b * min(1, ${down} / l)))`;
  const dark = `oklab(from ${colour} max(l, ${up}) calc(a * min(1, (1 - ${up}) / (1 - l))) calc(b * min(1, (1 - ${up}) / (1 - l))))`;
  return `light-dark(${light}, ${dark})`;
}

/**
 * accentInks is the accent as text on each theme where index.css's own step
 * falls short of 4.5:1 on that theme's card or on the accent's own wash there
 * (--accent-soft, a picked row or a selected badge), and undefined where the
 * step holds, which it does for every preset. Each starts from the step and,
 * should that fall short, goes on in sRGB: the light ink toward black, the
 * dark one toward white.
 */
export function accentInks(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const accent = rgb(hex);
  const light = rgb(darkenTo(hex, INK_LIGHTNESS.light));
  const dark = rgb(lightenTo(hex, INK_LIGHTNESS.dark));
  const lightCard = rgb(stoneOf(hex, ...STONE.lightCard));
  const darkCard = rgb(stoneOf(hex, ...STONE.darkCard));
  // The wash darkens the light card and lightens the dark one, so it is the
  // tighter ground on either theme.
  const lightWash = mix(lightCard, accent, SOFT_SHARE).map(Math.round) as Rgb;
  const darkWash = mix(darkCard, accent, SOFT_SHARE).map(Math.round) as Rgb;
  const reads = (ink: Rgb, card: Rgb, wash: Rgb) => Math.min(ratio(ink, card), ratio(ink, wash)) >= MIN_TEXT_CONTRAST;
  return {
    light: reads(light, lightCard, lightWash) ? undefined : pushed(light, rgb(BLACK), lightWash),
    dark: reads(dark, darkCard, darkWash) ? undefined : pushed(dark, rgb(WHITE), darkWash),
  };
}

// The hover's step, color-mix(accent 85%, text) in index.css.
const HOVER_STEP = 0.15;

/** The least contrast between a control's resting fill and its hovered one, so a hover always shows. */
export const MIN_HOVER_STEP = 1.08;

/**
 * accentHovers is the hover of an accent fill on each theme where index.css's
 * step toward the text colour would take the fill's ink under 4.5:1 or barely
 * move the fill. The first happens on the mid-tones, where the ink only just
 * clears the fill: a grey such as #777777 carries a black ink, and on the
 * light theme its hover darkens toward that black. The second happens where
 * the accent is already close to the text colour, as a light accent is on the
 * dark theme. The hover then takes the same step away from the ink, or toward
 * it where that moves the fill too little, keeping the ink at 4.5:1.
 * Undefined means the stylesheet's step holds.
 */
export function accentHovers(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const fill = rgb(hex);
  const ink = rgb(contrastOn(hex));
  const away = luminance(ink) > luminance(fill) ? rgb(BLACK) : rgb(WHITE);
  const step = (to: Rgb) => mix(fill, to, HOVER_STEP).map(Math.round) as Rgb;
  const reads = (c: Rgb) => ratio(ink, c) >= MIN_TEXT_CONTRAST;
  const shows = (c: Rgb) => ratio(fill, c) >= MIN_HOVER_STEP;
  const hover = (text: string) => {
    if (reads(step(rgb(text))) && shows(step(rgb(text)))) return undefined;
    const steps = [step(away), step(ink)].filter(reads);
    return hexOf(steps.find(shows) ?? steps[0] ?? step(away));
  };
  return { light: hover(stoneOf(hex, ...STONE.lightText)), dark: hover(stoneOf(hex, ...STONE.darkText)) };
}

/**
 * --hover-raised in index.css: its OKLab lightness on each theme and the share
 * of the accent's chroma it takes.
 */
export const HOVER_RAISED = { light: 0.86, dark: 0.41, oled: 0.405, chroma: 0.22 } as const;

/** --surface-overlay in index.css: the OKLab lightness of a menu's ground on each theme. */
export const OVERLAY = { light: 1, dark: 0.275, oled: 0.28 } as const;

/**
 * accentRaised is the accent as a fill that lights on a ground close to its
 * own: a quiet button's on --hover-raised, as a list row's action does on the
 * lit row, and a menu row's on the menu's ground. An accent within
 * MIN_HOVER_STEP of one of them moves in OKLab the way the theme goes, deeper
 * on light and lighter on dark, to the nearest lightness that clears every
 * ground. Undefined means the accent itself clears the step.
 */
export function accentRaised(hex: string): { light: string | undefined; dark: string | undefined } {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const [l, a, b] = oklabOf(hex);
  const raised = (lightness: number) => srgbOf([lightness, a * HOVER_RAISED.chroma, b * HOVER_RAISED.chroma]);
  const grey = (lightness: number) => srgbOf([lightness, 0, 0]);
  const step = (grounds: string[], to: (lightness: number) => string, end: number) => {
    const clears = (lightness: number) => grounds.every((g) => contrastRatio(to(lightness), g) >= MIN_HOVER_STEP);
    if (clears(l)) return undefined;
    // Scanned before it is halved, since past a near ground lies another that
    // would fail again, and halving across both lands beyond the second.
    const by = Math.sign(end - l) * 0.02;
    let near = l;
    let far = near + by;
    while (Math.sign(end - far) === Math.sign(by) && !clears(far)) {
      near = far;
      far += by;
    }
    if (Math.sign(end - far) !== Math.sign(by)) far = end;
    for (let i = 0; i < 12; i++) {
      const mid = (near + far) / 2;
      if (clears(mid)) far = mid;
      else near = mid;
    }
    return to(far);
  };
  return {
    light: step([raised(HOVER_RAISED.light), grey(OVERLAY.light)], (lightness) => darkenTo(hex, lightness), 0),
    dark: step([raised(HOVER_RAISED.dark), raised(HOVER_RAISED.oled), grey(OVERLAY.dark), grey(OVERLAY.oled)], (lightness) => lightenTo(hex, lightness), 1),
  };
}

/** raisedCss is accentRaised as one light-dark() value, for a rainbow position's --rb-raised-N. */
export function raisedCss(hex: string): string {
  const { light, dark } = accentRaised(hex);
  return light || dark ? `light-dark(${light ?? hex}, ${dark ?? hex})` : hex;
}
