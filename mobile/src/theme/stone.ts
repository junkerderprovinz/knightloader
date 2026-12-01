// GlimStone's stone ramps as packages/core/tokens.css writes them, one per look
// the phone draws. Each step is an OKLCH lightness in the accent's hue with a
// share of its chroma and a cap, so a saturated accent warms or cools the stone
// and a grey one leaves it grey. tokens.paletteFor turns them into colours.
//
// Plain data, so check-contrast.mjs can run the ramps through contrast.ts in
// Node.

/** A stone step: the OKLab lightness, and the share of the accent's chroma with its cap. */
export type Step = readonly [lightness: number, share: number, cap: number];

const SHARE = [0.07, 0.011] as const;

export interface Ramp {
  ground: Step | string;
  sidebar: Step;
  surface: Step;
  surface2: Step;
  surface3: Step;
  hoverRaised: Step;
  border: Step;
  text: Step;
  textSub: Step;
  textMuted: Step;
  /** A switch that is off, at 3:1 against the card and against the knob. */
  toggleOff: Step;
  /** The knob, white on light, where it stands out, and dark stone on the dark ramps, where white would glare. */
  toggleKnob: Step | string;
  /** Whatever floats over a card: a menu, a list, a sheet or a window. */
  overlay: Step | string;
  /** The lightness the one hover takes, with HOVER_CHROMA of the accent's chroma. */
  hover: number;
}

export type Look = 'dark' | 'light' | 'oled';

export const RAMPS: Record<Look, Ramp> = {
  dark: {
    ground: [0.175, ...SHARE],
    sidebar: [0.215, ...SHARE],
    surface: [0.235, ...SHARE],
    surface2: [0.29, ...SHARE],
    surface3: [0.36, ...SHARE],
    hoverRaised: [0.44, ...SHARE],
    border: [0.3, ...SHARE],
    text: [0.95, 0.03, 0.005],
    textSub: [0.8, 0.05, 0.009],
    textMuted: [0.67, ...SHARE],
    toggleOff: [0.54, ...SHARE],
    toggleKnob: [0.2, ...SHARE],
    overlay: [0.275, ...SHARE],
    hover: 0.345,
  },
  light: {
    ground: [0.975, 0.03, 0.005],
    sidebar: [0.995, 0.015, 0.003],
    surface: [0.997, 0.01, 0.002],
    surface2: [0.955, 0.03, 0.005],
    surface3: [0.905, 0.035, 0.006],
    hoverRaised: [0.86, 0.05, 0.009],
    border: [0.905, 0.035, 0.006],
    text: [0.2, 0.05, 0.009],
    textSub: [0.43, ...SHARE],
    textMuted: [0.52, ...SHARE],
    toggleOff: [0.64, 0.05, 0.009],
    toggleKnob: '#ffffff',
    overlay: '#ffffff',
    hover: 0.885,
  },
  // Rule 43: true black under a card that stays a visible step off it, since
  // no shadow shows on black. The surfaces keep their order, and the text, the
  // switch track and the state colours stay as dark has them.
  oled: {
    ground: '#000000',
    sidebar: [0.22, ...SHARE],
    surface: [0.22, ...SHARE],
    surface2: [0.28, ...SHARE],
    surface3: [0.335, ...SHARE],
    hoverRaised: [0.405, ...SHARE],
    border: [0.28, ...SHARE],
    text: [0.95, 0.03, 0.005],
    textSub: [0.8, 0.05, 0.009],
    textMuted: [0.67, ...SHARE],
    toggleOff: [0.54, ...SHARE],
    toggleKnob: [0.2, ...SHARE],
    overlay: [0.28, ...SHARE],
    hover: 0.315,
  },
};

/**
 * Surface2 inside a card without cards, which lies on the ground. The light
 * ground sits within a hair of surface2, so there it moves one step down, far
 * enough for a quiet button to stand off the ground.
 */
export const FLAT_SURFACE2: Record<Look, Step> = {
  dark: RAMPS.dark.surface2,
  light: [0.94, 0.03, 0.005],
  oled: RAMPS.oled.surface2,
};

/**
 * What a quiet button rests on in a window or a toast. On the dark ramps what
 * floats sits within a hair of surface2, and under OLED exactly on it, so
 * there the button steps up to surface3. The light ramp's white already
 * stands off surface2.
 */
export const FLOATING_QUIET: Record<Look, Step> = {
  dark: RAMPS.dark.surface3,
  light: RAMPS.light.surface2,
  oled: RAMPS.oled.surface3,
};

/** How much of the accent's chroma the hover takes. */
export const HOVER_CHROMA = 0.22;
