import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  ActivityIndicator,
  Animated,
  I18nManager,
  Modal,
  Pressable,
  StyleSheet,
  TouchableOpacity,
  View,
  type StyleProp,
  type ViewStyle,
} from 'react-native';
import { CardPalette, useAppearance, WindowPalette } from '../theme/AppearanceContext';
import { settle, useMotion, usePress } from '../theme/MotionContext';
import { accentLight, controlShadow, raisedShadow } from '../theme/light';
import { BRAND, BTN_H_KEY, TYPE, glyphFor, type Brand } from '../theme/tokens';
import { contrastOn, valid } from '../theme/appearance';
import { lightnessOf } from '../theme/contrast';
import { useT } from '../i18n/I18nContext';
import { EmptyPicture } from '../pictures/EmptyPicture';
import type { EmptyKind } from '../pictures/emptyArt';
import { ButtonRow, usePlaceInRow } from './ButtonRow';
import { BUTTON_FIT, BUTTON_HINT } from './buttonFit';
import { InfoTip, Tip } from './InfoTip';
import { Glyph } from './glyphs';
import { Check, boxForInk } from './IconBadge';
import { Arrive, NoArrival } from './Moving';
import { Text } from './Text';
import { SEGMENT_PAD, WELL_GAP, WELL_PAD, segmentFlex, wellForm } from './wellForm';

/**
 * The GlimStone controls, as React Native.
 *
 * The shapes and numbers are the web implementation's rather than
 * approximations: a notch 22px tall with a 12px uppercase label at 1.2
 * tracking, half overlapped over its card's top edge; a well that is a padded
 * groove one surface deeper whose chosen segment is filled with the accent; a
 * switch that is a 36x20 pill track with a 14px knob 3px in from every side.
 *
 * No frames anywhere: a card, a field, a list and a menu stand apart by their
 * stone step, the light edge and their elevation, never by a drawn line.
 */

/** One card with its notch title badge half over the top edge. `hue` is the
 *  card's rainbow position; without the mode it resolves to the accent, as the
 *  web's SectionTitle does. `info` explains the card through an (i) in the
 *  notch, in the notch's own ink, as the extension's section badges carry it.
 *  On a page it arrives with the page's other cards. */
export function NotchCard({
  title,
  hue,
  info,
  floating,
  style,
  children,
}: {
  title: string;
  hue?: number;
  info?: string;
  /** A window over the scrim: it stands on the card's step in either layout,
   *  since without one it would have nothing to stand on. */
  floating?: boolean;
  /** For a card that is not one of a stack, such as a floating window, which
   *  owes nothing to the page's rhythm above it. */
  style?: ViewStyle;
  children: ReactNode;
}) {
  const { c, dark, accent, accentContrast, corners, hueAt, rainbow, light, layout, windowPalette } = useAppearance();
  const { fill, ink } = restingFill(hue, {
    accent,
    accentContrast,
    hueAt,
    reactive: rainbow.on && rainbow.reactive,
    muted: c.textMuted,
    ground: c.bg,
  });
  // Without cards the card draws no surface, no edge and no lift, and its notch
  // alone marks the group.
  const surface = floating
    ? { backgroundColor: windowPalette.surface }
    : layout === 'flat'
      ? null
      : { backgroundColor: c.surface, boxShadow: raisedShadow(light, dark) };
  return (
    <Arrive style={[styles.cardWrap, style]}>
      <View style={[styles.card, corners.card, surface]}>
        {floating ? <WindowPalette>{children}</WindowPalette> : <CardPalette>{children}</CardPalette>}
      </View>
      <View style={[styles.notch, { backgroundColor: fill, ...corners.pill }]}>
        <Text style={[styles.notchText, { color: ink }]} numberOfLines={1}>
          {title}
        </Text>
        {info ? <InfoTip text={info} color={ink} size={14} /> : null}
      </View>
    </Arrive>
  );
}

/** NotchCard's badge on its own, for a heading inside a list, where the rows
 *  under it are the card and there is no edge for it to hang over. */
export function NotchLabel({ title, hue }: { title: string; hue?: number }) {
  const { c, accent, accentContrast, corners, hueAt, rainbow } = useAppearance();
  const { fill, ink } = restingFill(hue, {
    accent,
    accentContrast,
    hueAt,
    reactive: rainbow.on && rainbow.reactive,
    muted: c.textMuted,
    ground: c.bg,
  });
  return (
    <View style={[styles.label, { backgroundColor: fill, ...corners.pill }]}>
      <Text style={[styles.notchText, { color: ink }]} numberOfLines={1}>
        {title}
      </Text>
    </View>
  );
}

/** The empty state's glyph, at the 15 points of ink the web's 20-point glyph box draws. */
const EMPTY_GLYPH = boxForInk(15);

/**
 * What a list or a card shows when it holds nothing, GlimStone's EmptyState:
 * the picture of what is missing over a title, and `foot` with the buttons
 * that lead on from it at the card's end. What there is to explain hangs off an
 * (i) beside the title of the card or section it stands in.
 *
 * On its own it is a card, for a list with nothing in it: one sentence on the
 * page ground reads as a screen that failed to load. `nested` stands it inside
 * a card that is already there. `glyph` takes the picture's place for a list
 * that has none, in the muted ink, since a tile behind it would make the card
 * look as if it held something.
 */
