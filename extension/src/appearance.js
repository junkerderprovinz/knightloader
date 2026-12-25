// The user's appearance settings, applied as GlimStone does everywhere: an
// attribute or a custom property on <html>, so nothing below needs to know
// which setting produced a value.
//
// Ported from glimstone's packages/core/src/appearance.ts with the types
// stripped. The values are copied verbatim so every app of the family looks
// the same.

/**
 * The GlimStone release these ports follow, packages/core/src/version.ts's
 * number. It lives beside the copies it describes so the Version card cannot
 * claim a release the files are not from. Bump it in the change that lifts the
 * ports.
 */
const GLIMSTONE_VERSION = '5.3.6';

const GLIMSTONE_REPO = 'https://github.com/junkerderprovinz/glimstone';

/** The shapes the picker shows. `leaf` is a real shape (see
 *  `data-shape="leaf"` in glimstone.css) that no picker offers; leafTap
 *  reveals it. */
const SHAPES = ['round', 'soft', 'square'];

/** The shapes a stored value may hold. Validate against this and populate the
 *  picker from SHAPES, or a found leaf forgets itself on reload. */
const SHAPES_STORED = [...SHAPES, 'leaf'];

/** Only reaches somebody with no stored shape; a stored choice stays. */
const DEFAULT_SHAPE = 'soft';

/** How many taps on `square`, once it is chosen, reveal the leaf. */
const LEAF_TAPS = 5;

/**
 * leafTap counts the gesture that reveals the leaf: with the shape at
 * `square`, tap `square` five more times. Tapping another shape resets the
 * count. The caller keeps the count and whether the leaf was found in the
 * page's state, never in storage.
 *
 * Returns the shape to switch to, or undefined when the tap was not the fifth.
 */
function leafTap(state, tapped, current) {
  if (tapped !== 'square' || current !== 'square') {
    state.taps = 0;
    return undefined;
  }
  state.taps += 1;
  if (state.taps < LEAF_TAPS) return undefined;
  state.taps = 0;
  return 'leaf';
}

/** How light falls on the stone, the levels the picker shows. `stone` is glow
 *  with a grain over the page (see `data-light="stone"` in glimstone.css),
 *  which no picker offers; stoneTap reveals it. */
const LIGHT_LEVELS = ['off', 'edge', 'glow'];

/** The levels a stored value may hold, so a found stone survives a reload. */
const LIGHT_STORED = [...LIGHT_LEVELS, 'stone'];

const DEFAULT_LIGHT = 'edge';

/** How many taps on `glow`, once it is chosen, reveal the stone. */
const STONE_TAPS = 5;

/**
 * stoneTap counts the gesture that reveals the stone, the leaf's gesture on the
 * light picker: with the light at `glow`, tap `glow` five more times. The
 * caller keeps the count in the page's state, never in storage.
 *
 * Returns the level to switch to, or undefined when the tap was not the fifth.
 */
function stoneTap(state, tapped, current) {
  if (tapped !== 'glow' || current !== 'glow') {
    state.taps = 0;
    return undefined;
  }
  state.taps += 1;
  if (state.taps < STONE_TAPS) return undefined;
  state.taps = 0;
  return 'stone';
}

/** Every glyph drawn filled, the default, or as a line drawing. */
const GLYPH_STYLES = ['filled', 'line'];

const DEFAULT_GLYPHS = 'filled';

/** Whether a card is drawn as a surface of its own (`cards`) or lies flat on
 *  the ground with only its notch (`flat`). */
const LAYOUTS = ['cards', 'flat'];

const DEFAULT_LAYOUT = 'cards';

/** The accent every app of the family starts with. */
const DEFAULT_ACCENT = '#FCC419';

const ACCENTS = [
  { name: 'Sunflower', hex: '#FCC419' },
  { name: 'Blue', hex: '#1D99F3' },
  { name: 'Green', hex: '#6FDC8C' },
  { name: 'Red', hex: '#FF8389' },
  { name: 'Purple', hex: '#BE95FF' },
  { name: 'Orange', hex: '#FF832B' },
  { name: 'Teal', hex: '#3DDBD9' },
  { name: 'Magenta', hex: '#FF7EB6' },
];

function validHex(hex) {
  return typeof hex === 'string' && /^#[0-9a-fA-F]{6}$/.test(hex);
}

