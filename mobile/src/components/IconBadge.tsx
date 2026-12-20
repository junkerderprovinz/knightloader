import { cloneElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { Image, StyleSheet, TouchableOpacity, View, type ImageStyle, type StyleProp } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { usePress } from '../theme/MotionContext';
import { BTN_H } from '../theme/tokens';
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
    const Glyph = SYMBOL_GLYPHS[symbol];
    if (Glyph) return <Glyph color={color} size={box} />;
    // A character nothing has been drawn for yet. Its font size comes off the
    // same constant so the two cannot drift, but an em box is not ink: the
    // character sits short of the glyphs beside it by whatever air its font
    // leaves around it, and the fix is to draw it.
    return <Text style={[styles.symbol, { color, fontSize: BADGE_INK, lineHeight: BADGE_INK * 1.15 }]}>{symbol}</Text>;
  }
  return null;
}

/* The glyphs, drawn from plain Views.
 *
 * Not emoji, which render in colour and differently on every platform, and not
 * an icon library: react-native-svg is a native module, so pulling one in for a
 * handful of shapes would mean a new prebuild and a new .apk story.
 *
 * One optical size for all of them. A glyph is asked for at `size` and draws to
 * GLYPH_EXTENT of it whatever shape it is, so three buttons in a column do not
 * wear three visibly different icons. Each glyph declares the extent of the
 * shape it draws in its own units and `unit()` scales those units to land on
 * GLYPH_EXTENT, which keeps the numbers inside a glyph readable as proportions
 * of that glyph: the bin is still 13 wide with a lid 1.5 tall.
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

/**
 * Back: a solid triangle pointing left.
 *
 * Not the "‹" character, a typographic quotation mark that renders at the
 * font's weight rather than the badge's and belongs to no icon set. Every glyph
 * in this language is a filled solid shape.
 */
export function Back({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['back']} color={color} size={size} />;
  // The triangle stands 11 units tall in its own numbers below.
  const u = unit(size, 11);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      {/* An arrow assembled from parts, a rotated square for the head or two
          bars meeting in a V with a shaft laid on, reads as an assembly at 15
          points, because the eye sees the seams before it sees the arrow. A
          triangle has no seams.

          Drawn with a zero-size box and three borders, which is how a solid
          polygon is made without a polygon primitive: no width or height,
          transparent top and bottom borders, one coloured right border. The
          result is a filled triangle rather than a drawn line, so the project's
          rule against borders, which is about visible edges between surfaces,
          still holds. */}
      <View
        style={{
          width: 0,
          height: 0,
          borderStyle: 'solid',
          borderTopWidth: 5.5 * u,
          borderBottomWidth: 5.5 * u,
          borderRightWidth: 8 * u,
          borderTopColor: 'transparent',
          borderBottomColor: 'transparent',
          borderRightColor: color,
          // The shape is 8 wide against a 15 box, so it sits 3.5 from either
          // edge on its own. Nudged left so the point is centred rather than
          // the bounding box, which would look pushed towards the flat side.
          marginEnd: 1 * u,
        }}
      />
    </View>
  );
}

/**
 * Plus: add something. Two crossed bars.
 *
 * Shorter and thicker than the "+" character, which is the house rule for this
 * mark and for the X (GlimStone's glyph reference, rule 7): a cross drawn to
 * the full grid is long and thin, and looks oversized and weak at once. Ten
 * units of arm against 2.8 of bar reads as a mark.
 */
export function Plus({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['add']} color={color} size={size} />;
  // The arms span 10 units of this glyph's own grid.
  const u = unit(size, 10);
  // Absolutely placed with no insets, so the parent's centring puts them both
  // in the middle, the construction the gear's teeth use.
  const bar = { position: 'absolute' as const, backgroundColor: color, borderRadius: 1.4 * u };
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={[bar, { width: 10 * u, height: 2.8 * u }]} />
      <View style={[bar, { width: 2.8 * u, height: 10 * u }]} />
    </View>
  );
}

/**
 * Play: start the queue. The Back triangle, pointing the other way.
 *
 * The same numbers and the same construction, a zero-size box with two
 * transparent borders and one coloured one, because two separate drawings of
 * one shape drift apart the moment either is touched. Only the coloured edge
 * and the nudge change sides.
 */