export function EmptyState({
  glyph,
  art,
  title,
  foot,
  nested,
  style,
}: {
  glyph?: (p: { color: string; size?: number }) => ReactNode;
  art?: EmptyKind;
  title: string;
  foot?: ReactNode;
  nested?: boolean;
  /** Where it stands in its list, such as the gap under the list's header. */
  style?: StyleProp<ViewStyle>;
}) {
  const { c, card, corners } = useAppearance();
  const body = (
    <>
      <View style={styles.emptyState}>
        {art ? <EmptyPicture kind={art} /> : glyph?.({ color: c.textMuted, size: EMPTY_GLYPH })}
        <Text style={[styles.emptyTitle, { color: c.textMuted }]}>{title}</Text>
      </View>
      {foot ? <ButtonRow>{foot}</ButtonRow> : null}
    </>
  );
  // Nested, it arrives with the card it stands in.
  if (nested) return <View style={[styles.empty, style]}>{body}</View>;
  return <Arrive style={[styles.empty, styles.emptyCard, { backgroundColor: card.surface, ...corners.card }, style]}>{body}</Arrive>;
}

const SEGMENT_GLYPH = boxForInk(TYPE.meta);
const SEGMENT_GAP = 5;

/** The one horizontal selector: a groove one surface deeper, equal segments,
 *  and only the chosen segment is a badge. No per-segment borders.
 *
 *  The groove spans the card it sits in and the segments share its width. A
 *  groove sized to its words stops short of the card's edge and reads as a
 *  control that ran out of options, and down a card of stacked selectors the
 *  ragged edge is the first thing the eye finds.
 *
 *  An option's `glyph` stands before its label with its ink as tall as the
 *  label's letters, so the two read as one name.
 *
 *  It keeps to one row at every width and font scale (GlimStone, "It keeps to
 *  one row", wellForm.ts): where the names do not fit equal shares, each
 *  segment takes its name's width, and where they do not fit that way either
 *  a well with a glyph on every segment shows the glyphs alone, each name kept
 *  for the screen reader. Any other well turns into a dropdown that shows the
 *  chosen name and lists every name whole.
 *
 *  `hue` is this selector's place among the selectors of its page, for one
 *  that sets a value: under the rainbow its chosen segment wears that colour,
 *  so two selectors in one card can be told apart (GlimStone 3.5.0). Without
 *  it the segments choose a page, and each owns a position as a tab strip's
 *  tabs do. */
export function WellSelector<T extends string>({
  options,
  value,
  onPick,
  hue,
}: {
  options: { value: T; label: string; glyph?: (p: { color: string; size?: number }) => ReactNode }[];
  value: T;
  onPick: (v: T) => void;
  hue?: number;
}) {
  const { c, accent, accentContrast, corners, hueAt, light } = useAppearance();
  const [open, setOpen] = useState(false);
  // The groove's width and each label's own width at the font scale in force,
  // keyed by the label so a new language measures again. The groove spans its
  // card in every form, so the dropdown is measured in the same box.
  const [groove, setGroove] = useState(0);
  const [widths, setWidths] = useState<Record<string, number>>({});
  const labelWidths = options.map((o) => widths[o.label]);
  const glyphed = options.every((o) => o.glyph);
  const form =
    groove > 0 && labelWidths.every((w) => w !== undefined)
      ? wellForm(groove, labelWidths as number[], glyphed ? SEGMENT_GLYPH + SEGMENT_GAP : null)
      : 'even';
  const chosen = options.find((o) => o.value === value);
  return (
    <View
      onLayout={(e) => setGroove(e.nativeEvent.layout.width)}
      style={[styles.well, form === 'list' ? styles.wellListed : { backgroundColor: c.surface2, ...corners.pill }]}
    >
      {/* The labels at full width, out of sight, so their width is known
          before a segment squeezes them. */}
      <View
        style={styles.measure}
        pointerEvents="none"
        importantForAccessibility="no-hide-descendants"
        accessibilityElementsHidden
      >
        {options.map((o) => (
          <Text
            key={o.value}
            style={styles.segmentText}
            onLayout={(e) => {
              const w = e.nativeEvent.layout.width;
              setWidths((p) => (p[o.label] === w ? p : { ...p, [o.label]: w }));
            }}
          >
            {o.label}
          </Text>
        ))}
      </View>
      {form === 'list' ? (
        <>
          <TouchableOpacity
            accessibilityRole="button"
            accessibilityState={{ expanded: open }}
            onPress={() => setOpen(true)}
            style={[styles.listTrigger, { backgroundColor: c.surface2, ...corners.control }]}
          >
            <Text numberOfLines={1} style={[styles.listText, { color: c.text }]}>
              {chosen?.label}
            </Text>
            <View style={styles.listCaret}>
              <Glyph name="back" color={c.textSub} size={SEGMENT_GLYPH} />
            </View>
          </TouchableOpacity>
          <WellList options={options} value={value} open={open} onClose={() => setOpen(false)} onPick={onPick} />
        </>
      ) : (
        options.map((o, i) => {
          const on = o.value === value;
          const fill = hueAt(hue ?? i) ?? accent;
          const ink = on ? contrastFor(fill, accentContrast) : c.textSub;
          return (
            <TouchableOpacity
              key={o.value}
              onPress={() => onPick(o.value)}
              accessibilityLabel={form === 'squeezed' ? o.label : undefined}
              /* The segment takes the groove's radius, so in round the groove is
                 a pill with a pill inside it. Its 3 points of padding are far
                 too few to keep a square corner inside a pill's arc. */
              style={[
                styles.segment,
                segmentFlex(form),
                corners.pill,
                on && { backgroundColor: fill, boxShadow: accentLight(light, fill) },
              ]}
            >
              {/* Computed against the fill it landed on rather than the flat
                  accent's contrast: a palette position can be far lighter or
                  darker than the accent, and reusing accentContrast puts white
                  text on a pale mint segment. */}
              <View style={styles.segmentName}>
                {o.glyph && <o.glyph color={ink} size={SEGMENT_GLYPH} />}
                {form !== 'squeezed' && (
                  <Text numberOfLines={1} style={[styles.segmentText, { color: ink }]}>
                    {o.label}
                  </Text>
                )}
              </View>
            </TouchableOpacity>
          );
        })
      )}
    </View>
  );
}

