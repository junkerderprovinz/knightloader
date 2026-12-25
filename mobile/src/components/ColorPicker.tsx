import { useMemo, useRef, useState } from 'react';
import { Modal, PanResponder, Pressable, StyleSheet, View, type ViewInstance } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { useT } from '../i18n/I18nContext';
import { ButtonRow } from './ButtonRow';
import { GlimButton } from './glim';
import { Confirm } from './IconBadge';
import { TYPE } from '../theme/tokens';
import { Text, TextInput } from './Text';

/**
 * A colour picker: a saturation/value pad, a hue rail and a hex field.
 *
 * The maths is the extension's `colorpicker.js` and the shared reference behind
 * it (glimstone, packages/core/src/colorPicker.ts), transcribed rather than re-derived
 * by eye, so a colour mixed on a phone and the same colour mixed in a browser
 * are the same six digits.
 *
 * Drawn from plain Views and one PanResponder. No gradient library: the pad is
 * a grid of flat cells, which is what a gradient looks like once quantised, and
 * it costs no native module. No react-native-gesture-handler either, since
 * PanResponder is in React Native itself and the alternative is a native
 * dependency, a new prebuild and a new .apk story for one drag.
 */

export function hexToHsv(hex: string): { h: number; s: number; v: number } | null {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex || '');
  if (!m) return null;
  const n = parseInt(m[1], 16);
  const r = ((n >> 16) & 255) / 255;
  const g = ((n >> 8) & 255) / 255;
  const b = (n & 255) / 255;
  const mx = Math.max(r, g, b);
  const mn = Math.min(r, g, b);
  const d = mx - mn;
  let h = 0;
  if (d) {
    if (mx === r) h = 60 * (((g - b) / d) % 6);
    else if (mx === g) h = 60 * ((b - r) / d + 2);
    else h = 60 * ((r - g) / d + 4);
  }
  if (h < 0) h += 360;
  return { h, s: mx ? d / mx : 0, v: mx };
}

export function hsvToHex(h: number, s: number, v: number): string {
  const c = v * s;
  const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
  const m = v - c;
  let r = 0;
  let g = 0;
  let b = 0;
  if (h < 60) {
    r = c;
    g = x;
  } else if (h < 120) {
    r = x;
    g = c;
  } else if (h < 180) {
    g = c;
    b = x;
  } else if (h < 240) {
    g = x;
    b = c;
  } else if (h < 300) {
    r = x;
    b = c;
  } else {
    r = c;
    b = x;
  }
  const f = (u: number) =>
    Math.round((u + m) * 255)
      .toString(16)
      .padStart(2, '0');
  return `#${f(r)}${f(g)}${f(b)}`;
}

