import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Appearance as DeviceLook, useColorScheme } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {
  DEFAULT_ACCENT,
  DEFAULT_GLYPHS,
  DEFAULT_LAYOUT,
  DEFAULT_LIGHT,
  DEFAULT_SHAPE,
  DEFAULT_TONE_STRENGTH,
  DISCO_FRAME_MS,
  DISCO_TICK_MS,
  asGlyphs,
  asLayout,
  asLight,
  asShape,
  asToneStrength,
  contrastOn,
  rainbowColor,
  rainbowFromSettings,
  softOn,
  valid,
  walkedColour,
  type GlyphStyle,
  type InstanceAppearance,
  type Layout,
  type Light,
  type RainbowState,
  type Shape,
  type ToneStrength,
} from './appearance';
import { takeSpeedUnit } from '../api/speedUnit';
import { SYSTEM_ACCENT, resolveAccent } from './accentSource';
import { buildLoop } from './discoLoop';
import { useMotion } from './MotionContext';
import { useSystemTones, watchSystemAccent } from './systemAccent';
import { TYPE, cornersFor, glyphFor, inkFor, paletteFor, type Corners, type Palette } from './tokens';
import type { FiledLook } from '../backup/settingsFile';
import { DEFAULT_LOCK_SCENE, asLockScene, type LockScene } from '../lock/lockScene';

// Where the app's look comes from, and in which order.
//
// The instance leads and the app may override. GlimStone keeps the rainbow seed
// on the instance rather than the client, because two clients of one server
// must not disagree about the colour of a download, and the same argument
// covers the accent and the shape: the web UI and the app open side by side on
// one instance and should be the same product.
//
// The ground tone and its strength follow the same layers.
//
// Three layers, first hit wins:
//
//   1. a local override, where somebody has set one here
//   2. whatever the active instance reports
//   3. GlimStone's defaults: Sunflower, soft, edge, filled and cards, with the
//      stone leaning softly toward the accent
//
// Light and dark have only layers 1 and 3: an instance carries no theme
// setting, on the web either, where it follows the device through
// prefers-color-scheme.
//
// Layer 3 is what the connect screen uses, since there is no instance yet, so a
// fresh install of every app in the family opens in the same colour.

/** What a component reads. Nothing here says which layer produced a value. */
export interface Appearance {
  dark: boolean;
  c: Palette;
  /** The activity colour, never one of the four state colours: those are fixed
   *  per theme and stay out of the rainbow, because green has to mean
   *  "finished" everywhere. */
  accent: string;
  /** Ink to put on the accent, computed rather than configured. */
  accentContrast: string;
  /** The accent used as ink for text, on the page's own ground, at 4.5:1 in
   *  both themes. See tokens.inkFor. */
  accentInk: string;
  /** The accent used for a glyph or a spinner. See tokens.glyphFor. */
  accentGlyph: string;
  /** The accent at low opacity, for a fill behind it. */
  accentSoft: string;
  /** The shape in force, for the picker that marks it. */
  shape: Shape;
  /** Each radius as a style to spread, since the leaf needs more than one
   *  number per element. */
  corners: Corners;
  type: typeof TYPE;
  /** The colour for one list position, or undefined when the mode is off and
   *  the single accent applies. While disco walks, a new function every frame
   *  of the walk, so a list that keeps it in its extraData redraws with the
   *  palette. */
  hueAt: (i: number) => string | undefined;
  /** The rainbow as set, never the step disco has walked it to. */
  rainbow: RainbowState;
  /** Whether disco is switched on. It walks only while the rainbow is on. */
  disco: boolean;
  setDisco: (on: boolean) => void;
  /** Whether OLED is switched on. It shows whenever dark does. */
  oled: boolean;
  setOled: (on: boolean) => void;
  /** The picture over the locked app, undefined until the stored one is read. */
  lockScene: LockScene | undefined;
  setLockScene: (s: LockScene) => void;
  /** How light falls on the stone; `stone` stays hidden until found. */
  light: Light;
  setLight: (l: Light) => void;
  /** Whether glyphs are drawn filled or as lines. */
  glyphs: GlyphStyle;
  setGlyphs: (g: GlyphStyle) => void;
  /** Whether a card draws a surface of its own, or its groups lie on the page. */
  layout: Layout;
  setLayout: (l: Layout) => void;
  /** The ground tone, or undefined while the stone follows the accent. */
  tone: string | undefined;
  /** A colour of its own for the stone, or undefined to follow the accent. */
  setTone: (hex: string | undefined) => void;
  /** How far the stone leans toward the tone. */
  toneStrength: ToneStrength;
  setToneStrength: (s: ToneStrength) => void;
  /** The palette inside a card without cards, which lies on the ground. */
  flatPalette: Palette;
  /** The palette in a window, which stands on the card's step. */
  windowPalette: Palette;
  /** The palette on what floats over the page, such as a toast. */
  floatingPalette: Palette;
  /** The palette of a card or a list row the page draws by hand: without
   *  cards its surface is the ground, so the row rests without a fill. */
  card: Palette;

