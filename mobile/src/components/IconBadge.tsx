import { cloneElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { I18nManager, Image, StyleSheet, TouchableOpacity, View, type ImageStyle, type StyleProp } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { usePress } from '../theme/MotionContext';
import { BTN_H } from '../theme/tokens';
import { Glyph, type GlyphName } from './glyphs';
import { Text } from './Text';

// A small square glyph button: the "+" that opens Connect, the gear that opens
// Settings, the bin that drops a connection, wherever a screen needs an
// icon-sized action rather than a labelled button.
//
// Square and radius-following rather than a fixed pill, and one size for all of
// them. A square icon badge has one size app-wide, whatever its role, so the
// eye never has to ask why two neighbours differ.
//
// No border: GlimStone separates surfaces by shade and never by a drawn line.

/**
 * The badge's own square, one size app-wide and product-wide.
 *
 * It comes off the shared height token (see theme/tokens.ts), where the
 * reference puts it: an icon-only control is a square at the ordinary button
 * height. A dense row that needs to stay dense absorbs the size in its own
 * padding, rather than shrinking the badge, which is how a product ends up with
 * three badge sizes on one card.
 */
const BADGE = BTN_H;

/**
 * How much of that square the glyph draws: half of it.
 *
 * GlimStone states the proportion as 16 in 32 and 20 in 40, so a square on the
 * house height lands on the first of those rather than extrapolating a third
 * pair. A proportion rather than a size, because a lone glyph has no text
 * beside it to be measured against. Beside a label a glyph is the label's size
 * instead (GLYPH_BOX below), since there the mark and its words have to read
 * as one control and neither may outweigh the other.
 *
 * One constant for both the drawn glyphs and the character fallback, or the two
 * arrive at different sizes in identical boxes.
 */
const BADGE_INK = BADGE / 2;

/**
 * What to ask a glyph for so its ink lands on `ink` points.
 *
 * A glyph's `size` is the box it is given and the drawn shape is smaller than
 * that (see GLYPH_EXTENT below), so a badge that wants 18 points of ink cannot
 * pass 18. A function rather than a constant, so changing how much of its box a
 * glyph fills carries through here instead of leaving a second number behind.
 */
export function boxForInk(ink: number): number {
  return (ink * GLYPH_BOX) / GLYPH_EXTENT;
}

/**
 * The characters this badge is still asked for, and the glyphs that answer them.
 *
 * Call sites pass `symbol="+"` or `symbol="▶"`, which names the mark well and
 * draws it badly: how much ink a character puts inside its em box is the font's
 * decision, differs per character and per platform, so "+" and "■" at one font
 * size are not one size on screen.
 *
 * The table lives here rather than at the call sites because the badge knows
 * its own box. A caller names the meaning and the box decides how big it is
 * drawn, so every badge in the app agrees without any of them being edited.
 */
const SYMBOL_GLYPHS: Record<string, (p: { color: string; size?: number }) => ReactNode> = {
  '+': Plus,
  '−': Minus,
  '▶': Play,
  '■': Stop,
};

export default function IconBadge({
  symbol,
  icon,
  onPress,
  accessibilityLabel,
  accent,
}: {
  /** Which mark is wanted, named by its character ("+", "▶"). Resolved to a
   *  drawn glyph through SYMBOL_GLYPHS; a character with no glyph behind it
   *  yet is printed as text. Ignored when `icon` is given. */
  symbol?: string;
  /** A drawn glyph, for anything the font cannot say plainly - see Trash. Its
   *  `size` is set here, so a call site neither states one nor needs to. */
  icon?: ReactNode;
  onPress: () => void;
  accessibilityLabel: string;
  /** Filled with the accent color for a primary action (e.g. "+"); plain
   *  surface for a secondary one (e.g. the settings gear). */
  accent?: boolean;
}) {
  const { c, accent: accentColor, accentContrast, accentInk, corners } = useAppearance();
  const press = usePress();

  return (
    <TouchableOpacity
      style={[
        styles.badge,
        // The quiet step: surface2, which the web UI's IconBadge and the
        // extension's .iconBadge both stand on. One value rather than one
        // shade above whatever is behind it: these badges sit on the page
        // ground in the top bar and on a card inside a row, and a badge that
        // changed shade between the two would be two different badges. Only a
        // window or a toast lifts it, where surface2 would vanish.
        { ...corners.pill, backgroundColor: c.quiet },
        accent && { backgroundColor: accentColor },
        { transform: [{ scale: press.scale }] },
      ]}
      onPress={onPress}
      onPressIn={press.onPressIn}
      onPressOut={press.onPressOut}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
    >
      {/* The glyph on a filled badge takes the computed ink rather than the
          body text colour, because the accent is user-chosen and white on
          Sunflower is the unreadable pairing contrastOn rules out. On an
          unfilled badge the glyph is accent-coloured ink on a pale surface,
          which is what accentInk is for (see tokens.ts).

          It reaches a `symbol` glyph and not an `icon` one: a caller that hands
          over a finished element has already chosen the colour it wants there,
          such as the textSub bin in a package header. */}
      {drawGlyph(icon, symbol, accent ? accentContrast : accentInk)}
    </TouchableOpacity>
  );
}

/**
 * Whatever the badge was given, drawn at the badge's own size.
 *
 * A caller hands over a finished element (`icon={<Trash color={...} />}`) or a
 * character (`symbol="+"`), and neither says how big the thing should be,
 * because the caller does not know what it is standing in. The size is applied
 * here, in the component that owns the square, so every call site lands on one
 * proportion without naming a number.
 */
function drawGlyph(icon: ReactNode, symbol: string | undefined, color: string): ReactNode {
  const box = boxForInk(BADGE_INK);
  // `icon` wins over `symbol` whenever it is there, and only glyph components
  // are resized. Anything else, a host element, a fragment or something already
  // sized by its caller, is handed back untouched: `size` on a view that does
  // not read it would be ignored and look as if the rule had been applied.
  if (icon !== undefined && icon !== null) {
    return isValidElement(icon) && typeof icon.type === 'function'
      ? cloneElement(icon as ReactElement<{ size?: number }>, { size: box })
      : icon;
  }
  if (symbol) {
    const Mark = SYMBOL_GLYPHS[symbol];
    if (Mark) return <Mark color={color} size={box} />;
    // A character nothing has been drawn for yet. Its font size comes off the
    // same constant so the two cannot drift, but an em box is not ink: the
    // character sits short of the glyphs beside it by whatever air its font
    // leaves around it, and the fix is to draw it.
    return <Text style={[styles.symbol, { color, fontSize: BADGE_INK, lineHeight: BADGE_INK * 1.15 }]}>{symbol}</Text>;
  }
  return null;
}

/* The glyphs, GlimStone's drawings.
 *
 * One optical size for all of them. A glyph is asked for at `size` and draws to
 * GLYPH_EXTENT of it whatever shape it is, so three buttons in a column do not
 * wear three visibly different icons.
 *
 * The box below is the default rather than the rule. A glyph beside a label
 * takes it; a glyph alone in a square is sized by that square through
 * boxForInk, because the proportion a lone glyph owes is to its frame. One
 * number serving both leaves a glyph correct beside a word and too small inside
 * a badge. */

/**
 * The box a glyph is given, in points, when nothing else is said: its size
 * beside a label. Every labelled button here is the key control, where
 * GlimStone sets that glyph at 16 against the 14 of an ordinary button, so a
 * row of buttons reads as buttons and not as a row of icons.
 */
const GLYPH_BOX = 16;

/**
 * How much of that box the drawn shape fills, on its longest side, four fifths
 * of it. Below the box so a round shape and a square one look equally big
 * beside each other, and so a glyph never touches the edge of the badge it
 * sits in.
 */
const GLYPH_EXTENT = 12.8;

/**
 * The drawing unit for a glyph whose own longest side is `natural` units.
 *
 * `unit(size, 15)` for a shape laid out across a full 15-unit grid, `unit(size,
 * 11)` for one that only ever reaches 11 - both come out drawn at the same
 * height. Callers still pass a `size` in points and get a glyph that fits it.
 */
function unit(size: number, natural: number): number {
  return (size * GLYPH_EXTENT) / (GLYPH_BOX * natural);
}

/** Back: GlimStone's chevron, pointing against the reading direction. */
export function Back({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  return (
    <View style={I18nManager.isRTL && styles.mirrored}>
      {useLine() ? <Drawn source={LINE['back']} color={color} size={size} /> : <Filled name="back" color={color} size={size} />}
    </View>
  );
}

export function Plus({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['add']} color={color} size={size} />;
  return <Filled name="add" color={color} size={size} />;
}

/** Play: start the queue. */
export function Play({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['play']} color={color} size={size} />;
  return <Filled name="play" color={color} size={size} />;
}

/**
 * Stop: halt the queue.
 *
 * One of Play and Stop is on screen at a time. The queue badge shows the offer
 * that is not already true, a triangle while the queue is halted and a square
 * while it runs, and the accessible label says which in words.
 */
export function Stop({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['stop']} color={color} size={size} />;
  return <Filled name="stop" color={color} size={size} />;
}

/** Paste: a clipboard with its clip. */
export function Paste({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['paste']} color={color} size={size} />;
  return <Filled name="paste" color={color} size={size} />;
}

/** Remove with its files, the web interface's IconTrashFiles. */
export function TrashFiles({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['trash-files']} color={color} size={size} />;
  return <Drawn source={require('../../assets/trash-files.png')} color={color} size={size} />;
}

/** Connect and pair: GlimStone's IconLink, two chain links, the drawing the
 *  web interface's pairing wears. */
export function Connect({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['link']} color={color} size={size} />;
  return <Drawn source={require('../../assets/link.png')} color={color} size={size} />;
}

/** Scan: the four corner marks of a viewfinder. Nothing in the middle, because
 *  what goes in the middle is the thing being scanned. */
export function Scan({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  // The corner marks are pinned to the edges of their frame, so this one is
  // sized by shrinking the frame rather than by scaling numbers inside it. The
  // same GLYPH_EXTENT either way, reached the only way an edge-anchored shape
  // can reach it.
  const frame = (size * GLYPH_EXTENT) / GLYPH_BOX;
  const u = frame / 15;
  const arm = { position: 'absolute' as const, backgroundColor: color };
  const ecke = (oben: boolean, links: boolean) => (
    <>
      <View
        style={{
          ...arm,
          width: 5 * u,
          height: 1.8 * u,
          borderRadius: 0.9 * u,
          [oben ? 'top' : 'bottom']: 0,
          [links ? 'left' : 'right']: 0,
        }}
      />
      <View
        style={{
          ...arm,
          width: 1.8 * u,
          height: 5 * u,
          borderRadius: 0.9 * u,
          [oben ? 'top' : 'bottom']: 0,
          [links ? 'left' : 'right']: 0,
        }}
      />
    </>
  );
  return (
    // Outer box keeps the asked-for size so this glyph aligns with the others
    // in a row; the inner frame is what the marks are pinned to.
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: frame, height: frame }}>
        {ecke(true, true)}
        {ecke(true, false)}
        {ecke(false, true)}
        {ecke(false, false)}
      </View>
    </View>
  );
}

export function Trash({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['trash']} color={color} size={size} />;
  return <Filled name="trash" color={color} size={size} />;
}

/**
 * The cog that opens Settings: Streamline's, the shared assortment's IconGear,
 * which stands for Settings and for nothing inside it.
 *
 * Its teeth and bevels are more than rotated bars can draw, so it is a white
 * bitmap tinted like the brand marks below, and the hole in its middle is a
 * real one rather than a disc painted in whatever colour is behind it.
 */
export function Gear({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['cog']} color={color} size={size} />;
  return <Drawn source={require('../../assets/cog.png')} color={color} size={size} />;
}

/**
 * A glyph kept as a white bitmap trimmed to its ink, tinted with `color`.
 *
 * A bitmap is sized by shrinking its frame, like the viewfinder's corner
 * marks, because there are no units inside it to scale. With the ink reaching
 * the canvas edge, `contain` would draw it to the full box while every
 * hand-drawn glyph beside it draws to GLYPH_EXTENT of one.
 */
function Drawn({ source, color, size }: { source: number; color: string; size: number }) {
  const frame = (size * GLYPH_EXTENT) / GLYPH_BOX;
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <Tinted source={source} color={color} style={{ width: frame, height: frame }} />
    </View>
  );
}