/** Accepts "2f6feb" or "#2F6FEB", answers "#rrggbb" lowercase, or null. */
export function normalizeHex(value: string): string | null {
  const trimmed = String(value ?? '')
    .trim()
    .replace(/^#/, '');
  return /^[0-9a-f]{6}$/i.test(trimmed) ? `#${trimmed.toLowerCase()}` : null;
}

const PAD = 15; // cells across and down the saturation/value pad
const HUES = 24; // steps along the hue rail
const CLAMP = (n: number) => (n < 0 ? 0 : n > 1 ? 1 : n);

export default function ColorPicker({
  visible,
  initial,
  onPick,
  onClose,
}: {
  visible: boolean;
  initial: string;
  /** Called as the colour moves, so the page behind updates live. */
  onPick: (hex: string) => void;
  onClose: () => void;
}) {
  const { c, corners, accent } = useAppearance();
  const { motion } = useMotion();
  const { t } = useT();
  const start = hexToHsv(initial) ?? { h: 45, s: 1, v: 1 };
  const [hsv, setHsv] = useState(start);
  // Read by the pan handlers, which are built once: a handler closing over
  // `hsv` would hold the value from the render that created it, and the drag
  // would snap back to where it began on every frame.
  const live = useRef(hsv);
  live.current = hsv;

  /**
   * Re-seed from `initial` every time this opens.
   *
   * `useState(start)` runs once, at mount, and this component never unmounts,
   * because a Modal is toggled by its `visible` prop rather than taken out of
   * the tree. Without this it opens holding the colour from the last time, and
   * the first frame of the next drag writes that colour into whichever swatch
   * was pressed.
   *
   * Keyed on `visible` rather than on `initial`: `initial` changes as the drag
   * moves (the caller applies the accent live), so re-seeding on it would fight
   * the gesture on every frame.
   */
  const warSichtbar = useRef(false);
  if (visible && !warSichtbar.current) {
    warSichtbar.current = true;
    if (start.h !== hsv.h || start.s !== hsv.s || start.v !== hsv.v) {
      live.current = start;
      setHsv(start);
    }
  } else if (!visible && warSichtbar.current) {
    warSichtbar.current = false;
  }
  /** The pad's own box in screen coordinates, measured rather than assumed. */
  const box = useRef({ x: 0, y: 0, w: 1 });
  const padRef = useRef<ViewInstance>(null);

  const responder = useMemo(
    () =>
      PanResponder.create({
        onStartShouldSetPanResponder: () => true,
        onMoveShouldSetPanResponder: () => true,
        // moveX and moveY rather than nativeEvent.locationX. locationX is
        // relative to the touch's target, and the target is the deepest view
        // under the finger, one of the pad's grid cells. Divided by the pad's
        // width that leaves saturation in the first few per cent and value in
        // the top few, while the pad holds the responder throughout and the
        // handler fires correctly on the wrong number. gestureState's
        // coordinates are the screen's and belong to no view.
        onPanResponderGrant: (_e, g) => move(g.x0, g.y0),
        onPanResponderMove: (_e, g) => move(g.moveX, g.moveY),
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );

  function move(pageX: number, pageY: number) {
    const b = box.current;
    const w = b.w || 1;
    const next = { h: live.current.h, s: CLAMP((pageX - b.x) / w), v: CLAMP(1 - (pageY - b.y) / w) };
    live.current = next;
    setHsv(next);
    onPick(hsvToHex(next.h, next.s, next.v));
  }

  const current = hsvToHex(hsv.h, hsv.s, hsv.v);

  // The grid is rebuilt only when the hue changes, never while dragging.
  // Otherwise a drag rebuilds 225 cells and runs 225 colour conversions on
  // every frame, when only the marker moves and a marker is one view.
  const cells = useMemo(
    () =>
      Array.from({ length: PAD }, (_, row) => (
        <View key={row} style={styles.padRow}>
          {Array.from({ length: PAD }, (_, col) => (
            <View
              key={col}
              style={{ flex: 1, backgroundColor: hsvToHex(hsv.h, (col + 0.5) / PAD, 1 - (row + 0.5) / PAD) }}
            />
          ))}
        </View>
      )),
    [hsv.h],
  );

  return (
    <Modal visible={visible} transparent animationType={motion === 'off' ? 'none' : 'fade'} onRequestClose={onClose}>
      {/* Tapping the ground closes it, which is what a popover does. The panel
          itself swallows the press so a drag inside never dismisses.

          The darkening comes from the palette (GlimStone 1.11.0) rather than
          from a number typed here, which would be one alpha worn in both
          themes. Applied inline like every other colour on this page, because a
          stylesheet is built once and cannot follow a theme change. */}
      <Pressable style={[styles.scrim, { backgroundColor: c.scrim }]} onPress={onClose}>
        <Pressable
          style={[styles.panel, { backgroundColor: c.overlay, ...corners.card }]}
          onPress={() => {}}
        >
          {/* The pad: saturation left to right, value bottom to top, at the
              hue chosen on the rail below. */}
          <View
            ref={padRef}
            accessibilityLabel={t('settings.picker.area')}
            style={[styles.pad, { ...corners.control }]}
            // measureInWindow rather than the layout event's own x/y, which
            // are relative to the parent while the gesture reports screen
            // coordinates. Re-measured on every layout, because the panel is
            // inside a Modal that lays out after it mounts.
            onLayout={() => {
              padRef.current?.measureInWindow((x, y, w) => {
                box.current = { x, y, w };
              });
            }}
            {...responder.panHandlers}
          >
            {cells}
            {/* The marker: two nested views rather than a border, since this
                language separates surfaces by shade and the Swatch beside it
                draws its selection ring the same way. The outer ink flips with
                the value under it, so it stays visible in a white corner and a
                black one alike. */}
            <View
              pointerEvents="none"
              style={[
                styles.dot,
                {
                  left: `${hsv.s * 100}%`,
                  top: `${(1 - hsv.v) * 100}%`,
                  backgroundColor: hsv.v > 0.6 ? '#161616' : '#FFFFFF',
                },
              ]}
            >
              <View style={[styles.dotFill, { backgroundColor: current }]} />
            </View>
          </View>

          {/* The hue rail. Tapped rather than dragged: it is 24 wide targets in
              a row, and a tap lands on the one you meant. */}
          <View accessibilityLabel={t('settings.picker.hue')} style={[styles.rail, { ...corners.control }]}>
            {Array.from({ length: HUES }, (_, i) => {
              const h = (i * 360) / HUES;
              return (
                <Pressable
                  key={i}
                  accessibilityLabel={`${Math.round(h)}°`}
                  style={{ flex: 1, backgroundColor: hsvToHex(h, 1, 1) }}
                  onPress={() => {
                    const next = { ...live.current, h };
                    live.current = next;
                    setHsv(next);
                    onPick(hsvToHex(next.h, next.s, next.v));
                  }}
                />
              );
            })}
          </View>

          <View style={styles.foot}>
            <View style={[styles.preview, { backgroundColor: current, ...corners.pill }]} />
            <TextInput
              style={[styles.hex, { backgroundColor: c.field, boxShadow: c.fieldSink, color: c.text, ...corners.control }]}
              value={current.toUpperCase()}
              autoCapitalize="characters"
              autoCorrect={false}
              maxLength={7}
              accessibilityLabel={t('settings.picker.hex')}
              onChangeText={(text) => {
                const n = normalizeHex(text);
                if (!n) return;
                const parsed = hexToHsv(n);
                if (!parsed) return;
                live.current = parsed;
                setHsv(parsed);
                onPick(n);
              }}
            />
            {/* The way out, a button in the bottom row with its words and its
                glyph like every other (GlimStone 2.6.0); no corner X beside it.

                No hue here, which is the one exception in the app. Without
                one GlimButton resolves to the accent, and this button closes a
                dialog whose subject is a colour, so a palette position would
                paint it in a colour unrelated to the one being mixed. It is
                still the same component at the same height and gap, only out of
                the rotation. */}
            <ButtonRow>
              <GlimButton label={t('settings.pickerDone')} icon={(ink) => <Confirm color={ink} />} onPress={onClose} />
            </ButtonRow>
          </View>
        </Pressable>
      </Pressable>
    </Modal>
  );
}

const styles = StyleSheet.create({
  // No backgroundColor here: it is `c.scrim`, applied at render time by the
  // Pressable above.
  scrim: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24 },
  panel: { width: '100%', maxWidth: 320, padding: 16, gap: 12 },
  pad: { width: '100%', aspectRatio: 1, overflow: 'hidden' },
  padRow: { flex: 1, flexDirection: 'row' },
  dot: {
    position: 'absolute',
    width: 16,
    height: 16,
    marginLeft: -8,
    marginTop: -8,
    borderRadius: 8,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dotFill: { width: 11, height: 11, borderRadius: 5.5 },
  rail: { flexDirection: 'row', height: 22, overflow: 'hidden' },
  foot: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  preview: { width: 32, height: 32 },
  hex: { flex: 1, height: 36, paddingHorizontal: 10, fontSize: TYPE.meta, fontVariant: ['tabular-nums'] },
});