  /** True when a local override is in force for that axis. */
  overridden: {
    accent: boolean;
    shape: boolean;
    theme: boolean;
    rainbow: boolean;
    light: boolean;
    glyphs: boolean;
    layout: boolean;
    tone: boolean;
  };
  /** The accent setting the row marks: a hex, SYSTEM_ACCENT, or undefined for the default. */
  accentSetting: string | undefined;
  /** A hex, or SYSTEM_ACCENT to wear the system's colour here while the
   *  instance's accent stays as it is. */
  setAccent: (value: string) => void;
  /** Material You's colour for the theme that shows, or undefined on a phone
   *  without one, where the wand swatch stays away. */
  systemAccent: string | undefined;
  setShape: (s: Shape | undefined) => void;
  setTheme: (t: 'light' | 'dark' | undefined) => void;
  /** Turn the rainbow on or off for this app; undefined follows the instance
   *  again. The palette and the seed are never local, see below. */
  setRainbow: (on: boolean | undefined) => void;
  /** Drop every override the instance could stand in for and follow it again.
   *  The theme stays: no instance carries one. */
  followInstance: () => void;
  /** The opposite direction: write the resolved look into the override layer,
   *  so switching "follow the instance" off changes nothing on screen and the
   *  values become yours to edit. The counterpart of the browser extension's
   *  stash-before-adopt. */
  snapshotAsLocal: () => void;
  /** Called by whatever knows the active connection. */
  setInstanceAppearance: (a: InstanceAppearance | undefined) => void;
  /** The look chosen on this phone, as a settings backup carries it. */
  filedLook: Omit<FiledLook, 'motion'>;
  /** Takes on the look of a settings backup. */
  restoreLook: (look: Omit<FiledLook, 'motion'>) => void;
}

interface Override {
  accent?: string;
  shape?: Shape;
  light?: Light;
  glyphs?: GlyphStyle;
  layout?: Layout;
  /** A ground tone, or the empty string where the stone follows the accent by choice here. */
  tone?: string;
  toneStrength?: ToneStrength;
  theme?: 'light' | 'dark';
  rainbow?: boolean;
}

const STORE_KEY = 'glim-appearance-override';

/** Disco's switch. Its own key rather than a field of the override: it is
 *  this phone's alone, like the motion level, and following the instance must
 *  not clear it. */
const DISCO_KEY = 'glim-disco';

/** OLED's switch, the phone's alone for the same reason: it belongs to this
 *  screen, and no instance ever carries it. */
const OLED_KEY = 'glim-oled';

/** The picture over the locked app, the phone's alone as well: the lock is. */
const LOCK_SCENE_KEY = 'knightloader-lock-scene';

/**
 * Where a local look waits while the instance's own is being worn.
 *
 * A switch has to be reversible, and reversible means the thing it put away
 * comes back rather than something that resembles it. Without the shelf, going
 * on discards the override and coming back off snapshots whatever the instance
 * looks like, so a round trip replaces the user's colour and corner shape with
 * the server's.
 *
 * Persisted rather than kept in memory, because the app being closed while
 * following is the ordinary case.
 */
const SHELF_KEY = 'glim-appearance-shelf';

/** The light theme's accent from before GlimStone 1.5.0 split fill from ink.
 *  Nothing produces it and the picker does not offer it, so a stored copy can
 *  only have come from a snapshot of the old resolved look. */