function parseHex(hex) {
  const n = parseInt(hex.slice(1), 16);
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

// The accent row and the ground tone row, glimstone's accentChoice.ts,
// toneChoice.ts and hueChoice.ts with the types stripped. A preset is an
// example that nobody paints over, so a colour of one's own sits on a swatch
// of its own after them.

/** presetPlace is a colour's place among the presets, or -1. */
function presetPlace(hex) {
  if (!validHex(hex)) return -1;
  return ACCENTS.findIndex((a) => a.hex.toLowerCase() === hex.toLowerCase());
}

/** ownColour is a colour of one's own, lower-cased, or undefined for a preset, the system word or none. */
function ownColour(value) {
  return validHex(value) && presetPlace(value) < 0 ? value.toLowerCase() : undefined;
}

/** accentChoices is the row: the system word where the browser gives a colour, then the presets. */
function accentChoices(system) {
  return [...(system ? [SYSTEM_ACCENT] : []), ...ACCENTS.map((a) => a.hex)];
}

/**
 * accentChecked is the place in accentChoices(system) of the accent in force,
 * or -1 for one of one's own. An untouched accent is Sunflower, and so is the
 * system word in a browser that gives no colour, since that is what it paints.
 */
function accentChecked(value, system) {
  if (value === SYSTEM_ACCENT) return 0;
  const at = presetPlace(value || DEFAULT_ACCENT);
  return at < 0 ? -1 : at + (system ? 1 : 0);
}

/** toneChoices is the row: the empty string, which follows the accent, then the presets. */
function toneChoices() {
  return ['', ...ACCENTS.map((a) => a.hex)];
}

/** toneChecked is the place in toneChoices() of the tone in force, or -1 for one of one's own. */
function toneChecked(value) {
  if (!value) return 0;
  const at = presetPlace(value);
  return at < 0 ? -1 : at + 1;
}

/** hueChoiceStep is the place an arrow key moves to from `at`, round the row, left and right in reading order. */
function hueChoiceStep(key, at, count, rtl) {
  const by = { ArrowRight: rtl ? -1 : 1, ArrowLeft: rtl ? 1 : -1, ArrowDown: 1, ArrowUp: -1 }[key];
  return by === undefined ? undefined : (at + by + count) % count;
}

/**
 * How far the stone leans toward the ground tone: neutral leaves it grey, soft
 * is the usual lean and strong triples it. The words go into data-tone and
 * storage.
 */
const TONE_STRENGTHS = ['neutral', 'soft', 'strong'];

const DEFAULT_TONE_STRENGTH = 'soft';

function applyToneStrength(strength) {
  document.documentElement.setAttribute('data-tone', TONE_STRENGTHS.includes(strength) ? strength : DEFAULT_TONE_STRENGTH);
}

/** applyTone gives the stone a hue of its own; anything but a hex colour leaves it following the accent. */
function applyTone(tone) {
  const style = document.documentElement.style;
  if (validHex(tone)) style.setProperty('--tone', tone);
  else style.removeProperty('--tone');
}

// The contrast arithmetic of WCAG 2 and the inks the colour engine computes
// with it, glimstone's packages/core/src/contrast.ts with the types stripped.
// Every ink reaches 4.5:1, whatever colour somebody picked or the system gave.
// The helpers carry an ink prefix because every script of a page shares one
// global scope.

/** The ratio body text needs, and the floor of every ink computed here. */
const MIN_TEXT_CONTRAST = 4.5;

function inkRgb(hex) {
  const { r, g, b } = parseHex(hex);
  return [r, g, b];
}

function inkHex(c) {
  return '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('').toUpperCase();
}

/** `amount` of `to` in `from`, the way color-mix() in srgb mixes. */
function inkMix(from, to, amount) {
  return [0, 1, 2].map((i) => from[i] + (to[i] - from[i]) * amount);
}

// Relative luminance. The channels are linearised first, since raw sRGB
// overstates blue and understates green.
function inkLuminance(c) {
  const lin = (v) => {
    const s = v / 255;
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2]);
}