/** A filled glyph from GlimStone's paths, its ink reaching GLYPH_EXTENT like a
 *  Drawn one's. */
function Filled({ name, color, size }: { name: GlyphName; color: string; size: number }) {
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <Glyph name={name} color={color} size={(size * GLYPH_EXTENT) / GLYPH_BOX} tight />
    </View>
  );
}

/**
 * The line drawings of the glyphs, GlimStone's line set from Lucide under the
 * ISC licence, rendered as white bitmaps trimmed to their ink like the filled
 * ones. Brand marks and the app's own speed sign keep their one drawing.
 */
const LINE: Record<string, number> = {
  'accent-system': require('../../assets/line/accent-system.png'),
  'add': require('../../assets/line/add.png'),
  'back': require('../../assets/line/back.png'),
  'check': require('../../assets/line/check.png'),
  'close': require('../../assets/line/close.png'),
  'cog': require('../../assets/line/cog.png'),
  'confirm': require('../../assets/line/confirm.png'),
  'copy': require('../../assets/line/copy.png'),
  'corner-leaf': require('../../assets/line/corner-leaf.png'),
  'corner-round': require('../../assets/line/corner-round.png'),
  'corner-soft': require('../../assets/line/corner-soft.png'),
  'corner-square': require('../../assets/line/corner-square.png'),
  'empty': require('../../assets/line/empty.png'),
  'filter': require('../../assets/line/filter.png'),
  'folder': require('../../assets/line/folder.png'),
  'link': require('../../assets/line/link.png'),
  'minus': require('../../assets/line/minus.png'),
  'moon': require('../../assets/line/moon.png'),
  'more': require('../../assets/line/more.png'),
  'motion-off': require('../../assets/line/motion-off.png'),
  'motion-storm': require('../../assets/line/motion-storm.png'),
  'motion-subtle': require('../../assets/line/motion-subtle.png'),
  'motion-wild': require('../../assets/line/motion-wild.png'),
  'paste': require('../../assets/line/paste.png'),
  'pencil': require('../../assets/line/pencil.png'),
  'pin': require('../../assets/line/pin.png'),
  'play': require('../../assets/line/play.png'),
  'power': require('../../assets/line/power.png'),
  'restore': require('../../assets/line/restore.png'),
  'retry': require('../../assets/line/retry.png'),
  'save': require('../../assets/line/save.png'),
  'search': require('../../assets/line/search.png'),
  'stop': require('../../assets/line/stop.png'),
  'sun': require('../../assets/line/sun.png'),
  'theme-system': require('../../assets/line/theme-system.png'),
  'trash': require('../../assets/line/trash.png'),
  'trash-files': require('../../assets/line/trash-files.png'),
  'whats-new': require('../../assets/line/whats-new.png'),
};

