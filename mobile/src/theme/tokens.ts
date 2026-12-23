import { I18nManager, type TextStyle } from 'react-native';
import { GLYPH_LIGHTNESS, INK_LIGHTNESS, accentInks, darkenTo, lightenTo, stoneOf, validHex } from './contrast';
import type { Shape, ToneStrength } from './appearance';
import { FLAT_SURFACE2, FLOATING_QUIET, HOVER_CHROMA, RAMPS, TONE_FACTORS, WINDOW_SURFACE, type Look, type Step } from './stone';

// GlimStone's palette, as this app's tokens.
//
// The values are copied from the shared reference
// (github.com/junkerderprovinz/glimstone, packages/core/tokens.css) rather than
// re-picked by eye, so "Sunflower" is the same yellow in every app on the
// language. The token names are the contract; these are the values behind them.
//
// React Native has no custom properties and no cascade, so the mechanism
// differs although the values do not: where the web sets `--stone-ground` on
// :root and lets every component read it, this exposes one resolved object
// through a context (see AppearanceContext). A component asks for a token by
// name and never learns which theme, accent or rainbow position produced it.

export interface Palette {
  bg: string;
  sidebar: string;
  surface: string;
  surface2: string;
  surface3: string;
  /** What a quiet button and an icon badge rest on: surface2, one step up on
   *  a toast on the dark ramps. */
  quiet: string;
  hover: string;
  /** Hover for something already filled with surface3, such as the neutral
   *  button or a raised segment: one step further from the surface. */
  hoverRaised: string;
  /** The track of a switch that is off, at 3:1 against the card and the knob. */
  toggleOff: string;
  /** The switch's knob while off. On, it takes the fill's ink. */
  toggleKnob: string;
  /** The surface a menu, a list, a sheet or a toast floats on, one step off
   *  the card it opens over, so it needs no frame. */
  overlay: string;
  border: string;

  text: string;
  textSub: string;
  textMuted: string;
  /** A field's placeholder: muted text falls under 4.5:1 on a field, so it
   *  takes the sub step, the dimmest that reads on every field fill. */
  fieldPlaceholder: string;
  /** A field at rest, a translucent wash that reads on any ground. */
  field: string;
  /** A field while it has focus: its brightest step on dark, a wash of the
   *  accent on light, where white would vanish on a white card. */
  fieldFocus: string;
  /** The faint line under a field's top edge that sinks it into its ground. */
  fieldSink: string;
  /** The quiet wash a tile rests on. */
  tileRest: string;
  /** A disabled control's faint wash, and its words at 38% of the text colour. */
  disabledWash: string;
  disabledText: string;

  /**
   * The five state families: `text` is the word, `bg` the ground it sits on,
   * `solid` the mark, and for the three a button can wear, `wash` that
   * button's fill under the family's own text.
   */
  statusOkText: string;
  statusOkBg: string;
  statusOkSolid: string;
  statusOkWash: string;
  statusFailText: string;
  statusFailBg: string;
  statusFailSolid: string;
  statusFailWash: string;
  statusWarnText: string;
  statusWarnBg: string;
  statusWarnSolid: string;
  statusWarnWash: string;
  /** The quiet end of the warn family, for a notice that explains rather than
   *  warns: the ground of UnavailableNotice. */
  statusWarnBgSoft: string;
  /** The opaque warn ground a small chip wears, where the plain one is for panels. */
  statusWarnBgStrong: string;
  statusInfoText: string;
  statusInfoBg: string;
  statusInfoSolid: string;
  statusNeutralText: string;
  statusNeutralBg: string;
  statusNeutralSolid: string;

  /** The ground behind a floating window. A phone has no backdrop blur, so this
   *  carries the whole separation. */
  scrim: string;