const RETIRED_LIGHT_ACCENT = '#8E6A00';

/**
 * What a stored override is allowed to say, read on the way in, so nothing
 * downstream has to defend itself against a value the picker cannot produce.
 *
 * RETIRED_LIGHT_ACCENT is dropped rather than honoured. Nobody picked #8E6A00
 * from the swatch row: it was the light theme's resolved accent back when one
 * token did both jobs, and turning "follow the instance" off snapshots the
 * resolved look into the override layer, so it could be frozen into storage as
 * if it were a choice. A stored value the picker cannot produce is a leftover,
 * not a preference.
 */
function sanitise(p: Override): Override {
  return {
    accent:
      p.accent === SYSTEM_ACCENT || (valid(p.accent) && p.accent.toUpperCase() !== RETIRED_LIGHT_ACCENT)
        ? p.accent
        : undefined,
    shape: asShape(p.shape),
    light: asLight(p.light),
    glyphs: asGlyphs(p.glyphs),
    layout: asLayout(p.layout),
    tone: p.tone === '' || valid(p.tone) ? p.tone : undefined,
    toneStrength: asToneStrength(p.toneStrength),
    theme: p.theme === 'light' || p.theme === 'dark' ? p.theme : undefined,
    rainbow: typeof p.rainbow === 'boolean' ? p.rainbow : undefined,
  };
}

/** Whether an override leaves every axis the instance leads to the instance,
 *  so there is nothing to put away when the switch goes on. The theme is the
 *  phone's own whichever way the switch stands, so it does not count. */
function followsInstance(o: Override): boolean {
  return (
    o.accent === undefined &&
    o.shape === undefined &&
    o.light === undefined &&
    o.glyphs === undefined &&
    o.layout === undefined &&
    o.tone === undefined &&
    o.toneStrength === undefined &&
    o.rainbow === undefined
  );
}

const AppearanceCtx = createContext<Appearance | null>(null);

/** storedLook is the filed look as the provider keeps it, for a backup made
 *  without the screen, as the watch's background pass makes one. */
export async function storedLook(): Promise<Omit<FiledLook, 'motion'>> {
  const [look, shelf, disco, oled, lockScene] = await Promise.all(
    [STORE_KEY, SHELF_KEY, DISCO_KEY, OLED_KEY, LOCK_SCENE_KEY].map((k) => AsyncStorage.getItem(k).catch(() => null)),
  );
  const parsed = (raw: string | null) => (raw ? { ...sanitise(JSON.parse(raw) as Override) } : null);
  return {
    look: parsed(look) ?? {},
    shelf: parsed(shelf),
    disco: disco === 'on',
    oled: oled === 'on',
    lockScene: asLockScene(lockScene),
  };
}