/** Whether the glyph style setting asks for lines. */
function useLine(): boolean {
  return useAppearance().glyphs === 'line';
}

/* The Look settings' glyphs: GlimStone's IconMoon, IconSun, IconThemeSystem
 * and its corner and motion sets, rendered from the web interface's copy of
 * its glyph list (web/scripts/glyphs.json). Curves and carved gaps are more
 * than Views can draw, hence bitmaps. */

export function Moon({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['moon']} color={color} size={size} />;
  return <Drawn source={require('../../assets/moon.png')} color={color} size={size} />;
}

export function Sun({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['sun']} color={color} size={size} />;
  return <Drawn source={require('../../assets/sun.png')} color={color} size={size} />;
}

export function ThemeSystem({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['theme-system']} color={color} size={size} />;
  return <Drawn source={require('../../assets/theme-system.png')} color={color} size={size} />;
}

/** GlimStone's IconAccentSystem, the wand on the system colour's swatch. */
export function AccentSystem({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['accent-system']} color={color} size={size} />;
  return <Drawn source={require('../../assets/accent-system.png')} color={color} size={size} />;
}

export function CornerRound({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['corner-round']} color={color} size={size} />;
  return <Drawn source={require('../../assets/corner-round.png')} color={color} size={size} />;
}

export function CornerSoft({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['corner-soft']} color={color} size={size} />;
  return <Drawn source={require('../../assets/corner-soft.png')} color={color} size={size} />;
}

