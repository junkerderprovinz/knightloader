// The picture of an empty card, as the web interface draws it in its empty
// state's picture slot (.glim-empty-art), 10rem tall.
//
// The mote and the plus stand in svgs of their own over the picture, each in
// an Animated.View: an animated transform reaches a View on the native driver,
// where it would not reach a group inside an svg. Their drift also leaves the
// picture's box at the livelier levels, and on Android an svg clips at its own
// frame.
import { useEffect, useMemo, useRef } from 'react';
import { Animated, Easing, StyleSheet, View } from 'react-native';
import Svg from 'react-native-svg';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { Kit, LitCircle, LitPath } from './art';
import { DRAWINGS, type EmptyKind } from './emptyArt';
import { artPalette } from './palette';

/** The picture's box in its own units, and how tall it stands on screen. */
const BOX = { width: 200, height: 150 };
const HEIGHT = 160;
const UNIT = HEIGHT / BOX.height;
const WIDTH = BOX.width * UNIT;

const MOTE_R = 6;
const PLUS_R = 13;
const PLUS = 'M-4.5 -13H4.5V-4.5H13V4.5H4.5V13H-4.5V4.5H-13V-4.5H-4.5Z';

// GlimStone's drift for a picture in an empty state, in the picture's units
// and in beats of the level's artDur. The mote circles a point its reach below
// it at an even speed; the plus swings sideways a quarter turn ahead of its
// rise, so it never comes to a stop.
const MOTE_REACH = 12;
const MOTE_ROUND = 7.5;
const PLUS_REACH = { x: 14, y: -12 };
const PLUS_ROUND = 4.5;

/** useRound runs a value from 0 to 1 every `ms`, for as long as `ms` is not 0. */
function useRound(ms: number): Animated.Value {
  const t = useRef(new Animated.Value(0)).current;
  useEffect(() => {
    t.setValue(0);
    if (!ms) return;
    const loop = Animated.loop(Animated.timing(t, { toValue: 1, duration: ms, easing: Easing.linear, useNativeDriver: true }));
    loop.start();
    return () => loop.stop();
  }, [t, ms]);
  return t;
}

const STEPS = Array.from({ length: 17 }, (_, i) => i / 16);
const wave = (t: Animated.Value, f: (angle: number) => number) =>
  t.interpolate({ inputRange: STEPS, outputRange: STEPS.map((s) => f(s * 2 * Math.PI)) });

/** EmptyPicture is the picture of one kind of empty card. */
export function EmptyPicture({ kind }: { kind: EmptyKind }) {
  const { c, accent, accentInk, dark, oled } = useAppearance();
  const { n } = useMotion();
  const look = dark ? (oled ? 'oled' : 'dark') : 'light';
  const paint = useMemo(() => artPalette(c, accent, accentInk, look), [c, accent, accentInk, look]);
  const { pieces, plus, mote } = DRAWINGS[kind]();

  const moteRound = useRound(n.artIdle ? n.artDur * MOTE_ROUND : 0);
  const plusRound = useRound(plus && n.artIdle ? n.artDur * PLUS_ROUND : 0);
  const reach = MOTE_REACH * n.artIdle * UNIT;
  const orbit = [
    { translateY: reach },
    { rotate: moteRound.interpolate({ inputRange: [0, 1], outputRange: ['0deg', '360deg'] }) },
    { translateY: -reach },
  ];
  const sway = PLUS_REACH.x * n.artIdle * UNIT;
  const rise = PLUS_REACH.y * n.artIdle * UNIT;
  const idle = [
    { translateX: wave(plusRound, (a) => sway * Math.sin(a)) },
    { translateY: wave(plusRound, (a) => (rise * (1 - Math.cos(a))) / 2) },
  ];

  const mark = (x: number, y: number, r: number) => ({
    left: (x - r) * UNIT,
    top: (y - r) * UNIT,
    width: 2 * r * UNIT,
    height: 2 * r * UNIT,
  });

  return (
    <View
      style={{ width: WIDTH, height: HEIGHT }}
      accessible={false}
      importantForAccessibility="no-hide-descendants"
    >
      <Svg width={WIDTH} height={HEIGHT} viewBox={`0 0 ${BOX.width} ${BOX.height}`}>
        {pieces.map((p, i) => (
          <Kit key={p.name} {...p} paint={paint} id={`k${i}`} />
        ))}
      </Svg>
      <Animated.View style={[styles.mark, mark(mote[0], mote[1], MOTE_R), { transform: orbit }]}>
        <Svg width="100%" height="100%" viewBox={`${-MOTE_R} ${-MOTE_R} ${2 * MOTE_R} ${2 * MOTE_R}`}>
          <LitCircle cx={0} cy={0} r={MOTE_R} tone="accent" paint={paint} />
        </Svg>
      </Animated.View>
      {plus && (
        <Animated.View style={[styles.mark, mark(plus[0], plus[1], PLUS_R), { transform: idle }]}>
          <Svg width="100%" height="100%" viewBox={`${-PLUS_R} ${-PLUS_R} ${2 * PLUS_R} ${2 * PLUS_R}`}>
            <LitPath d={PLUS} box={[-PLUS_R, -PLUS_R, 2 * PLUS_R, 2 * PLUS_R]} tone="accent" paint={paint} id="plus" />
          </Svg>
        </Animated.View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  mark: { position: 'absolute' },
});