export function AppearanceProvider({ children }: { children: ReactNode }) {
  const system = useColorScheme();
  const [override, setOverride] = useState<Override>({});
  const [shelf, setShelf] = useState<Override | null>(null);
  const [instance, setInstance] = useState<InstanceAppearance | undefined>(undefined);
  const [disco, setDiscoState] = useState(false);
  const [oled, setOledState] = useState(false);
  const [lockScene, setLockSceneState] = useState<LockScene>();
  /** How much of a full turn disco has walked, from 0 up to 1, and only ever
   *  a whole colour's worth while it steps. Never stored and never written
   *  into the rainbow state, so stopping hands back the palette as it was set. */
  const [walk, setWalk] = useState(0);
  const travelled = useRef(0);
  // The glide is motion, so the level and the system setting decide it: at
  // "off", or with reduced motion, disco steps one colour at a time.
  const { chosen: motionChosen, reduced } = useMotion();
  const steps = motionChosen === 'off' || reduced;
  const tones = useSystemTones();
  useEffect(() => watchSystemAccent(), []);
  // Android draws the navigation bar under a Modal, and its own pickers, by
  // this rather than by the app's colours.
  useEffect(() => DeviceLook.setColorScheme(override.theme ?? 'auto'), [override.theme]);

  // Read once at start. Not awaited before the first paint: the defaults are
  // GlimStone's own, so the worst case is one frame in Sunflower before a
  // chosen colour arrives, which costs less than a blank screen.
  useEffect(() => {
    AsyncStorage.getItem(STORE_KEY)
      .then((raw) => {
        if (!raw) return;
        setOverride(sanitise(JSON.parse(raw) as Override));
      })
      .catch(() => {
        /* an unreadable override is no override, never a crash */
      });
    // The shelf reads through the same sanitiser as the live override, being
    // the same thing one switch-flip earlier.
    AsyncStorage.getItem(SHELF_KEY)
      .then((raw) => raw && setShelf(sanitise(JSON.parse(raw) as Override)))
      .catch(() => {
        /* an unreadable shelf is an empty shelf */
      });
    AsyncStorage.getItem(DISCO_KEY)
      .then((raw) => setDiscoState(raw === 'on'))
      .catch(() => {
        /* an unreadable switch is off */
      });
    AsyncStorage.getItem(OLED_KEY)
      .then((raw) => setOledState(raw === 'on'))
      .catch(() => {
        /* an unreadable switch is off */
      });
    AsyncStorage.getItem(LOCK_SCENE_KEY)
      .catch(() => null)
      .then((raw) => setLockSceneState(asLockScene(raw)));
  }, []);

  const setInstanceAppearance = useCallback((a: InstanceAppearance | undefined) => {
    if (a) takeSpeedUnit(a.speedUnit);
    setInstance(a);
  }, []);

  const setOled = useCallback((on: boolean) => {
    setOledState(on);
    void AsyncStorage.setItem(OLED_KEY, on ? 'on' : 'off').catch(() => {});
  }, []);

  const setLockScene = useCallback((s: LockScene) => {
    setLockSceneState(s);
    void AsyncStorage.setItem(LOCK_SCENE_KEY, s).catch(() => {});
  }, []);

  const setDisco = useCallback((on: boolean) => {
    setDiscoState(on);
    void AsyncStorage.setItem(DISCO_KEY, on ? 'on' : 'off').catch(() => {});
  }, []);

  /**
   * The live override, mirrored into a ref so a writer does not have to wait
   * for a render to see what the last writer did. A setter that spread the
   * `override` its closure was built with would lose the first of two writes in
   * the same tick, which is what mixing one swatch and then the next does.
   */
  const liveOverride = useRef(override);
  liveOverride.current = override;

  /**
   * Persist an override. Pass a function to derive it from what is stored right
   * now, which is what anything spreading the previous value has to do.
   */
  const persist = useCallback((update: Override | ((prev: Override) => Override)) => {
    const next = typeof update === 'function' ? update(liveOverride.current) : update;
    // Written to the ref first, so a second call in the same tick builds on this
    // one rather than on the render that is yet to happen.
    liveOverride.current = next;
    setOverride(next);
    // Fire and forget: the value is already in state and on screen, and a
    // failed write costs the choice at next launch, not now.
    void AsyncStorage.setItem(STORE_KEY, JSON.stringify(next)).catch(() => {});
  }, []);

  const shelve = useCallback((next: Override | null) => {
    setShelf(next);
    if (next === null) void AsyncStorage.removeItem(SHELF_KEY).catch(() => {});
    else void AsyncStorage.setItem(SHELF_KEY, JSON.stringify(next)).catch(() => {});
  }, []);

  // On or off is a local choice like every other axis on this screen, while
  // the palette and the seed belong to the instance, so two clients of one
  // server cannot disagree about the colour of a download. Switching the mode
  // on locally therefore asks the instance's settings for its colours, as if
  // it had the mode on itself.
  const rainbow = useMemo<RainbowState>(() => {
    const instRainbow = rainbowFromSettings(instance);
    if (override.rainbow === undefined) return instRainbow;
    return override.rainbow ? rainbowFromSettings({ ...instance, rainbow: true }) : { ...instRainbow, on: false };
  }, [override.rainbow, instance]);

  // The walk runs here, above every screen, because a hue reaches a view as a
  // value computed at render: only a provider every screen reads can make them
  // all move together. With the rainbow off nothing hued is on screen, so it
  // waits, and it starts by itself when the rainbow comes back. The distance
  // comes from the clock rather than from counting ticks, so a late timer
  // never slows the walk; while stepping, only a whole colour reaches state,
  // and the ticks in between render nothing.
  const walking = disco && rainbow.on;
  const loop = useMemo(() => buildLoop(rainbow.palette), [rainbow.palette]);
  useEffect(() => {
    if (!walking) {
      travelled.current = 0;
      setWalk(0);
      return;
    }
    const n = loop.palette.length;
    const turnMs = DISCO_TICK_MS * n;
    let last = Date.now();
    const timer = setInterval(() => {
      const now = Date.now();
      travelled.current = (travelled.current + (now - last) / turnMs) % 1;
      last = now;
      setWalk(steps ? Math.floor(travelled.current * n) / n : travelled.current);
    }, DISCO_FRAME_MS);
    return () => clearInterval(timer);
  }, [walking, steps, loop]);

  const value = useMemo<Appearance>(() => {
    // No instance carries a theme, on the web either: light and dark follow the
    // device through prefers-color-scheme, and an app that opens dark on a
    // light system has made a decision nobody asked for. So this axis has two
    // layers: a local choice, or the system.
    const dark = override.theme ? override.theme === 'dark' : system !== 'light';
    // The accent is used as given, in both themes. Darkening belongs to the
    // ink rather than to the colour; see accentInk below and tokens.inkFor.
    const systemAccent = tones?.[dark ? 'dark' : 'light'];
    const accent = resolveAccent(override.accent, instance?.accent, systemAccent) ?? DEFAULT_ACCENT;

    // The stone takes a faint share of the ground tone's hue, which is the
    // accent's until somebody picks one of its own. OLED counts whenever dark
    // shows, chosen or from the phone, and waits through light without being
    // switched off.
    const tone =
      override.tone !== undefined ? override.tone || undefined : valid(instance?.tone) ? instance.tone : undefined;
    const toneStrength = override.toneStrength ?? asToneStrength(instance?.toneStrength) ?? DEFAULT_TONE_STRENGTH;
    const stone = { tone: tone ?? accent, strength: toneStrength };
    const look = dark ? (oled ? 'oled' : 'dark') : 'light';
    const c = paletteFor(look, accent, 'card', stone);
    const flatPalette = paletteFor(look, accent, 'flat', stone);
    const windowPalette = paletteFor(look, accent, 'window', stone);
    const floatingPalette = paletteFor(look, accent, 'floating', stone);

    const shape = override.shape ?? asShape(instance?.shape) ?? DEFAULT_SHAPE;
    const light = override.light ?? asLight(instance?.light) ?? DEFAULT_LIGHT;
    const glyphs = override.glyphs ?? asGlyphs(instance?.glyphs) ?? DEFAULT_GLYPHS;
    const layout = override.layout ?? asLayout(instance?.layout) ?? DEFAULT_LAYOUT;

    // What disco draws: each position walked along the loop from the colour it
    // has at rest, rotation included, so switching it on moves nothing until
    // the walk does.
    const start = rainbow.rotate ? rainbow.seed : 0;
    const hueAt = walking
      ? (i: number) => walkedColour(loop, start, walk, i, steps)
      : (i: number) => rainbowColor(rainbow, i);

    return {
      dark,
      c,
      accent,
      accentContrast: contrastOn(accent),
      accentInk: inkFor(accent, dark),
      accentGlyph: glyphFor(accent, dark),
      accentSoft: softOn(accent),
      shape,
      corners: cornersFor(shape),
      type: TYPE,
      hueAt,
      rainbow,
      disco,
      setDisco,
      oled,
      setOled,
      lockScene,
      setLockScene,
      light,
      setLight: (l) => persist((p) => ({ ...p, light: l })),
      glyphs,
      setGlyphs: (g) => persist((p) => ({ ...p, glyphs: g })),
      layout,
      setLayout: (l) => persist((p) => ({ ...p, layout: l })),
      tone,
      setTone: (hex) => persist((p) => ({ ...p, tone: valid(hex) ? hex : '' })),
      toneStrength,
      setToneStrength: (s) => persist((p) => ({ ...p, toneStrength: s })),
      flatPalette,
      windowPalette,
      floatingPalette,
      card: layout === 'flat' ? flatPalette : c,
      overridden: {
        accent: override.accent !== undefined,
        shape: override.shape !== undefined,
        theme: override.theme !== undefined,
        rainbow: override.rainbow !== undefined,
        light: override.light !== undefined,
        glyphs: override.glyphs !== undefined,
        layout: override.layout !== undefined,
        tone: override.tone !== undefined || override.toneStrength !== undefined,
      },
      accentSetting: override.accent ?? (valid(instance?.accent) ? instance?.accent : undefined),
      setAccent: (value) =>
        persist((p) => ({ ...p, accent: value === SYSTEM_ACCENT || valid(value) ? value : p.accent })),
      systemAccent,
      setShape: (s) => persist({ ...override, shape: s }),
      setTheme: (t) => persist({ ...override, theme: t }),
      setRainbow: (on) => persist({ ...override, rainbow: on }),
      // The two ends of one switch: whatever going on puts away, going off
      // brings back.
      followInstance: () => {
        // An override that already follows has nothing to put away, and
        // shelving it would overwrite a real look waiting there from an
        // earlier flip.
        if (!followsInstance(override)) shelve({ ...override, theme: undefined });
        persist({ theme: override.theme });
      },
      snapshotAsLocal: () => {
        if (shelf && !followsInstance(shelf)) {
          // A shelf an older version wrote can hold a theme, the system's at the
          // time rather than a choice, so the one in force wins.
          persist({ ...shelf, theme: override.theme });
          // Taken off the shelf rather than copied off it, or the next round
          // trip would restore this same look instead of whatever the user has
          // chosen since.
          shelve(null);
          return;
        }
        // Nothing was ever put away, so the resolved look is snapshotted: it
        // hands over what is on screen, so turning the switch off changes
        // nothing visible and leaves something to edit from. The theme is not
        // the instance's to give, so it stays as the device has it.
        persist({
          accent,
          shape,
          light,
          glyphs,
          layout,
          tone: tone ?? '',
          toneStrength,
          rainbow: rainbow.on,
          theme: override.theme,
        });
      },
      setInstanceAppearance,
      filedLook: { look: { ...override }, shelf: shelf && { ...shelf }, disco, oled, lockScene: lockScene ?? DEFAULT_LOCK_SCENE },
      // Read through the same sanitiser as the stored look, since a backup is
      // a file anybody can edit.
      restoreLook: (filed) => {
        persist(sanitise(filed.look as Override));
        shelve(filed.shelf && sanitise(filed.shelf as Override));
        setDisco(filed.disco);
        setOled(filed.oled);
        setLockScene(asLockScene(filed.lockScene));
      },
    };
  }, [override, shelf, instance, system, persist, shelve, rainbow, walking, walk, steps, loop, disco, setDisco, oled, setOled, lockScene, setLockScene, tones, setInstanceAppearance]);

  return <AppearanceCtx.Provider value={value}>{children}</AppearanceCtx.Provider>;
}