export function CornerSquare({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['corner-square']} color={color} size={size} />;
  return <Drawn source={require('../../assets/corner-square.png')} color={color} size={size} />;
}

export function CornerLeaf({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['corner-leaf']} color={color} size={size} />;
  return <Drawn source={require('../../assets/corner-leaf.png')} color={color} size={size} />;
}

export function MotionOff({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['motion-off']} color={color} size={size} />;
  return <Drawn source={require('../../assets/motion-off.png')} color={color} size={size} />;
}

export function MotionSubtle({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['motion-subtle']} color={color} size={size} />;
  return <Drawn source={require('../../assets/motion-subtle.png')} color={color} size={size} />;
}

export function MotionWild({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['motion-wild']} color={color} size={size} />;
  return <Drawn source={require('../../assets/motion-wild.png')} color={color} size={size} />;
}

export function MotionStorm({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['motion-storm']} color={color} size={size} />;
  return <Drawn source={require('../../assets/motion-storm.png')} color={color} size={size} />;
}

/* Button glyphs from the same list (GlimStone 3.8.0): Done and confirm, try
 * again, and copy, each a meaning of its own rather than a borrowed check,
 * refresh or clipboard. */

export function Confirm({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['confirm']} color={color} size={size} />;
  return <Drawn source={require('../../assets/confirm.png')} color={color} size={size} />;
}