export function Play({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['play']} color={color} size={size} />;
  // The triangle stands 11 units tall, as Back's does.
  const u = unit(size, 11);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View
        style={{
          width: 0,
          height: 0,
          borderStyle: 'solid',
          borderTopWidth: 5.5 * u,
          borderBottomWidth: 5.5 * u,
          borderLeftWidth: 8 * u,
          borderTopColor: 'transparent',
          borderBottomColor: 'transparent',
          borderLeftColor: color,
          // Nudged so the point is centred rather than the bounding box, which
          // would look pushed towards the flat side.
          marginStart: 1 * u,
        }}
      />
    </View>
  );
}

/**
 * Stop: halt the queue. A filled square, the shared assortment's own answer for
 * "stop, abort".
 *
 * One of these is on screen at a time. The queue badge shows the offer that is
 * not already true, a triangle while the queue is halted and a square while it
 * runs, so the change is what tells them apart and the accessible label says
 * which in words.
 *
 * The language's pair rule does not apply here. It governs a two-option pair
 * drawn side by side with only the active one filled, where the silhouettes
 * carry the whole difference and a round shape against an angular one is the
 * pairing that survives 16 points; a play triangle beside a stop square is
 * named there as the failure of that test. If this control is ever rebuilt as
 * such a pair, the second segment needs a different silhouette, a power ring
 * against this triangle, rather than this square moved into it.
 */
export function Stop({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['stop']} color={color} size={size} />;
  // A square is as tall as it is wide, so its own grid is its extent.
  const u = unit(size, 10);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 10 * u, height: 10 * u, backgroundColor: color, borderRadius: 1.2 * u }} />
    </View>
  );
}

/** Paste: a clipboard with its clip. Two filled rectangles and a bar, which is
 *  all a clipboard is at this size. */
export function Paste({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['paste']} color={color} size={size} />;
  // Clip (2.6) plus board (12) less their overlap (1) = 13.6 units tall.
  const u = unit(size, 13.6);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      {/* The clip, overlapping the board's top edge. */}
      <View
        style={{
          width: 6 * u,
          height: 2.6 * u,
          backgroundColor: color,
          borderRadius: 0.8 * u,
          marginBottom: -1 * u,
          zIndex: 1,
        }}
      />
      <View
        style={{
          width: 11 * u,
          height: 12 * u,
          backgroundColor: color,
          borderRadius: 1.6 * u,
        }}
      />
    </View>
  );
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

/** A waste bin: handle, lid and a solid body. */
export function Trash({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['trash']} color={color} size={size} />;
  // Handle (1.5+0.5), lid (1.5), gap (1) and body (9.5) = 14 units tall.
  const u = unit(size, 14);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      {/* handle */}
      <View style={{ width: 5 * u, height: 1.5 * u, backgroundColor: color, marginBottom: 0.5 * u }} />
      {/* lid */}
      <View style={{ width: 13 * u, height: 1.5 * u, backgroundColor: color }} />
      {/* A solid body: three uprights and a base is what a stroked bin glyph
          draws, and a line-drawn glyph among filled badges is what the icon
          rule rules out. The slots are gone rather than faked, because React
          Native cannot punch a hole and a slot painted in the background colour
          is wrong the moment the badge sits on a different surface. A bin at
          15px reads from its silhouette. */}
      <View
        style={{
          width: 10 * u,
          height: 9.5 * u,
          marginTop: 1 * u,
          backgroundColor: color,
          borderBottomLeftRadius: 1.5 * u,
          borderBottomRightRadius: 1.5 * u,
        }}
      />
    </View>
  );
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
  const u = unit(size, 10);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 10 * u, height: 2.8 * u, borderRadius: 1.4 * u, backgroundColor: color }} />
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

/**
 * Disable and enable: the power mark, a ring open at the top with a stem
 * through the opening, the glyph the web interface puts on the same two verbs.
 *
 * `hole` paints the ring's inside and its opening, for the reason Gear gives.
 */