export function useAppearance(): Appearance {
  const v = useContext(AppearanceCtx);
  if (!v) throw new Error('useAppearance must be used inside AppearanceProvider');
  return v;
}

/**
 * The palette inside a card without cards, where the card lies on the ground
 * and what stood on its surface stands on the page. With cards it hands
 * the palette on unchanged.
 */
export function CardPalette({ children }: { children: ReactNode }) {
  const a = useAppearance();
  const value = useMemo(() => (a.layout === 'flat' ? { ...a, c: a.flatPalette, card: a.flatPalette } : a), [a]);
  return <AppearanceCtx.Provider value={value}>{children}</AppearanceCtx.Provider>;
}

/**
 * The palette in a window, in either layout, since a window is never flat. It
 * stands on the card's step, so what lies in it stands off it as on a card.
 */
export function WindowPalette({ children }: { children: ReactNode }) {
  const a = useAppearance();
  const value = useMemo(() => ({ ...a, c: a.windowPalette, card: a.windowPalette }), [a]);
  return <AppearanceCtx.Provider value={value}>{children}</AppearanceCtx.Provider>;
}

/**
 * The palette on what floats over the page, such as a toast, in either
 * layout. A quiet button there rests on FLOATING_QUIET.
 */
export function FloatingPalette({ children }: { children: ReactNode }) {
  const a = useAppearance();
  const value = useMemo(() => ({ ...a, c: a.floatingPalette }), [a]);
  return <AppearanceCtx.Provider value={value}>{children}</AppearanceCtx.Provider>;
}