/** The list a well that ran out of room opens, and a field's unit: every name
 *  whole, the chosen one ticked. A press outside it or the back gesture closes
 *  it unchanged. */
export function WellList<T extends string>({
  options,
  value,
  open,
  onClose,
  onPick,
}: {
  options: { value: T; label: string }[];
  value: T;
  open: boolean;
  onClose: () => void;
  onPick: (v: T) => void;
}) {
  const { c, accent, accentContrast, corners, light } = useAppearance();
  const { motion } = useMotion();
  const chosenInk = contrastFor(accent, accentContrast);
  return (
    <Modal visible={open} transparent animationType={motion === 'off' ? 'none' : 'fade'} onRequestClose={onClose}>
      <NoArrival>
        <Pressable style={[styles.listScrim, { backgroundColor: c.scrim }]} onPress={onClose}>
          <View style={[styles.listCard, { backgroundColor: c.overlay, ...corners.card }]} accessibilityViewIsModal>
            {options.map((o) => {
              const on = o.value === value;
              // The option a finger is on lights in the accent too, as a
              // highlighted option does on the web.
              return (
                <Pressable
                  key={o.value}
                  accessibilityRole="menuitem"
                  accessibilityState={{ checked: on }}
                  onPress={() => {
                    onClose();
                    onPick(o.value);
                  }}
                  style={({ pressed }) => [
                    styles.listRow,
                    corners.control,
                    (on || pressed) && { backgroundColor: accent, boxShadow: accentLight(light, accent) },
                  ]}
                >
                  {({ pressed }) => {
                    const ink = on || pressed ? chosenInk : c.text;
                    return (
                      <>
                        <Text style={[styles.listText, on && styles.chosenText, { color: ink }]}>{o.label}</Text>
                        {on && <Check color={ink} size={SEGMENT_GLYPH} />}
                      </>
                    );
                  }}
                </Pressable>
              );
            })}
          </View>
        </Pressable>
      </NoArrival>
    </Modal>
  );
}

/**
 * The switch: a track, a knob, filled when on. The same object the web UI and
 * the browser extension draw, so a person who flipped one there recognises
 * this one.
 *
 * The knob keeps 3 points of track on every side in every state, also while a
 * finger holds it and it stretches. Off it is white on light and dark stone on
 * dark, on the fill it takes the fill's ink, so it holds 3:1 on every preset.
 *
 * Both radii come from the shape engine. A hard 999 ignores the setting, so on
 * the square shape every other control squares off and the switches stay pills.
 *
 * `hue` is this switch's position in a set of switches sharing one card, the
 * same 0-based sequence the cards carry. Without it three switches in one card
 * all light up in the single accent and stop reading as three rows.
 */
export function GlimToggle({
  value,
  onChange,
  hue,
  label,
  refused,
  onRefuse,
}: {
  value: boolean;
  onChange: (v: boolean) => void;
  hue?: number;
  /** What pressing it does, for a switch with no caption beside it. */
  label?: string;
  /**
   * Why the switch cannot be flipped right now, as OLED while Light is chosen.
   * The fill dims, a press goes to onRefuse instead, and the state stays for
   * when it counts again.
   */
  refused?: string;
  /** Answers a press while refused, with the caller's shake. */
  onRefuse?: () => void;
}) {
  const { c, dark, accent, accentContrast, corners, hueAt, light } = useAppearance();
  const { motion } = useMotion();
  const on = (hue !== undefined ? hueAt(hue) : undefined) ?? accent;
  const [held, setHeld] = useState(false);
  const knob = held && !refused ? KNOB_HELD : KNOB;
  const travel = TRACK_W - knob - KNOB_INSET * 2;
  const shift = useRef(new Animated.Value(value ? travel : 0)).current;
  useEffect(() => settle(shift, value ? travel : 0, motion), [shift, value, travel, motion]);
  const track = value ? on : c.toggleOff;
  return (
    <TouchableOpacity
      activeOpacity={1}
      accessibilityRole="switch"
      accessibilityState={{ checked: value, disabled: !!refused }}
      accessibilityLabel={label}
      accessibilityHint={refused}
      onPress={() => (refused ? onRefuse?.() : onChange(!value))}
      onPressIn={() => setHeld(true)}
      onPressOut={() => setHeld(false)}
      style={[
        styles.track,
        {
          ...corners.pill,
          backgroundColor: refused ? halfOf(track) : track,
          boxShadow: value && !refused ? accentLight(light, on) : undefined,
        },
      ]}
    >
      <Animated.View
        style={[
          styles.knob,
          {
            ...corners.pill,
            width: knob,
            backgroundColor: value ? contrastFor(on, accentContrast) : c.toggleKnob,
            boxShadow: `0 1px 2px rgba(0, 0, 0, ${dark ? 0.5 : 0.3})`,
            transform: [{ translateX: I18nManager.isRTL ? Animated.multiply(shift, -1) : shift }],
          },
        ]}
      />
    </TouchableOpacity>
  );
}

const TRACK_W = 36;
const KNOB = 14;
const KNOB_HELD = 18;
const KNOB_INSET = 3;