  /**
   * Brand marks at rest, on a neutral button (GlimStone's `--brand-*`). A mark
   * stands beside its brand's name, so it keeps the brand's own colour as long
   * as it can be told from surface2. Coffee's yellow takes a step toward gold
   * on light and the dark brands are lightened for dark. The true colour is the
   * pressed fill, in BRAND below.
   */
  brandCoffee: string;
  brandBitcoin: string;
  brandPaypal: string;
  brandGithub: string;
  brandDiscord: string;
  brandWindows: string;
  brandDocker: string;
  brandTruenas: string;

    /** The ring round a lit brand tile on OLED's black, worn only by a
   *  near-black tile such as GitHub's, which would vanish into the card. A
   *  coloured tile stands off the black by its own colour. */
  tileEdge?: string;
}

type Scheme = 'dark' | 'light';

/** `color-mix(in srgb, hex share, transparent)` as rgba, since React Native has no color-mix. */
function share(hex: string, alpha: number): string {
  const n = parseInt(hex.slice(1), 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
}

// The state hues are tokens.css's OKLCH values in hex. The grounds and washes
// are the shares it mixes from each solid: a ground of 8 to 14%, a button 17%.
const OK = { dark: '#78d694', light: '#1a763f' };
const FAIL = { dark: '#f68482', light: '#be2e31' };
const WARN = { dark: '#fb9d59', light: '#b2580b' };

type Fixed = Omit<Palette, keyof ReturnType<typeof stoneSteps> | 'fieldFocus' | 'disabledText' | 'tileEdge'>;

const FIXED: Record<Scheme, Fixed> = {
  dark: {
    field: 'rgba(255, 255, 255, 0.075)',
    fieldSink: 'inset 0 1px 0 rgba(0, 0, 0, 0.28)',
    tileRest: 'rgba(255, 255, 255, 0.055)',
    disabledWash: 'rgba(255, 255, 255, 0.06)',

    statusOkText: OK.dark,
    statusOkBg: share(OK.dark, 0.13),
    statusOkSolid: OK.dark,
    statusOkWash: share(OK.dark, 0.17),
    statusFailText: '#fb9795',
    statusFailBg: share(FAIL.dark, 0.14),
    statusFailSolid: FAIL.dark,
    statusFailWash: share(FAIL.dark, 0.17),
    statusWarnText: '#ffa15c',
    statusWarnBg: share(WARN.dark, 0.12),
    statusWarnSolid: WARN.dark,
    statusWarnWash: share(WARN.dark, 0.17),
    statusWarnBgSoft: share(WARN.dark, 0.06),
    statusWarnBgStrong: '#36231a',
    statusInfoText: '#FCC419',
    statusInfoBg: 'rgba(252, 196, 25, 0.13)',
    statusInfoSolid: '#FCC419',
    statusNeutralText: '#a8a8a8',
    statusNeutralBg: 'rgba(255, 255, 255, 0.05)',
    statusNeutralSolid: '#8d8d8d',

    scrim: 'rgba(0, 0, 0, 0.5)',

    brandCoffee: '#ffdd00',
    brandBitcoin: '#f7931a',
    brandPaypal: '#4fb5f0',
    brandGithub: '#ffffff',
    brandDiscord: '#949cf7',
    brandWindows: '#2b88d8',
    brandDocker: '#2396ed',
    brandTruenas: '#0095d5',
  },
  light: {
    field: 'rgba(0, 0, 0, 0.05)',
    fieldSink: 'inset 0 1px 0 rgba(0, 0, 0, 0.05)',
    tileRest: 'rgba(0, 0, 0, 0.045)',
    disabledWash: 'rgba(0, 0, 0, 0.05)',

    statusOkText: '#0a6231',
    statusOkBg: share(OK.light, 0.11),
    statusOkSolid: OK.light,
    statusOkWash: share(OK.light, 0.17),
    statusFailText: '#a21921',
    statusFailBg: share(FAIL.light, 0.08),
    statusFailSolid: FAIL.light,
    statusFailWash: share(FAIL.light, 0.17),
    statusWarnText: '#8a4000',
    statusWarnBg: share(WARN.light, 0.08),
    statusWarnSolid: WARN.light,
    statusWarnWash: share(WARN.light, 0.17),
    statusWarnBgSoft: share(WARN.light, 0.05),
    statusWarnBgStrong: '#fff2e8',
    statusInfoText: '#7c5e07',
    statusInfoBg: 'rgba(124, 94, 7, 0.08)',
    statusInfoSolid: '#A87D00',
    statusNeutralText: '#636363',
    statusNeutralBg: 'rgba(0, 0, 0, 0.045)',
    statusNeutralSolid: '#8d8d8d',

    scrim: 'rgba(0, 0, 0, 0.42)',

    brandCoffee: '#ffcc00',
    brandBitcoin: '#f7931a',
    brandPaypal: '#003087',
    brandGithub: '#181717',
    brandDiscord: '#5865f2',
    brandWindows: '#0078d4',
    brandDocker: '#1d63ed',
    brandTruenas: '#0095d5',
  },
};

/**
 * Where a palette is worn: on a card, inside a card without cards, which lies
 * on the ground, in a window, or on what floats over the page, such as a
 * toast.
 */
export type Ground = 'card' | 'flat' | 'window' | 'floating';

/** The stone a palette is painted on: the ground tone's hue, and how far it leans toward it. */
export interface Stone {
  tone: string;
  strength: ToneStrength;
}

/** The steps of one ramp for one accent, on the stone of `stone.tone`. */
function stoneSteps(look: Look, accent: string, ground: Ground, stone: Stone) {
  const ramp = RAMPS[look];
  const factor = TONE_FACTORS[stone.strength];
  const at = (step: Step | string) => (typeof step === 'string' ? step : stoneOf(stone.tone, ...step, factor));
  const flat = ground === 'flat';
  const surface2 = at(flat ? FLAT_SURFACE2[look] : ramp.surface2);
  return {
    bg: at(ramp.ground),
    sidebar: at(ramp.sidebar),
    // What matches its card, such as the gap round a chosen swatch, matches
    // the page once the card lies on it.
    surface: at(flat ? ramp.ground : ground === 'window' ? WINDOW_SURFACE[look] : ramp.surface),
    surface2,
    surface3: at(ramp.surface3),
    quiet: ground === 'floating' ? at(FLOATING_QUIET[look]) : surface2,
    hover: stoneOf(accent, ramp.hover, HOVER_CHROMA, Infinity),
    hoverRaised: at(ramp.hoverRaised),
    toggleOff: at(ramp.toggleOff),
    toggleKnob: at(ramp.toggleKnob),
    overlay: at(ramp.overlay),
    border: at(ramp.border),
    text: at(ramp.text),
    textSub: at(ramp.textSub),
    textMuted: at(ramp.textMuted),
    fieldPlaceholder: at(ramp.textSub),
  };
}

/**
 * paletteFor is the palette for `accent` on its stone, as the browser draws it
 * for the same accent and ground tone. The stone follows the accent unless
 * `stone` gives it a tone of its own. Inside a card without cards the card lies
 * on the ground, so its surface is the ground and surface2 takes the step that
 * stands off it. A window stands on WINDOW_SURFACE, and on what floats a quiet
 * button takes FLOATING_QUIET.
 */
export function paletteFor(look: Look, accent: string, ground: Ground = 'card', stone?: Stone): Palette {
  const scheme: Scheme = look === 'light' ? 'light' : 'dark';
  const steps = stoneSteps(look, accent, ground, stone ?? { tone: accent, strength: 'soft' });
  return {
    ...FIXED[scheme],
    ...steps,
    fieldFocus: scheme === 'light' ? share(accent, 0.14) : 'rgba(255, 255, 255, 0.13)',
    disabledText: share(steps.text, 0.38),
    ...(look === 'oled' ? { tileEdge: 'rgba(255, 255, 255, 0.2)' } : {}),
  };
}

export type Brand =
  | 'coffee'
  | 'bitcoin'
  | 'paypal'
  | 'github'
  | 'discord'
  | 'windows'
  | 'apple'
  | 'linux'
  | 'unraid'
  | 'truenas'
  | 'docker'
  | 'zip'
  | 'chrome'
  | 'edge'
  | 'brave'
  | 'opera'
  | 'vivaldi'
  | 'firefox'
  | 'parleyport'
  | 'docs';

/**
 * Each brand's true colour and the ink measured on it. The same in both themes,
 * because it is spent as a fill, the one ground the colour was drawn for.
 */
export const BRAND: Record<Brand, { fill: string; ink: string }> = {
  // Buy Me a Coffee's own near-black, the ink their button uses. 14.3:1.
  coffee: { fill: '#ffdd00', ink: '#0d0c22' },
  bitcoin: { fill: '#f7931a', ink: '#161616' },
  paypal: { fill: '#003087', ink: '#ffffff' },
  github: { fill: '#181717', ink: '#ffffff' },
  discord: { fill: '#5865f2', ink: '#ffffff' },
  // The Apps cards' platforms, in the web interface's tile colours.
  windows: { fill: '#0078d4', ink: '#ffffff' },
  apple: { fill: '#6e6e73', ink: '#ffffff' },
  linux: { fill: '#fcc624', ink: '#161616' },
  unraid: { fill: '#f15a2c', ink: '#ffffff' },
  docker: { fill: '#1d63ed', ink: '#ffffff' },
  // TrueNAS in the blue of its mark. 3.3:1.
  truenas: { fill: '#0095d5', ink: '#ffffff' },
  zip: { fill: '#4d5562', ink: '#ffffff' },
  chrome: { fill: '#188038', ink: '#ffffff' },
  edge: { fill: '#0078d7', ink: '#ffffff' },
  brave: { fill: '#fb542b', ink: '#ffffff' },
  opera: { fill: '#ff1b2d', ink: '#ffffff' },
  vivaldi: { fill: '#ef3939', ink: '#ffffff' },
  firefox: { fill: '#ff7139', ink: '#ffffff' },
  // ParleyPort's gold, which is KnightLoader's.
  parleyport: { fill: '#e6bc59', ink: '#161616' },
  // The README's documentation button.
  docs: { fill: '#ffdd00', ink: '#161616' },
};

/**
 * inkFor is a colour used as text: moved in OKLab onto the theme's lightness
 * step, down on a light ground and up on a dark one, keeping its hue.
 *
 * A colour on a fill needs no step, because the ink on top is computed (see
 * contrastOn). A colour used as ink does, since yellow text on white is
 * unreadable at 12px whichever yellow it is.
 *
 * The steps are GlimStone's --ink-l-light and --ink-l-dark, and this function
 * exists because React Native has no relative colours. Every preset clears
 * 4.5:1 with them on both grounds, so the app and its own web interface show
 * one blue for one setting. A picked or a system colour may not, and then
 * contrast.ts pushes it on just far enough, as the web does.
 */
export function inkFor(hex: string, dark = false): string {
  const pushed = accentInks(hex)[dark ? 'dark' : 'light'];
  if (pushed) return pushed;
  if (!validHex(hex)) return hex;
  return dark ? lightenTo(hex, INK_LIGHTNESS.dark) : darkenTo(hex, INK_LIGHTNESS.light);
}

/**
 * glyphFor is a colour used for a glyph: clean on the light theme, where the
 * ink turns gold to olive, and the ink on the dark ones.
 */
export function glyphFor(hex: string, dark = false): string {
  if (dark || !validHex(hex)) return inkFor(hex, dark);
  return darkenTo(hex, GLYPH_LIGHTNESS);
}

// The type scale, GlimStone's six sizes with one role each: a fixed reference
// table rather than an engine, since nobody sets their own type scale. `status`
// is the status line and on a phone also the screen's own header, which rule
// 30 lets stay; `title` an emphasised row title; `section` the title of a group
// inside a card; `subline` the text beside or under a name, a hint or a time;
// `meta` the notch, the info bubble, a meta line and a count, told apart by
// treatment rather than size.
export const TYPE = {
  status: 22,
  title: 16,
  section: 15,
  body: 14,
  subline: 13,
  meta: 12,
} as const;

/**
 * The tracking of each size, in em, from tokens.css. Plex runs a touch wide,
 * so the large sizes close up and the smallest opens a little to stay legible.
 * Text applies it to any size on the scale that sets no spacing of its own.
 */
export const TRACKING: Record<number, number> = {
  [TYPE.status]: -0.012,
  [TYPE.title]: -0.01,
  [TYPE.section]: -0.008,
  [TYPE.body]: -0.006,
  [TYPE.subline]: -0.003,
  [TYPE.meta]: 0.01,
};

/**
 * Digits that do not jitter while they count.
 *
 * The rule is wherever they change or stack, and a download list is both: a
 * byte count rewritten every second, in a row repeated down the page. With
 * proportional figures a "1" is narrower than a "7", so the footer shuffles
 * sideways on every refresh. `.glim-num` stops the same fidget on the other two
 * surfaces.
 *
 * A shared style rather than a literal at each call site, for the reason TYPE
 * is a table: the next place that counts something finds it written down.
 *
 * `tabular-nums` is a Latin-digit feature with no defined effect on the Eastern
 * Arabic-Indic or Devanagari digits some locales render, so a locale showing
 * its own digits needs a fixed-width box for the column instead.
 */
export const NUM: TextStyle = { fontVariant: ['tabular-nums'] };

/**
 * The two button heights, and there is no third.
 *
 * `BTN_H` is what an ordinary control measures and also the side of every
 * square icon badge, whose glyph draws to half of it: the reference states the
 * pairing as 16 in 32 and 20 in 40. `BTN_H_KEY` is the step up, for a control
 * somebody reaches for with a thumb rather than a pointer.
 *
 * Two, because two reads as a difference and three reads as a ladder somebody
 * has to pick a rung from, at which point every button becomes an argument.
 *
 * rem values from tokens.css at the usual 16px root, like RADII below.
 */
export const BTN_H = 32;
export const BTN_H_KEY = 40;

/** Radii for one shape. One set for everything, with no exception list and no
 *  further mechanism behind it: `card` for cards, windows and menus, `control`
 *  for fields, panels and tiles, `pill` for everything somebody presses,
 *  buttons, tabs, badges, selector segments and switches. */
export interface Radii {
  card: number;
  control: number;
  pill: number;
}

// rem values from tokens.css at the usual 16px root. The leaf rounds only two
// opposite corners, which cornersFor takes care of.
export const RADII: Record<Shape, Radii> = {
  round: { card: 24, control: 16, pill: 9999 },
  soft: { card: 12, control: 6, pill: 6 },
  square: { card: 0, control: 0, pill: 0 },
  leaf: { card: 20, control: 12, pill: 18 },
};

/** One radius as a style to spread, for a leaf with its two sharp corners. */
export interface Corner {
  borderRadius: number;
  borderTopLeftRadius?: number;
  borderTopRightRadius?: number;
  borderBottomLeftRadius?: number;
  borderBottomRightRadius?: number;
}

export type Corners = Record<keyof Radii, Corner>;

/**
 * cornersFor is a shape's radii as styles. The leaf's sharp corners are the top
 * right and the bottom left on screen, as in tokens.css, so it leans the same
 * way in every language. React Native swaps left and right in a right-to-left
 * layout, so there the other pair is named to land on the same two corners.
 */
export function cornersFor(shape: Shape): Corners {
  const r = RADII[shape];
  const mirrored = I18nManager.isRTL && I18nManager.doLeftAndRightSwapInRTL;
  const corner = (borderRadius: number): Corner => {
    if (shape !== 'leaf') return { borderRadius };
    return mirrored
      ? { borderRadius, borderTopLeftRadius: 0, borderBottomRightRadius: 0 }
      : { borderRadius, borderTopRightRadius: 0, borderBottomLeftRadius: 0 };
  };
  return { card: corner(r.card), control: corner(r.control), pill: corner(r.pill) };
}