export function Retry({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['retry']} color={color} size={size} />;
  return <Drawn source={require('../../assets/retry.png')} color={color} size={size} />;
}

export function Copy({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['copy']} color={color} size={size} />;
  return <Drawn source={require('../../assets/copy.png')} color={color} size={size} />;
}

/** What's new: GlimStone's gift, rendered from web/scripts/glyphs.json like the others. */
export function WhatsNew({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['whats-new']} color={color} size={size} />;
  return <Drawn source={require('../../assets/whats-new.png')} color={color} size={size} />;
}

/** SpeedLimit marks a limit's figure on the speed graph: a sign's ring round a
 *  gauge needle. The glyph list has no limit, so it is a drawing of its own. */
export function SpeedLimit({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  return <Drawn source={require('../../assets/speed-limit.png')} color={color} size={size} />;
}

/** Plus without its upright, for a count that steps down. */
export function Minus({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['minus']} color={color} size={size} />;
  const u = unit(size, 14);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 14 * u, height: 2.5 * u, borderRadius: 1.25 * u, backgroundColor: color }} />
    </View>
  );
}

/* What narrows a list and what the collector does with links it did not take,
 * the web's IconSearch, IconFilter, IconRestore and IconEmpty. */

export function Search({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['search']} color={color} size={size} />;
  return <Drawn source={require('../../assets/search.png')} color={color} size={size} />;
}

export function Filter({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['filter']} color={color} size={size} />;
  return <Drawn source={require('../../assets/filter.png')} color={color} size={size} />;
}