/** A fill at half strength, GlimStone's refused switch, which dims its fill rather than turning see-through. */
function halfOf(hex: string): string {
  if (!valid(hex)) return hex;
  const n = parseInt(hex.slice(1), 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, 0.5)`;
}

/** A row inside a card: label left, control flush right, the ToggleRow shape
 *  the whole family uses. `sub` states what is in force; `info` explains the
 *  setting through an (i) beside the label. */
export function GlimRow({
  label,
  sub,
  info,
  control,
}: {
  label: string;
  sub?: string;
  info?: string;
  control?: ReactNode;
}) {
  const { c } = useAppearance();
  return (
    <View style={styles.rowOuter}>
      <View style={styles.rowText}>
        <View style={styles.rowLabelLine}>
          <Text style={[styles.rowLabel, { color: c.text }]}>{label}</Text>
          {info ? <InfoTip text={info} /> : null}
        </View>
        {sub ? <Text style={[styles.rowSub, { color: c.textMuted }]}>{sub}</Text> : null}
      </View>
      {control}
    </View>
  );
}

/**
 * What stands in for a control the environment does not permit: a title and
 * the reason, on the quiet end of the warn family (GlimStone's
 * UnavailableNotice). No control at all rather than one that cannot answer,
 * and a paragraph rather than a bubble, because there is no control left to
 * hang a bubble on.
 */
export function UnavailableNotice({ title, reason }: { title: string; reason: string }) {
  const { c, corners } = useAppearance();
  return (
    <View style={[styles.notice, { backgroundColor: c.statusWarnBgSoft, ...corners.card }]}>
      <Text style={[styles.noticeTitle, { color: c.text }]}>{title}</Text>
      <Text style={[styles.noticeReason, { color: c.textSub }]}>{reason}</Text>
    </View>
  );
}

/** A colour swatch. The current one is marked by a ring, an inset gap in the
 *  card colour and then the ink, drawn as nested views rather than a border,
 *  because a border is a line and this language has none. */
export function Swatch({
  hex,
  selected,
  onPress,
  label,
}: {
  hex: string;
  selected: boolean;
  onPress: () => void;
  label: string;
}) {
  const { c, corners } = useAppearance();
  return (
    <TouchableOpacity
      accessibilityLabel={label}
      accessibilityState={{ selected }}
      onPress={onPress}
      style={[styles.swatchRing, { ...corners.pill, backgroundColor: selected ? c.text : 'transparent' }]}
    >
      <View style={[styles.swatchGap, { ...corners.pill, backgroundColor: selected ? c.surface : 'transparent' }]}>
        <View style={[styles.swatchFill, { ...corners.pill, backgroundColor: hex }]} />
      </View>
    </TouchableOpacity>
  );
}

/**
 * The way back for a row of swatches: an icon rather than a text link (rule
 * 13), and the same circle as the swatches it stands beside.
 *
 * Sized by the row as they are, so nine things across one line stay nine equal
 * things, which is how the extension's row has looked since GlimStone 1.6.0.
 */
export function SwatchReset({ onPress, label }: { onPress: () => void; label: string }) {
  const { c, corners } = useAppearance();
  return (
    <TouchableOpacity accessibilityLabel={label} onPress={onPress} style={styles.swatchRing}>
      <View style={[styles.swatchGap, { ...corners.pill, backgroundColor: c.surface2 }]}>
        {/* A counter-clockwise arrow, drawn as an open ring with a head, in the
            same filled register as every other glyph. */}
        <View style={[styles.resetRing, { borderColor: c.textSub, ...corners.pill }]} />
        <View style={[styles.resetHead, { borderBottomColor: c.textSub }]} />
      </View>
    </TouchableOpacity>
  );
}

/**
 * The fill an element takes when it has no active state of its own, and the ink
 * that goes on it.
 *
 * Reactive is the reading of the rainbow that rests neutral and shows colour on
 * what is hovered and on what is active. A phone has no hover, so for anything
 * carrying neither an active nor a checked state, a card's title badge or a
 * button, the resting half is the whole of it.
 *
 * One switch has to read the same way everywhere in one app: the download list
 * rests neutral and colours what is running, so a settings screen that lit
 * eight cards and every button in them would make the same setting mean two
 * things two taps apart.
 *
 * The ink is the page's own ground rather than the computed black or white,
 * because the muted grey sits near enough the middle that white on it is the
 * weaker of the two. The web binds --accent-contrast to --stone-ground for this
 * state instead of letting the contrast function decide.
 *
 * WellSelector and GlimToggle do not go through here: their fill appears on the
 * chosen segment and the switched-on track, which is the active state the rule
 * keeps coloured.
 */
function restingFill(
  hue: number | undefined,
  opts: {
    accent: string;
    accentContrast: string;
    hueAt: (i: number) => string | undefined;
    reactive: boolean;
    muted: string;
    ground: string;
  },
): { fill: string; ink: string } {
  if (opts.reactive) return { fill: opts.muted, ink: opts.ground };
  const fill = (hue !== undefined ? opts.hueAt(hue) : undefined) ?? opts.accent;
  return { fill, ink: contrastFor(fill, opts.accentContrast) };
}

/** The ink on a fill, with the resolved accent contrast for a fill that is no hex. */
function contrastFor(hex: string, fallback: string): string {
  return valid(hex) ? contrastOn(hex) : fallback;
}

const styles = StyleSheet.create({
  // One height for every labelled button in the app. Its padding and the gap
  // after its glyph come from BUTTON_FIT.
  button: {
    // The taller of the family's two heights rather than a third number of this
    // app's own. A labelled button here is reached with a thumb, so it takes
    // the step up, and it takes it from the pair.
    minHeight: BTN_H_KEY,
    maxWidth: '100%',
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: 12,
  },
  // Two lines, hyphenated, before an ellipsis: a German label wider than its
  // row would otherwise lose the word that says what the button does.
  buttonLabel: { fontSize: TYPE.body, fontWeight: '500', flexShrink: 1, textAlign: 'center' },
  askingLabel: { fontWeight: '600' },
  hidden: { display: 'none' },
  // The README's proportions: the mark's 32 by 25 box 24 in from the start,
  // the name from 63 to 10 short of the end. A name and a second line wrapped
  // to two lines take 45 of the 46.6.
  readme: { width: 160, height: 46.6, justifyContent: 'center', overflow: 'hidden' },
  readmeMark: { position: 'absolute', start: 24, top: 10.8, width: 32, height: 25 },
  readmeMarkQuiet: { opacity: 0.45 },
  readmeText: { marginStart: 63, marginEnd: 10 },
  // An (i) after the name takes its room from the end, so the name shrinks less.
  readmeTextHinted: { marginEnd: 4 },
  readmeNameLine: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  readmeName: { fontSize: TYPE.body, lineHeight: 17, fontWeight: '600', flexShrink: 1 },
  readmeSub: { fontSize: TYPE.meta, lineHeight: 14, opacity: 0.9 },
  /* 40, the house rhythm for stacked cards, and the number the whole family
   * shares. The language calls 24 the cramped value, and it is cramped for the
   * reason these cards qualify: each carries a notch badge hanging over its own
   * top edge, so a 24 gap leaves 13 points of daylight between one card's body
   * and the next card's title. The same number serves the gap above the first
   * card. */
  cardWrap: { marginTop: 40 },
  card: { paddingTop: 24, paddingBottom: 14, paddingHorizontal: 16, gap: 4 },
  notch: {
    position: 'absolute',
    /* Half over the card's top edge, as a percentage rather than a pixel
     * offset: it resolves against the badge's own rendered height, so it stays
     * centred on the edge whatever that height turns out to be. A hard -11 is
     * correct only while the badge is exactly 22 tall, which it stops being the
     * moment somebody raises the system font size.
     *
     * `start` rather than `left`, because the app ships Arabic, Hebrew and
     * Persian and a badge pinned to the physical left stays there while the
     * card it titles mirrors. */
    top: 0,
    start: 16,
    transform: [{ translateY: '-50%' }],
    paddingVertical: 3,
    paddingHorizontal: 12,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    // It lies flat on the card, which carries the lift, with a contact shadow
    // only.
    boxShadow: '0 1px 2px rgba(0, 0, 0, 0.3)',
  },
  label: { paddingVertical: 3, paddingHorizontal: 12, flexShrink: 1 },
  // The line height is stated rather than left to the platform, because it is
  // half of what makes the badge 22 points tall: 16 of text between 3 and 3 of
  // padding.
  notchText: { fontSize: TYPE.meta, lineHeight: 16, fontWeight: '500', textTransform: 'uppercase', letterSpacing: 1.2 },
  well: { flexDirection: 'row', padding: WELL_PAD, gap: WELL_GAP, alignSelf: 'stretch' },
  // The dropdown stands without the groove around it.
  wellListed: { padding: 0 },
  // Laid out by their names (segmentFlex), the segments start from them and
  // share out what is left, so a long name keeps its words while the short
  // ones give up room.
  segment: { minWidth: 0, paddingVertical: 7, paddingHorizontal: SEGMENT_PAD, alignItems: 'center' },
  segmentName: { flexDirection: 'row', alignItems: 'center', gap: SEGMENT_GAP, maxWidth: '100%' },
  // Wide enough that no label wraps while it is measured.
  measure: { position: 'absolute', top: 0, left: 0, width: 4000, flexDirection: 'row', opacity: 0 },
  segmentText: { flexShrink: 1, fontSize: TYPE.meta, fontWeight: '500' },
  listTrigger: { flex: 1, flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 9, paddingHorizontal: 12 },
  listText: { flex: 1, fontSize: TYPE.body },
  // A chosen row's words stand out by weight as well as by the fill, as the
  // main button's do.
  chosenText: { fontWeight: '600' },
  // The chevron points back; a quarter turn points it down, as a dropdown's caret does.
  listCaret: { transform: [{ rotate: '-90deg' }] },
  listScrim: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  listCard: { width: '100%', maxWidth: 420, padding: 6, gap: 2 },
  listRow: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 10, paddingHorizontal: 12 },
  // No borderRadius here: it comes from the shape engine at render time, and a
  // value baked into the stylesheet cannot follow a setting.
  track: { width: TRACK_W, height: 20, paddingHorizontal: KNOB_INSET, justifyContent: 'center', alignItems: 'flex-start' },
  knob: { height: KNOB },
  rowOuter: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 8 },
  rowText: { flex: 1, minWidth: 0, gap: 2 },
  // The (i) sits beside the words, spaced like the extension's row label.
  rowLabelLine: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  notice: { paddingVertical: 12, paddingHorizontal: 16, marginTop: 8, gap: 4 },
  noticeTitle: { fontSize: TYPE.body, fontWeight: '500' },
  noticeReason: { fontSize: TYPE.subline, lineHeight: 18 },
  // Body, off the table. A size between two steps of the scale is how a
  // fixed table grows a row nobody decided on. It shrinks and wraps rather
  // than pushing the (i) off the row.
  rowLabel: { fontSize: TYPE.body, flexShrink: 1 },
  rowSub: { fontSize: TYPE.subline, lineHeight: 18 },
  // Sized by the row rather than by a number here. Eight swatches at a fixed 32
  // plus a reset plus a label do not fit across a phone, and a smaller fixed
  // number only moves the wrap to a narrower one. `flex: 1` with a square
  // aspect divides whatever the row has between nine equal things, and
  // `maxWidth` keeps them from growing into saucers on a tablet. The ring and
  // the gap follow as percentages so the selection ring stays proportional.
  swatchRing: { flex: 1, maxWidth: 32, aspectRatio: 1, alignItems: 'center', justifyContent: 'center' },
  swatchGap: { width: '88%', height: '88%', alignItems: 'center', justifyContent: 'center' },
  swatchFill: { width: '86%', height: '86%' },
  // The reset glyph: three quarters of a ring, plus a head on the open end.
  resetRing: { width: '58%', height: '58%', borderWidth: 1.5, borderRightColor: 'transparent' },
  statusBadge: { minHeight: 20, paddingHorizontal: 8, flexDirection: 'row', alignItems: 'center', flexShrink: 0 },
  statusText: { fontSize: TYPE.meta, fontWeight: '500' },
  resetHead: {
    position: 'absolute',
    right: '18%',
    top: '20%',
    width: 0,
    height: 0,
    borderStyle: 'solid',
    borderLeftWidth: 2.4,
    borderRightWidth: 2.4,
    borderBottomWidth: 4,
    borderLeftColor: 'transparent',
    borderRightColor: 'transparent',
  },
  empty: { gap: 16 },
  emptyCard: { padding: 20 },
  emptyState: { alignItems: 'center', justifyContent: 'center', gap: 6, minHeight: 58, paddingVertical: 6 },
  emptyTitle: { fontSize: TYPE.body, lineHeight: 20, textAlign: 'center' },
});

export type BadgeTone = 'ok' | 'warn' | 'fail' | 'info' | 'quiet';

/**
 * A status word on a wash of that status's own colour, in its ink. The word
 * carries the meaning and the colour the urgency. A quiet one rests on the
 * stone's next step above the card: it names a fact, such as the way to an
 * instance, or a state that asks for nothing.
 *
 * The ground is the status colour at low opacity rather than the solid: a fully
 * filled badge in the fail colour reads as an alarm, and "offline" on an
 * instance somebody has not switched on is not one. It comes from the `*Bg`
 * token, which can differ between the two themes the way the palette does.
 */
export function WordBadge({ label, tone = 'quiet' }: { label: string; tone?: BadgeTone }) {
  const { c, corners } = useAppearance();
  const [ink, ground] = {
    ok: [c.statusOkText, c.statusOkBg],
    warn: [c.statusWarnText, c.statusWarnBgStrong],
    fail: [c.statusFailText, c.statusFailBg],
    info: [c.statusInfoText, c.statusInfoBg],
    quiet: [c.textSub, c.surface3],
  }[tone];
  return (
    <View style={[styles.statusBadge, { backgroundColor: ground, ...corners.pill }]}>
      <Text style={[styles.statusText, { color: ink }]}>{label}</Text>
    </View>
  );
}

/** How a member of the group is doing. */
export function StatusBadge({
  status,
}: {
  status: 'checking' | 'online' | 'offline' | 'inactive' | 'paired' | 'pending' | 'locked';
}) {
  const { t } = useT();
  switch (status) {
    case 'online':
      return <WordBadge tone="ok" label={t('instance.connected')} />;
    case 'checking':
      return <WordBadge tone="warn" label={t('instance.checking')} />;
    case 'pending':
      return <WordBadge tone="warn" label={t('devices.pending')} />;
    // A locked desktop app answers and waits for its owner, as a pending device does.
    case 'locked':
      return <WordBadge tone="warn" label={t('instance.locked')} />;
    // Calm rather than green: the extension is in the group, but it holds no
    // connection a download could go through.
    case 'paired':
      return <WordBadge label={t('devices.paired')} />;
    case 'offline':
      return <WordBadge tone="fail" label={t('instance.notReachable')} />;
    // An instance or phone that is closed or away is no fault.
    case 'inactive':
      return <WordBadge label={t('instance.notReachable')} />;
  }
}

/** The small star on the card of the instance the app opens on and takes its
 *  look from, filled like a badge so it reads as one; a tap says what it means. */
export function DefaultBadge() {
  const { corners, accent, accentContrast } = useAppearance();
  const { t } = useT();
  return (
    <Tip text={t('connections.default')}>
      <View style={[styles.statusBadge, { backgroundColor: accent, ...corners.pill }]}>
        <Text style={[styles.statusText, { color: accentContrast }]}>★</Text>
      </View>
    </Tip>
  );
}

/** The mark on the card of the phone holding the app, in the star's shape. */
export function ThisDeviceBadge() {
  const { corners, accent, accentContrast } = useAppearance();
  const { t } = useT();
  return (
    <View style={[styles.statusBadge, { backgroundColor: accent, ...corners.pill }]}>
      <Text style={[styles.statusText, { color: accentContrast }]}>{t('devices.thisDevice')}</Text>
    </View>
  );
}

/** How long a button keeps asking before it settles back, so a question left
 *  standing does not turn a later first press into the second. */
const ASK_MS = 4000;

/**
 * The two presses of a button that asks before it acts: the first one asks,
 * the second within ASK_MS acts. While a promise `act` returns is out, the
 * question stays and `running` says so.
 */
export function useAsk(): { asking: boolean; running: boolean; press: (act: () => unknown) => void } {
  const [phase, setPhase] = useState<'rest' | 'asking' | 'running'>('rest');
  useEffect(() => {
    if (phase !== 'asking') return;
    const id = setTimeout(() => setPhase('rest'), ASK_MS);
    return () => clearTimeout(id);
  }, [phase]);
  return {
    asking: phase !== 'rest',
    running: phase === 'running',
    press: (act) => {
      if (phase === 'rest') setPhase('asking');
      if (phase !== 'asking') return;
      const work = act();
      if (!(work instanceof Promise)) {
        setPhase('rest');
        return;
      }
      setPhase('running');
      void work.finally(() => setPhase('rest'));
    },
  };
}

/** The ink on the asking red, white on the light theme's deep red and near
 *  black on the dark theme's light one. */
export function askInk(dark: boolean): string {
  return dark ? '#161616' : '#FFFFFF';
}

/**
 * Every labelled button in this app.
 *
 * Buttons dressed at each call site take `accent` here and `c.surface2` there
 * and ask for no rainbow hue at all, so with the mode on the cards and switches
 * around them cycle through the palette while the buttons sit in one colour.
 *
 * A component rather than a shared style object, because a style object is
 * something the next new button can forget to import and a component is not.
 * Anything with a label goes through here; icon-only actions are IconBadge's.
 *
 * `hue` is this button's position in the palette, the same index NotchCard and
 * GlimToggle already take. Without the rainbow it resolves to the accent, so
 * one number serves both modes and nothing has to branch at the call site.
 *
 * `tone`:
 *   - "solid" (the default) fills with the hue and takes contrasting ink.
 *   - "quiet" rests on the palette's quiet step and takes ordinary text ink,
 *     without putting the hue in the ink. A coloured word on a grey ground
 *     reads as a link rather than a button, and the colour engine is about the
 *     pressable thing carrying the colour.
 *
 * There is no "danger" tone. A destructive button takes the colour its
 * siblings take, and with `ask` the first press turns it red and puts the
 * question on it, such as "Remove for real?", and only the second press acts.
 * Red then marks the one moment the question is asked, never the button at
 * rest. The question stays, with a spinner, until a promise `onPress` returns
 * is settled.
 *
 * In a ButtonRow it gives up room, then its glyph, as the row asks.
 *
 * The contrast is computed from the fill through the same contrastFor this
 * file's other controls use, never from the flat accent: a palette position can
 * be far lighter or darker than the accent, and reusing accentContrast puts
 * white text on a pale mint button.
 */
export function GlimButton({
  label,
  icon,
  onPress,
  hue,
  tone = 'solid',
  disabled,
  busy,
  ask,
  hint,
  style,
}: {
  label: string;
  /** Given the resolved ink colour, so a glyph never has to guess it. */
  icon?: (ink: string) => ReactNode;
  onPress: () => unknown;
  /** The question the first press asks; the second press acts. */
  ask?: string;
  /** What there is to explain about it, on an (i) after the word. */
  hint?: string;
  hue?: number;
  tone?: 'solid' | 'quiet';
  disabled?: boolean;
  /** Replaces the icon with a spinner and blocks the press. */
  busy?: boolean;
  style?: StyleProp<ViewStyle>;
}) {
  const { c, dark, accent, accentContrast, corners, hueAt, rainbow, light } = useAppearance();
  const { fill, ink: filledInk } = restingFill(hue, {
    accent,
    accentContrast,
    hueAt,
    reactive: rainbow.on && rainbow.reactive,
    muted: c.textMuted,
    ground: c.bg,
  });
  // Disabled is one look for both tones: a faint wash with the words at 38% of
  // the text colour, never see-through, so an accent button does not turn
  // mustard on the dark ground.
  const question = useAsk();
  const off = (disabled || busy) && !question.running;
  const asking = ask !== undefined && question.asking && !off;
  const ground = off ? c.disabledWash : asking ? c.statusFailSolid : tone === 'solid' ? fill : c.quiet;
  const ink = off ? c.disabledText : asking ? askInk(dark) : tone === 'solid' ? filledInk : c.text;
  const shadow = off || asking ? undefined : tone === 'solid' ? accentLight(light, fill) : controlShadow(light, dark);
  const press = usePress();
  const spins = busy || question.running;
  const word = asking ? ask : label;
  const [widths, setWidths] = useState<Record<string, number>>({});
  const place = usePlaceInRow(
    widths[word] === undefined ? null : { word: widths[word], glyph: icon ? BUTTON_GLYPH : 0, hint: !!hint && !asking },
    asking,
  );
  const fit = place?.fit ?? 'roomy';
  return (
    <TouchableOpacity
      style={[
        styles.button,
        { paddingHorizontal: BUTTON_FIT[fit].pad, gap: BUTTON_FIT[fit].gap },
        { backgroundColor: ground, boxShadow: shadow, ...corners.pill },
        style,
        place?.cover !== undefined && { flexGrow: 1, minHeight: place.cover },
        place?.hidden && styles.hidden,
        { transform: [{ scale: press.scale }] },
      ]}
      onPress={ask === undefined ? onPress : () => question.press(onPress)}
      onPressIn={press.onPressIn}
      onPressOut={press.onPressOut}
      disabled={!!(disabled || spins)}
      accessibilityRole="button"
      accessibilityState={{ disabled: !!(disabled || spins), busy: spins }}
      accessibilityLabel={word}
    >
      {/* Both words at full width, out of sight, so the row knows what each
          of them needs before it squeezes one. */}
      {place && (
        <View
          style={styles.measure}
          pointerEvents="none"
          importantForAccessibility="no-hide-descendants"
          accessibilityElementsHidden
        >
          {[label, ask].map((w) =>
            w === undefined ? null : (
              <Text
                key={w}
                style={[styles.buttonLabel, w === ask && styles.askingLabel]}
                onLayout={(e) => {
                  const width = Math.ceil(e.nativeEvent.layout.width);
                  // A hidden button measures nothing, and what it reported before still stands.
                  if (width === 0) return;
                  setWidths((was) => (was[w] === width ? was : { ...was, [w]: width }));
                }}
              >
                {w}
              </Text>
            ),
          )}
        </View>
      )}
      {spins ? <ActivityIndicator color={ink} /> : fit !== 'words' && icon?.(ink)}
      <Text
        style={[styles.buttonLabel, asking && styles.askingLabel, { color: ink }]}
        numberOfLines={2}
        android_hyphenationFrequency="normal"
      >
        {word}
      </Text>
      {hint && !asking ? <InfoTip text={hint} color={ink} size={BUTTON_HINT} /> : null}
    </TouchableOpacity>
  );
}

/** The room a button's glyph takes before its word, the larger of the two sizes the glyphs are drawn at. */
const BUTTON_GLYPH = 18;

/** A card that is pressed as a whole, such as a row that opens something. It
 *  gives way under the finger as a button does. */
export function CardButton({
  style,
  onPress,
  accessibilityLabel,
  children,
}: {
  style?: StyleProp<ViewStyle>;
  onPress: () => void;
  accessibilityLabel?: string;
  children: ReactNode;
}) {
  const press = usePress();
  return (
    <TouchableOpacity
      style={[style, { transform: [{ scale: press.scale }] }]}
      onPress={onPress}
      onPressIn={press.onPressIn}
      onPressOut={press.onPressOut}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
    >
      {children}
    </TouchableOpacity>
  );
}

/** Below this OKLab lightness a lit brand tile would vanish into OLED's black, so it wears a ring. */
const NEAR_BLACK = 0.3;

/**
 * A button in the shape of the README's, for the About card's give and report
 * routes (GlimStone's `.glim-readme-btn`): 160 by 46.6, the brand's mark at the
 * start and the name beside it on a neutral ground, one line each, as the
 * README's give buttons have it.
 *
 * At rest the mark takes the brand's colour from the palette, adjusted where the
 * published one is nearly lost on this ground in one of the two themes. The
 * true colour is spent as the fill while the button is pressed, the one ground
 * it was drawn for, with words and mark flipping to that fill's measured ink.
 * The web lights it under the pointer, which a phone does not have, and runs
 * its sheen only there.
 *
 * `house` is the exception that proves the rule: the button that reaches the
 * app's own authors takes the accent, and with it the card's rainbow position,
 * which a vendor's mark may never do. `hue` is that position.
 *
 * The Apps cards' buttons carry a second line, always in view since a phone
 * has no hover to bring it in. It wraps rather than shrinks, so every second
 * line on a card is the same size. An (i) sits beside the name, where it takes
 * no room from the second line, and a tap on it opens the bubble and not the
 * button. A button without `onPress` is one still to come, quiet, with `soon`
 * as its second line. While `busy` the mark gives way to a spinner and a tap
 * does nothing.
 */
export function ReadmeButton({
  brand,
  label,
  sub,
  mark,
  art,
  onPress,
  hue,
  hint,
  soon,
  busy,
}: {
  brand: Brand | 'house';
  /** The name, and the accessible name where `art` draws the words. */
  label: string;
  sub?: string;
  /** Given the mark's colour, the words' colour and whether a finger is on
   *  the button, since a mark may draw words or change shape while lit. */
  mark: (ink: { mark: string; words: string; lit: boolean }) => ReactNode;
  /** The mark is the vendor's own artwork across the whole button, words
   *  included. */
  art?: boolean;
  onPress?: () => void;
  hue?: number;
  hint?: string;
  soon?: string;
  busy?: boolean;
}) {
  const { c, dark, accent, accentContrast, corners, hueAt, rainbow } = useAppearance();
  let rest: string;
  let fill: string;
  let ink: string;
  if (brand === 'house') {
    ({ fill, ink } = restingFill(hue, {
      accent,
      accentContrast,
      hueAt,
      reactive: rainbow.on && rainbow.reactive,
      muted: c.textMuted,
      ground: c.bg,
    }));
    rest = glyphFor(fill, dark);
  } else {
    ({ fill, ink } = BRAND[brand]);
    rest = {
      coffee: c.brandCoffee,
      docs: c.brandCoffee,
      bitcoin: c.brandBitcoin,
      paypal: c.brandPaypal,
      github: c.brandGithub,
      discord: c.brandDiscord,
      windows: c.brandWindows,
      docker: c.brandDocker,
      truenas: c.brandTruenas,
      // Neither has a colour of its own, so both take the words' ink.
      apple: c.text,
      linux: c.text,
      zip: c.textSub,
      // Drawn in their own colours at rest; the value reaches no mark.
      unraid: c.text,
      chrome: c.text,
      edge: c.text,
      brave: c.text,
      opera: c.text,
      vivaldi: c.text,
      firefox: c.text,
      parleyport: c.text,
    }[brand];
  }
  const press = usePress();
  const [lit, setLit] = useState(false);
  const quiet = !onPress;
  const words = lit ? ink : quiet ? c.textMuted : c.text;
  const second = quiet ? soon : sub;
  const drawn = busy ? <ActivityIndicator color={rest} /> : mark({ mark: lit ? ink : rest, words, lit });
  // Pressable is not an Animated component, so the scale sits on a view of its
  // own.
  return (
    <Animated.View style={{ transform: [{ scale: press.scale }] }}>
      <Pressable
        onPress={onPress}
        disabled={quiet || busy}
        onPressIn={() => {
          setLit(true);
          press.onPressIn();
        }}
        onPressOut={() => {
          setLit(false);
          press.onPressOut();
        }}
        accessibilityRole="button"
        accessibilityLabel={second ? `${label} ${second}` : label}
        accessibilityState={{ disabled: quiet || !!busy, busy }}
        style={[
          styles.readme,
          { backgroundColor: lit ? fill : c.surface2, ...corners.pill },
          lit && c.tileEdge && lightnessOf(fill) < NEAR_BLACK ? { boxShadow: `inset 0 0 0 1px ${c.tileEdge}` } : null,
        ]}
      >
        {art ? (
          drawn
        ) : (
          <>
            <View style={[styles.readmeMark, quiet && styles.readmeMarkQuiet]}>{drawn}</View>
            <View style={[styles.readmeText, hint ? styles.readmeTextHinted : null]}>
              {/* A name longer than the button shrinks rather than being cut
                  off. */}
              <View style={styles.readmeNameLine}>
                <Text
                  style={[styles.readmeName, { color: words }]}
                  numberOfLines={1}
                  adjustsFontSizeToFit
                  minimumFontScale={0.7}
                >
                  {label}
                </Text>
                {hint ? <InfoTip text={hint} color={lit ? ink : undefined} size={13} /> : null}
              </View>
              {second ? (
                <Text style={[styles.readmeSub, { color: words }]} numberOfLines={2}>
                  {second}
                </Text>
              ) : null}
            </View>
          </>
        )}
      </Pressable>
    </Animated.View>
  );
}