function inkRatio(a, b) {
  const x = inkLuminance(a);
  const y = inkLuminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** contrastRatio is the WCAG ratio of two `#rrggbb` colours, from 1 to 21. */
function contrastRatio(a, b) {
  return inkRatio(inkRgb(a), inkRgb(b));
}

/**
 * inkPushed moves `from` toward `to` just far enough to reach the minimum
 * against `ground`. The ratio only grows on the way, so halving finds the
 * least amount that does it.
 */
function inkPushed(from, to, ground) {
  const reaches = (t) => inkRatio(inkMix(from, to, t).map(Math.round), ground) >= MIN_TEXT_CONTRAST;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 16; i++) {
    const mid = (lo + hi) / 2;
    if (reaches(mid)) hi = mid;
    else lo = mid;
  }
  return inkHex(inkMix(from, to, hi));
}

/**
 * contrastOn is the ink on a fill: white or Carbon's near-black, whichever
 * reads better, and on the mid-tones where neither reaches 4.5:1 the
 * near-black goes on toward black until it does.
 */
function contrastOn(hex) {
  if (!validHex(hex)) return '#FFFFFF';
  const fill = inkRgb(hex);
  const onWhite = inkRatio(fill, [255, 255, 255]);
  const onDark = inkRatio(fill, inkRgb('#161616'));
  if (onWhite > onDark && onWhite >= MIN_TEXT_CONTRAST) return '#FFFFFF';
  if (onDark >= MIN_TEXT_CONTRAST) return '#161616';
  return inkPushed(inkRgb('#161616'), [0, 0, 0], fill);
}

/**
 * The lightness steps of the accent as ink, glimstone.css's --ink-l-light and
 * --ink-l-dark: on the light theme the ink sits at this OKLab lightness or
 * below, on the dark ones at this one or above.
 */
const INK_LIGHTNESS = { light: 0.5, dark: 0.74 };

const inkLinear = (v) => {
  const s = v / 255;
  return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
};
const inkGamma = (v) => (v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055);