export function Restore({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['restore']} color={color} size={size} />;
  return <Drawn source={require('../../assets/restore.png')} color={color} size={size} />;
}

export function Empty({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['empty']} color={color} size={size} />;
  return <Drawn source={require('../../assets/empty.png')} color={color} size={size} />;
}

/* Saving a view, managing and renaming views, and saving a value: the web's
 * IconPin, IconPencil and IconSave. */

export function Pin({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['pin']} color={color} size={size} />;
  return <Drawn source={require('../../assets/pin.png')} color={color} size={size} />;
}

export function Pencil({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['pencil']} color={color} size={size} />;
  return <Drawn source={require('../../assets/pencil.png')} color={color} size={size} />;
}

export function Save({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['save']} color={color} size={size} />;
  return <Drawn source={require('../../assets/save.png')} color={color} size={size} />;
}

/** Disable and enable, the glyph the web interface puts on the same two verbs. */
export function Power({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['power']} color={color} size={size} />;
  return <Filled name="power" color={color} size={size} />;
}

const styles = StyleSheet.create({
  mirrored: { transform: [{ scaleX: -1 }] },
  badge: {
    width: BADGE,
    height: BADGE,
    alignItems: 'center',
    justifyContent: 'center',
  },
  // No fontSize here: it comes off BADGE_INK at render time, so the square and
  // the thing inside it cannot change independently.
  symbol: { fontWeight: '600' },
  fill: { width: '100%', height: '100%' },
  // A size of its own although the insets would give one: a bundled image
  // brings its pixel size as a default, and that wins over the insets.
  layer: { position: 'absolute', top: 0, start: 0, width: '100%', height: '100%' },
});

/**
 * A white bitmap tinted with the colour it is handed, which is what keeps an
 * Image in the theme. It draws what plain Views cannot: a logo, which is
 * recognised or it is not, so an approximation out of rounded rectangles would
 * be worse than none, and the cog above. Every mark is trimmed to its ink, so
 * its longer side fills the canvas.
 */
function Tinted({ source, color, style }: { source: number; color: string; style: StyleProp<ImageStyle> }) {
  return <Image source={source} style={style} tintColor={color} resizeMode="contain" accessibilityIgnoresInvertColors />;
}

/* The marks on the About card's README buttons. Each fills the mark box the
 * button gives it, so the button and not the mark decides how big it is. */

/** GitHub's own mark. */
export function Github({ color }: { color: string }) {
  return <Tinted source={require('../../assets/github-mark.png')} color={color} style={styles.fill} />;
}

/** Discord's mark, GlimStone's IconDiscord from Simple Icons (CC0). */
export function Discord({ color }: { color: string }) {
  return <Tinted source={require('../../assets/discord-mark.png')} color={color} style={styles.fill} />;
}

/** PayPal's double P, from Simple Icons (CC0), as on the other two surfaces. */
export function PayPal({ color }: { color: string }) {
  return <Tinted source={require('../../assets/paypal-mark.png')} color={color} style={styles.fill} />;
}

/**
 * Bitcoin's letterform with the disc cut away, for the button that opens the
 * crypto window: it reads as "crypto" to somebody who has never held any, and
 * at this size the disc would read as a dot rather than a letter.
 */
export function BitcoinLetter({ color }: { color: string }) {
  return <Tinted source={require('../../assets/coin-btcletter.png')} color={color} style={styles.fill} />;
}

/**
 * Buy Me a Coffee's own README button, which stands for the button's mark and
 * its words: the cup in `cup` and the lettering in `words`, on the button's own
 * canvas. The lettering is how the brand is known, and "Buy me a coffee" in the
 * house font does not fit the button. A bitmap takes one tint, so the cup and
 * the lettering are two layers.
 */
export function CoffeeArt({ cup, words }: { cup: string; words: string }) {
  return (
    <>
      <Tinted source={require('../../assets/coffee-cup.png')} color={cup} style={styles.layer} />
      <Tinted source={require('../../assets/coffee-lettering.png')} color={words} style={styles.layer} />
    </>
  );
}