export function Power({ color, hole, size = GLYPH_BOX }: { color: string; hole: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['power']} color={color} size={size} />;
  const u = unit(size, 15);
  const at = (left: number, top: number, width: number, height: number) => ({
    position: 'absolute' as const,
    left: left * u,
    top: top * u,
    width: width * u,
    height: height * u,
  });
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 15 * u, height: 15 * u }}>
        <View style={[at(1, 2, 13, 13), { borderRadius: 6.5 * u, backgroundColor: color }]} />
        <View style={[at(4, 5, 7, 7), { borderRadius: 3.5 * u, backgroundColor: hole }]} />
        <View style={[at(5, 1, 5, 6), { backgroundColor: hole }]} />
        <View style={[at(6.25, 0, 2.5, 8), { borderRadius: 1.25 * u, backgroundColor: color }]} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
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

/**
 * Cross: close, cancel, the way out of a window. The Plus turned a quarter,
 * built the same way from two filled bars, so the two marks match.
 */
export function Cross({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['close']} color={color} size={size} />;
  // Turned 45 degrees, the 10-unit arms reach about 9 units each way.
  const u = unit(size, 9);
  const bar = { position: 'absolute' as const, backgroundColor: color, borderRadius: 1.4 * u };
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 10 * u, height: 10 * u, alignItems: 'center', justifyContent: 'center', transform: [{ rotate: '45deg' }] }}>
        <View style={[bar, { width: 10 * u, height: 2.8 * u }]} />
        <View style={[bar, { width: 2.8 * u, height: 10 * u }]} />
      </View>
    </View>
  );
}

/**
 * Check: done, confirmed. Two filled bars forming an L, turned an eighth
 * backwards, which is a check with real geometry rather than a thick stroke.
 */
export function Check({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['check']} color={color} size={size} />;
  // The L is 11 across and 6 up; turned, it spans about 11.8 by 8.2 units, and
  // the width is what fills the box.
  const u = unit(size, 11.8);
  const t = 2.8 * u;
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View
        style={{
          width: 11 * u,
          height: 6 * u,
          // The turned L sits low in its own box, so it is lifted back to the
          // middle of the glyph's.
          marginTop: -2.2 * u,
          transform: [{ rotate: '-45deg' }],
        }}
      >
        <View style={{ position: 'absolute', start: 0, top: 0, bottom: 0, width: t, backgroundColor: color, borderRadius: 1.2 * u }} />
        <View style={{ position: 'absolute', start: 0, end: 0, bottom: 0, height: t, backgroundColor: color, borderRadius: 1.2 * u }} />
      </View>
    </View>
  );
}

/**
 * Folder: a tab and a body, which is all a folder is at this size.
 *
 * The empty package list's mark. A muted glyph at reduced opacity says what
 * would be there, and the words underneath say why it is not.
 */
export function Folder({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['folder']} color={color} size={size} />;
  // Wider than it is tall (13 across against 2 + 9 less their 0.6 overlap), so
  // the width fills the box.
  const u = unit(size, 13);
  return (
    <View style={{ width: size, height: size, alignItems: 'center', justifyContent: 'center' }}>
      <View style={{ width: 13 * u }}>
        <View
          style={{
            width: 6 * u,
            height: 2 * u,
            marginBottom: -0.6 * u,
            backgroundColor: color,
            borderTopLeftRadius: 0.8 * u,
            borderTopRightRadius: 0.8 * u,
          }}
        />
        <View style={{ width: 13 * u, height: 9 * u, backgroundColor: color, borderRadius: 1.4 * u }} />
      </View>
    </View>
  );
}

/**
 * More: three dots in a row, the mark of a menu that holds what the row has
 * no badge for. The web draws the same meaning as IconMore.
 */
export function More({ color, size = GLYPH_BOX }: { color: string; size?: number }) {
  if (useLine()) return <Drawn source={LINE['more']} color={color} size={size} />;
  // Three dots of 3 with gaps of 2.5 span 14 units.
  const u = unit(size, 14);
  const dot = { width: 3 * u, height: 3 * u, borderRadius: 1.5 * u, backgroundColor: color };
  return (
    <View style={{ width: size, height: size, flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 2.5 * u }}>
      <View style={dot} />
      <View style={dot} />
      <View style={dot} />
    </View>
  );
}