// OKLab's lightness follows what the eye sees, so one step gives every hue
// nearly the same contrast.
function inkOklab(hex) {
  const [r, g, b] = inkRgb(hex).map(inkLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

// Each channel is clipped into sRGB, as the browser does.
function inkSrgb([L, a, b]) {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const c = [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
  return inkHex(c.map((v) => Math.round(Math.min(1, Math.max(0, inkGamma(v))) * 255)));
}

/**
 * The stone steps of glimstone.css the inks are measured on, as the lightness,
 * the share of the accent's chroma and its cap: each ramp's card, where accent
 * text mostly sits, and each ramp's text, which a filled control's hover moves
 * toward. OLED's darker card only adds to the dark figure.
 */
const STONE = {
  lightCard: [0.997, 0.01, 0.002],
  darkCard: [0.235, 0.07, 0.011],
  lightText: [0.2, 0.05, 0.009],
  darkText: [0.95, 0.03, 0.005],
};

/** stoneOf is the stone step at `lightness` tinted toward `hex`'s hue, as glimstone.css builds it. */
function stoneOf(hex, lightness, share, cap) {
  const [, a, b] = inkOklab(hex);
  const c = Math.hypot(a, b);
  const k = c === 0 ? 0 : Math.min(c * share, cap) / c;
  return inkSrgb([lightness, a * k, b * k]);
}

/** darkenTo is `hex` moved toward black in OKLab until its lightness is at most `lightness`. */
function darkenTo(hex, lightness) {
  const [l, a, b] = inkOklab(hex);
  if (l <= lightness) return hex.toUpperCase();
  const k = lightness / l;
  return inkSrgb([lightness, a * k, b * k]);
}

/** lightenTo is `hex` moved toward white in OKLab until its lightness is at least `lightness`. */
function lightenTo(hex, lightness) {
  const [l, a, b] = inkOklab(hex);
  if (l >= lightness) return hex.toUpperCase();
  const k = (1 - lightness) / (1 - l);
  return inkSrgb([lightness, a * k, b * k]);
}

/**
 * inkCss is the CSS that moves `colour` onto each theme's step the way
 * darkenTo and lightenTo do, for an ink the stylesheet derives from a colour it
 * only knows at run time, such as a rainbow position.
 */
function inkCss(colour) {
  return rampCss(colour, 'var(--ink-l-light)');
}

/** glyphCss is the same for a glyph, which stays clean on the light theme. */
function glyphCss(colour) {
  return rampCss(colour, 'var(--glyph-l-light)');
}

function rampCss(colour, down) {
  const up = 'var(--ink-l-dark)';
  const light = `oklab(from ${colour} min(l, ${down}) calc(a * min(1, ${down} / l)) calc(b * min(1, ${down} / l)))`;
  const dark = `oklab(from ${colour} max(l, ${up}) calc(a * min(1, (1 - ${up}) / (1 - l))) calc(b * min(1, (1 - ${up}) / (1 - l))))`;
  return `light-dark(${light}, ${dark})`;
}

/**
 * accentInks is the accent as text on each ramp where glimstone.css's own step
 * falls short of 4.5:1 on that ramp's stone card or on the accent's own wash
 * there, and undefined where it holds, which it does for every preset.
 */
function accentInks(hex) {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const accent = inkRgb(hex);
  const light = inkRgb(darkenTo(hex, INK_LIGHTNESS.light));
  const dark = inkRgb(lightenTo(hex, INK_LIGHTNESS.dark));
  const lightCard = inkRgb(stoneOf(hex, ...STONE.lightCard));
  const darkCard = inkRgb(stoneOf(hex, ...STONE.darkCard));
  // The wash darkens the light card and lightens the dark one, so it is the
  // tighter ground on either ramp.
  const lightWash = inkMix(lightCard, accent, 0.14).map(Math.round);
  const darkWash = inkMix(darkCard, accent, 0.14).map(Math.round);
  const reads = (ink, card, wash) => Math.min(inkRatio(ink, card), inkRatio(ink, wash)) >= MIN_TEXT_CONTRAST;
  return {
    light: reads(light, lightCard, lightWash) ? undefined : inkPushed(light, [0, 0, 0], lightWash),
    dark: reads(dark, darkCard, darkWash) ? undefined : inkPushed(dark, [255, 255, 255], darkWash),
  };
}

/** The least contrast between a control's resting fill and its hovered one, so a hover always shows. */
const MIN_HOVER_STEP = 1.08;

/**
 * accentHovers is the hover of an accent fill on each ramp where
 * glimstone.css's step toward the text colour would take the fill's ink under
 * 4.5:1, as on a mid-tone grey, or barely move the fill, as a light accent on
 * the dark ramp. The hover then takes the same step away from the ink, or
 * toward it where that moves the fill too little. Undefined means the
 * stylesheet's step holds.
 */
function accentHovers(hex) {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const fill = inkRgb(hex);
  const ink = inkRgb(contrastOn(hex));
  const away = inkLuminance(ink) > inkLuminance(fill) ? [0, 0, 0] : [255, 255, 255];
  const step = (to) => inkMix(fill, to, 0.15).map(Math.round);
  const reads = (c) => inkRatio(ink, c) >= MIN_TEXT_CONTRAST;
  const shows = (c) => inkRatio(fill, c) >= MIN_HOVER_STEP;
  const hover = (text) => {
    const toward = step(inkRgb(text));
    if (reads(toward) && shows(toward)) return undefined;
    const steps = [step(away), step(ink)].filter(reads);
    return inkHex(steps.find(shows) ?? steps[0] ?? step(away));
  };
  return { light: hover(stoneOf(hex, ...STONE.lightText)), dark: hover(stoneOf(hex, ...STONE.darkText)) };
}

/**
 * --hover-raised in glimstone.css, as its OKLab lightness on each ramp and the
 * share of the accent's chroma it takes, and --surface-overlay, a menu's
 * ground, as its lightness.
 */
const HOVER_RAISED = { light: 0.86, dark: 0.41, oled: 0.405, chroma: 0.22 };
const OVERLAY = { light: 1, dark: 0.275, oled: 0.28 };

/**
 * accentRaised is the accent as a fill that lights on a ground close to its
 * own, a menu row's on the menu's ground among them. An accent within
 * MIN_HOVER_STEP of one moves in OKLab the way the ramp goes, deeper on light
 * and lighter on dark, to the nearest lightness that clears every ground.
 * Undefined means the accent itself clears the step.
 */
function accentRaised(hex) {
  if (!validHex(hex)) return { light: undefined, dark: undefined };
  const [l, a, b] = inkOklab(hex);
  const raised = (lightness) => inkSrgb([lightness, a * HOVER_RAISED.chroma, b * HOVER_RAISED.chroma]);
  const grey = (lightness) => inkSrgb([lightness, 0, 0]);
  const step = (grounds, to, end) => {
    const clears = (lightness) => grounds.every((g) => contrastRatio(to(lightness), g) >= MIN_HOVER_STEP);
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

/**
 * The accent setting that takes its colour from the system (GlimStone's rule
 * 44), stored as this word and never as the colour.
 */
const SYSTEM_ACCENT = 'system';

/**
 * browserAccentWorks says whether CSS AccentColor carries the system's colour
 * here. Firefox and Safari resolve it to the system's colour. Chromium
 * resolves it to a fixed colour of its own, so Chrome, Edge, Opera and every
 * other Chromium browser count as no source. Firefox with
 * resistFingerprinting answers with a fixed colour too, which nothing on the
 * page can tell.
 */
function browserAccentWorks() {
  if (typeof CSS === 'undefined' || !CSS.supports('color', 'AccentColor')) return false;
  return !/Chrom(e|ium)\//.test(navigator.userAgent);
}

/** browserAccent is the system's accent as the browser reports it, or undefined where it is no source. */
function browserAccent() {
  if (!browserAccentWorks()) return undefined;
  const probe = document.createElement('span');
  probe.style.color = 'AccentColor';
  probe.style.display = 'none';
  document.documentElement.append(probe);
  const colour = getComputedStyle(probe).color;
  probe.remove();
  return cssColourToHex(colour);
}

/** cssColourToHex turns a computed rgb() or rgba() colour into #RRGGBB, and anything else into undefined. */
function cssColourToHex(colour) {
  const m = colour.match(/^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)/);
  if (!m) return undefined;
  return '#' + m.slice(1, 4).map((v) => Number(v).toString(16).padStart(2, '0')).join('').toUpperCase();
}

/** The picker's themes, in the web UI's order. `system` follows the device. */
const THEMES = ['dark', 'light', 'system'];

/**
 * applyTheme puts a chosen theme on <html> as data-theme. `system` removes the
 * attribute, and glimstone.css then reads prefers-color-scheme, so the page
 * changes with the device while it is open, as the web UI does (lib/theme.ts).
 */
function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === 'light' || theme === 'dark') root.setAttribute('data-theme', theme);
  else root.removeAttribute('data-theme');
}

/**
 * applyOled puts data-oled on <html>, which glimstone.css applies only while
 * dark shows (GlimStone's rule 43), so it stays on through light. It belongs
 * to the screen, so it is stored in this browser and never taken from an
 * instance.
 */
function applyOled(on) {
  if (on) document.documentElement.setAttribute('data-oled', '');
  else document.documentElement.removeAttribute('data-oled');
}

/** darkShowing says whether dark shows for a theme, chosen or from the device. */
function darkShowing(theme) {
  if (theme === 'dark') return true;
  if (theme === 'light') return false;
  return !matchMedia('(prefers-color-scheme: light)').matches;
}

function applyShape(shape) {
  document.documentElement.setAttribute('data-shape', SHAPES_STORED.includes(shape) ? shape : DEFAULT_SHAPE);
}

function applyLight(light) {
  document.documentElement.setAttribute('data-light', LIGHT_STORED.includes(light) ? light : DEFAULT_LIGHT);
}

function applyGlyphs(style) {
  document.documentElement.setAttribute('data-glyphs', GLYPH_STYLES.includes(style) ? style : DEFAULT_GLYPHS);
}

function applyLayout(layout) {
  document.documentElement.setAttribute('data-layout', LAYOUTS.includes(layout) ? layout : DEFAULT_LAYOUT);
}

/** applySpeedUnit says whether fmtRate counts in bytes or bits. */
function applySpeedUnit(unit) {
  document.documentElement.setAttribute('data-speed-unit', unit === 'bits' ? 'bits' : 'bytes');
}

/**
 * applyAccent overrides the accent tokens with a colour or the system's, or
 * removes the override so the theme's own gold returns, as it does for the
 * system's colour in a browser that has none. Where glimstone.css's step would
 * leave the accent as text under 4.5:1, a theme's own ink is set as
 * --accent-ink-light or --accent-ink-dark, and the same goes for a hover the
 * ink would not read on (--accent-hover-light, -dark) and for a lit menu row
 * too close to the menu's ground (--accent-raised-light, -dark).
 */
function applyAccent(accent) {
  const hex = accent === SYSTEM_ACCENT ? browserAccent() : accent;
  const root = document.documentElement.style;
  const inks = accentInks(hex);
  for (const [theme, ink] of Object.entries(inks)) {
    if (ink) root.setProperty(`--accent-ink-${theme}`, ink);
    else root.removeProperty(`--accent-ink-${theme}`);
  }
  // The stylesheet's gold needs its hover worked out too, or it barely moves on
  // the dark ramp.
  for (const [theme, hover] of Object.entries(accentHovers(validHex(hex) ? hex : DEFAULT_ACCENT))) {
    if (hover) root.setProperty(`--accent-hover-${theme}`, hover);
    else root.removeProperty(`--accent-hover-${theme}`);
  }
  for (const [theme, raised] of Object.entries(accentRaised(validHex(hex) ? hex : DEFAULT_ACCENT))) {
    if (raised) root.setProperty(`--accent-raised-${theme}`, raised);
    else root.removeProperty(`--accent-raised-${theme}`);
  }
  if (!validHex(hex)) {
    root.removeProperty('--accent');
    root.removeProperty('--accent-contrast');
    root.removeProperty('--accent-soft');
    return;
  }
  const { r, g, b } = parseHex(hex);
  root.setProperty('--accent', hex);
  root.setProperty('--accent-contrast', contrastOn(hex));
  root.setProperty('--accent-soft', `rgba(${r}, ${g}, ${b}, 0.14)`);
}

/**
 * readAppearance returns the appearance stored in this extension, with the same
 * defaults as every app of the family.
 */
async function readAppearance() {
  const s = await chrome.storage.local.get([
    'theme', 'accent', 'shape',
    'tone', 'toneStrength',
    'rainbow', 'rainbowReactive', 'rainbowRotate', 'rainbowSeed', 'rainbowPalette',
    'rainbowDisco',
    'followInstance',
    'oled',
    'light', 'glyphs', 'layout',
  ]);

  const accent = validHex(s.accent) || s.accent === SYSTEM_ACCENT ? s.accent : '';

  return {
    // An install that never chose has always followed the device.
    theme: THEMES.includes(s.theme) ? s.theme : 'system',
    accent,
    // Empty while the stone follows the accent.
    tone: validHex(s.tone) ? s.tone : '',
    toneStrength: TONE_STRENGTHS.includes(s.toneStrength) ? s.toneStrength : DEFAULT_TONE_STRENGTH,
    shape: SHAPES_STORED.includes(s.shape) ? s.shape : DEFAULT_SHAPE,
    rainbow: {
      on: s.rainbow === true,
      reactive: s.rainbowReactive === true,
      rotate: s.rainbowRotate === true,
      seed: Number.isFinite(s.rainbowSeed) ? s.rainbowSeed : 0,
      palette: usablePalette(s.rainbowPalette),
    },
    // The instance knows nothing of it, so following the instance's look
    // leaves it alone.
    disco: s.rainbowDisco === true,
    // Whether the look, the theme included, comes from the default instance.
    followInstance: s.followInstance === true,
    oled: s.oled === true,
    light: LIGHT_STORED.includes(s.light) ? s.light : DEFAULT_LIGHT,
    glyphs: GLYPH_STYLES.includes(s.glyphs) ? s.glyphs : DEFAULT_GLYPHS,
    layout: LAYOUTS.includes(s.layout) ? s.layout : DEFAULT_LAYOUT,
    // Only an instance sets it, so speeds stay in bytes until one is followed.
    speedUnit: s.followInstance === true && s.speedUnit === 'bits' ? 'bits' : 'bytes',
  };
}

async function writeAppearance(next) {
  await chrome.storage.local.set(next);
}

/** applyAppearance puts the stored choices on <html>. Every page calls it
 *  before drawing anything, so nothing is painted twice. */
async function applyAppearance() {
  const a = await readAppearance();
  applyTheme(a.theme);
  applyOled(a.oled);
  applyShape(a.shape);
  applyLight(a.light);
  applyGlyphs(a.glyphs);
  applyLayout(a.layout);
  applySpeedUnit(a.speedUnit);
  applyToneStrength(a.toneStrength);
  applyTone(a.tone);
  applyAccent(a.accent);
  applyRainbow(a.rainbow);
  return a;
}

/**
 * adoptFromInstance takes the look from the default instance through the
 * relay's GET /api/appearance, which needs no host permission.
 *
 * The theme is the one last chosen in the instance's web interface. An
 * instance that names no theme, light, glyph style, layout or ground tone
 * keeps the local one. Returns false when there is no instance to ask, so the
 * caller can say so.
 */
async function adoptFromInstance() {
  const target = await readDefaultTarget();
  const res = await withGroup(async ({ siblings, call }) => {
    const pick = siblings.find((s) => s.instanceId === target) ?? siblings[0];
    if (!pick) return null;
    return call(pick.instanceId, 'GET', '/api/appearance');
  });
  if (!res || res.status < 200 || res.status >= 300) return false;
  let a;
  try {
    a = JSON.parse(res.body);
  } catch {
    return false;
  }
  await writeAppearance({
    ...(THEMES.includes(a.theme) ? { theme: a.theme } : {}),
    accent: validHex(a.accent) ? a.accent : '',
    shape: SHAPES_STORED.includes(a.shape) ? a.shape : DEFAULT_SHAPE,
    ...(LIGHT_STORED.includes(a.light) ? { light: a.light } : {}),
    ...(GLYPH_STYLES.includes(a.glyphs) ? { glyphs: a.glyphs } : {}),
    ...(LAYOUTS.includes(a.layout) ? { layout: a.layout } : {}),
    speedUnit: a.speedUnit === 'bits' ? 'bits' : 'bytes',
    ...(a.tone === '' || validHex(a.tone) ? { tone: a.tone } : {}),
    ...(TONE_STRENGTHS.includes(a.toneStrength) ? { toneStrength: a.toneStrength } : {}),
    rainbow: a.rainbow === true,
    rainbowReactive: a.rainbowReactive === true,
    rainbowRotate: a.rainbowRotate === true,
    rainbowSeed: Number.isFinite(a.rainbowSeed) ? a.rainbowSeed : 0,
    rainbowPalette: Array.isArray(a.rainbowPalette) ? a.rainbowPalette : null,
  });
  return true;
}

/**
 * refreshFollowedLook takes the default instance's look again while following
 * is on and puts it on the page. Pages paint the stored copy first and call
 * this after, so none waits on the relay; without it the copy stays as old as
 * the moment following was switched on. Returns whether the look was taken.
 */
async function refreshFollowedLook() {
  const { followInstance } = await chrome.storage.local.get('followInstance');
  if (followInstance !== true) return false;
  if (!(await adoptFromInstance().catch(() => false))) return false;
  const a = await readAppearance();
  applyTheme(a.theme);
  applyShape(a.shape);
  applyLight(a.light);
  applyGlyphs(a.glyphs);
  applyLayout(a.layout);
  applySpeedUnit(a.speedUnit);
  applyToneStrength(a.toneStrength);
  applyTone(a.tone);
  applyAccent(a.accent);
  applyRainbow(a.rainbow);
  return true;
}

/** The rainbow palette, copied from the reference like the accents. Sunflower
 *  is the default accent, so one position always matches the single accent. */
const RAINBOW = [
  '#FF8389', // red 30
  '#FF832B', // orange 40
  '#FCC419', // sunflower
  '#6FDC8C', // green 30
  '#3DDBD9', // teal 30
  '#1D99F3', // blue
  '#BE95FF', // purple 30
  '#FF7EB6', // magenta 30
];

const RAINBOW_OFF = { on: false, reactive: false, rotate: false, seed: 0, palette: RAINBOW };

let rainbowNow = RAINBOW_OFF;

/** A palette is taken only in full, since one bad entry would hide a row. */
function usablePalette(p) {
  if (!Array.isArray(p) || p.length !== RAINBOW.length) return RAINBOW;
  return p.every(validHex) ? p : RAINBOW;
}

/** The colour for one position, with the rotation applied. */
function rainbowAt(i) {
  const p = rainbowNow.palette;
  const off = rainbowNow.rotate ? rainbowNow.seed : 0;
  const n = ((Math.trunc(i) % p.length) + p.length) % p.length;
  return p[(n + off) % p.length];
}

/**
 * hueVars are the custom properties an element at palette position `i` sets
 * on itself. The `.glim-hue` rules in glimstone.css decide whether the hue
 * shows at rest or on hover. They point at the root's `--rb-*` properties
 * rather than holding a colour, so a palette change or disco's walk lands on
 * the root alone and no element has to be touched again. The class needs these
 * properties, or the accent resolves to nothing.
 */
function hueVars(i) {
  const n = ((Math.trunc(i) % RAINBOW.length) + RAINBOW.length) % RAINBOW.length;
  const hue = `var(--rb-${n})`;
  return {
    '--item-hue': hue,
    '--item-hue-ink': `var(--rb-ink-${n})`,
    '--item-hue-soft': `color-mix(in srgb, ${hue} 22%, transparent)`,
    '--item-hue-wash': `color-mix(in srgb, ${hue} 16%, transparent)`,
    '--item-hue-badge': `color-mix(in srgb, ${hue} 50%, transparent)`,
    '--item-hue-glyph': glyphCss(hue),
    // The hue on the accent's ink steps, so a gold ring never sits around a
    // teal tab.
    '--item-hue-ring': inkCss(hue),
  };
}

/** setHue puts a palette position on one element, class and properties
 *  together. */
function setHue(el, i) {
  el.classList.add('glim-hue');
  for (const [k, v] of Object.entries(hueVars(i))) el.style.setProperty(k, v);
}

/**
 * setHues gives a set of blocks their positions in order, such as the cards of
 * the options page. Positions go on the container because
 * `[data-rainbow] .glim-hue` rebinds --accent for the whole subtree, so badges,
 * switches, buttons and focus rings inside follow.
 */
function setHues(elements) {
  elements.filter(Boolean).forEach((el, i) => setHue(el, i));
}

/** The buttons that carry rule 40's tint (glimstone.css). */
const TINTED_BUTTONS = '.glim-btn-neutral, .glim-btn-subtle, .glim-btn-bare';

/**
 * takePageHue gives a button the palette position of its place among the
 * page's buttons, so under rainbow two buttons side by side light up in
 * different colours (GlimStone's rule 40). It is read when the pointer or the
 * keyboard reaches the button, since the order changes with the page.
 */
function takePageHue(el) {
  if (!rainbowNow.on) {
    el.style.removeProperty('--btn-tint');
    return;
  }
  const i = Array.prototype.indexOf.call(document.querySelectorAll(TINTED_BUTTONS), el);
  const n = ((i % RAINBOW.length) + RAINBOW.length) % RAINBOW.length;
  el.style.setProperty('--btn-tint', glyphCss(`var(--rb-${n})`));
}

/**
 * listenForPageHue hands every tinted button its place's colour as the pointer
 * or the keyboard reaches it. It listens on the document, so the windows and
 * the cards drawn later are covered too. A button with a palette position of
 * its own keeps that one.
 */
function listenForPageHue() {
  const reached = (target, from) => {
    if (!(target instanceof Element)) return;
    const el = target.closest(TINTED_BUTTONS);
    if (!el || el.matches('.glim-hue')) return;
    // pointerover fires again for every child the pointer crosses inside it.
    if (from instanceof Node && el.contains(from)) return;
    takePageHue(el);
  };
  document.addEventListener('pointerover', (e) => reached(e.target, e.relatedTarget));
  document.addEventListener('focusin', (e) => reached(e.target, null));
}

/** applyRainbow stores the state and writes the palette, with the ink for each
 *  colour, onto the root. Disco lives in disco.js. */
function applyRainbow(next) {
  const merged = { ...RAINBOW_OFF, ...next };
  merged.palette = usablePalette(merged.palette);
  merged.seed = Number.isFinite(merged.seed) ? Math.abs(Math.trunc(merged.seed)) % RAINBOW.length : 0;
  rainbowNow = merged;

  const root = document.documentElement;
  for (let i = 0; i < RAINBOW.length; i++) {
    root.style.setProperty(`--rb-${i}`, rainbowAt(i));
    root.style.setProperty(`--rb-ink-${i}`, contrastOn(rainbowAt(i)));
  }
  const mode = !merged.on ? 'off' : merged.reactive ? 'reactive' : 'on';
  if (mode === 'off') root.removeAttribute('data-rainbow');
  else root.setAttribute('data-rainbow', mode);
}