/* The Apps cards' marks, rendered from the ones the web interface's Apps page
 * draws: Windows, Apple, Docker and Unraid from Dashboard Icons, Tux and the browsers'
 * one-ink marks from Simple Icons (CC0, Vivaldi's CC BY 4.0), the ZIP from Font
 * Awesome Free (CC BY 4.0). */

export function WindowsMark({ color }: { color: string }) {
  return <Tinted source={require('../../assets/windows-mark.png')} color={color} style={styles.fill} />;
}

export function AppleMark({ color }: { color: string }) {
  return <Tinted source={require('../../assets/apple-mark.png')} color={color} style={styles.fill} />;
}

export function DockerMark({ color }: { color: string }) {
  return <Tinted source={require('../../assets/docker-mark.png')} color={color} style={styles.fill} />;
}

/** Unraid in its own colours. Its button waits for the Community Applications
 *  listing, so it is never pressed and needs no one-ink version. */
export function UnraidMark() {
  return <Image source={require('../../assets/unraid-mark.png')} style={styles.fill} resizeMode="contain" />;
}

export function TruenasMark({ color }: { color: string }) {
  return <Tinted source={require('../../assets/truenas-mark.png')} color={color} style={styles.fill} />;
}

export function ZipMark({ color }: { color: string }) {
  return <Tinted source={require('../../assets/zip-mark.png')} color={color} style={styles.fill} />;
}

/** Tux takes the ink and keeps his yellow beak and feet, which on the pressed
 *  button's yellow read as cut out of him. */
export function LinuxMark({ color }: { color: string }) {
  return (
    <>
      <Tinted source={require('../../assets/linux-mark.png')} color={color} style={styles.layer} />
      <Image source={require('../../assets/linux-beak.png')} style={styles.layer} resizeMode="contain" />
    </>
  );
}

/** Chrome in its own colours, and in one ink while pressed, where its
 *  gradients would flatten to a blot. The Chromium browsers after it work the
 *  same way. */
export function ChromeMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/chrome-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/chrome-mark.png')} style={styles.fill} resizeMode="contain" />;
}

export function EdgeMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/edge-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/edge-mark.png')} style={styles.fill} resizeMode="contain" />;
}

export function BraveMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/brave-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/brave-mark.png')} style={styles.fill} resizeMode="contain" />;
}

export function OperaMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/opera-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/opera-mark.png')} style={styles.fill} resizeMode="contain" />;
}

export function VivaldiMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/vivaldi-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/vivaldi-mark.png')} style={styles.fill} resizeMode="contain" />;
}

/** ParleyPort in its own colours, and in one ink while pressed, where its
 *  arcs would vanish into the button's gold. */
export function ParleyPortMark({ lit, color }: { lit: boolean; color: string }) {
  if (lit) return <Tinted source={require('../../assets/parleyport-mark-lit.png')} color={color} style={styles.fill} />;
  return <Image source={require('../../assets/parleyport-mark.png')} style={styles.fill} resizeMode="contain" />;
}

/** Firefox in its own colours. Its button has no listing to open yet, so it is
 *  never pressed and needs no one-ink version. */
export function FirefoxMark() {
  return <Image source={require('../../assets/firefox-mark.png')} style={styles.fill} resizeMode="contain" />;
}

/** Cross: close, cancel, the way out of a window. */
export function Cross({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['close']} color={color} size={size} />;
  return <Filled name="close" color={color} size={size} />;
}

export function Check({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['check']} color={color} size={size} />;
  return <Filled name="check" color={color} size={size} />;
}

/** Folder: a file from the phone's storage. */
export function Folder({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['folder']} color={color} size={size} />;
  return <Filled name="folder" color={color} size={size} />;
}

/** More: the mark of a menu that holds what the row has no badge for. */
export function More({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['more']} color={color} size={size} />;
  return <Filled name="more" color={color} size={size} />;
}
