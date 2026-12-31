import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Animated, I18nManager, Modal, Pressable, StyleSheet, View, useWindowDimensions, type ViewInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { LockStill } from '../../modules/lock-picture';
import { useT } from '../i18n/I18nContext';
import { DEFAULT_LOCK_SCENE, LOCK_SCENES, type LockScene } from '../lock/lockScene';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion } from '../theme/MotionContext';
import { floatShadow } from '../theme/light';
import { TYPE } from '../theme/tokens';
import { FieldRows } from './FieldRows';
import { Text } from './Text';
import { Glyph } from './glyphs';
import { Chev } from './rows';
import { underField } from './underField';

/** The picture's width, in the proportion glimSignInSketch lays it out for. */
const PICTURE = 224;
const RATIO = 460 / 320;
/** What stands above and below it in a low window: the arrows' row, the paddings and a little air. */
const AROUND = 112;
const LEAST = 96;

export function pictureSize(windowHeight: number): { width: number; height: number } {
  const height = Math.round(Math.min(PICTURE * RATIO, Math.max(LEAST, windowHeight - AROUND)));
  return { width: Math.round(height / RATIO), height };
}

const PAD = 12;
const CARET = 14;
const CARET_GAP = 8;

interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/**
 * LockSceneChoice picks the picture of the lock screen (GlimStone, "The lock
 * screen of a phone app"): a field with the chosen one's name that opens on
 * the picture itself.
 */
export function LockSceneChoice() {
  const { c, corners, lockScene = DEFAULT_LOCK_SCENE, setLockScene } = useAppearance();
  const { t } = useT();
  const field = useRef<ViewInstance>(null);
  const [at, setAt] = useState<Rect | null>(null);
  // As wide as the longest name, so a step resizes nothing.
  const [widths, setWidths] = useState<Partial<Record<LockScene, number>>>({});
  const longest = Math.max(0, ...LOCK_SCENES.map((s) => widths[s] ?? 0));
  const label = t('settings.lockScene');
  return (
    <>
      <View style={styles.measure} pointerEvents="none" importantForAccessibility="no-hide-descendants" accessibilityElementsHidden>
        {LOCK_SCENES.map((s) => (
          <Text
            key={s}
            style={styles.name}
            onLayout={(e) => {
              const w = Math.ceil(e.nativeEvent.layout.width);
              setWidths((was) => (was[s] === w ? was : { ...was, [s]: w }));
            }}
          >
            {t(`settings.lockScene.${s}`)}
          </Text>
        ))}
      </View>
      <FieldRows
        box={longest + CARET_GAP + CARET + 2 * PAD}
        fields={[
          {
            label,
            info: t('settings.lockSceneHint'),
            field: (
              <Pressable
                ref={field}
                accessibilityRole="button"
                accessibilityLabel={`${label}: ${t(`settings.lockScene.${lockScene}`)}`}
                accessibilityState={{ expanded: at !== null }}
                onPress={() => field.current?.measureInWindow((x, y, w, h) => setAt({ x, y, w, h }))}
                style={[styles.field, corners.control, { backgroundColor: c.field, boxShadow: c.fieldSink }]}
              >
                <Text numberOfLines={1} style={[styles.name, styles.shown, { color: c.text }]}>
                  {t(`settings.lockScene.${lockScene}`)}
                </Text>
                <View style={at ? styles.caretOpen : styles.caret}>
                  <Glyph name="back" color={c.textSub} size={CARET} />
                </View>
              </Pressable>
            ),
          },
        ]}
      />
      {at && <Pictures at={at} value={lockScene} onPick={setLockScene} onClose={() => setAt(null)} />}
    </>
  );
}

/** One picture at a time, with an arrow on either side of its name. */
function Pictures({
  at,
  value,
  onPick,
  onClose,
}: {
  at: Rect;
  value: LockScene;
  onPick: (scene: LockScene) => void;
  onClose: () => void;
}) {
  const { c, corners, dark, accent } = useAppearance();
  const { t } = useT();
  const window = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const root = useRef<ViewInstance>(null);
  // The field was measured in the window, and where the Modal begins in it
  // differs between devices.
  const [origin, setOrigin] = useState<{ x: number; y: number } | null>(null);
  const [size, setSize] = useState<{ w: number; h: number } | null>(null);
  const bounds = { width: window.width, top: insets.top, bottom: window.height - insets.bottom };
  const place =
    origin && size ? underField({ ...at, x: at.x - origin.x, y: at.y - origin.y }, size, bounds, I18nManager.isRTL) : null;
  const picture = pictureSize(bounds.bottom - bounds.top);
  const index = LOCK_SCENES.indexOf(value);
  const arrow = (by: 1 | -1) => {
    const next = LOCK_SCENES[(index + by + LOCK_SCENES.length) % LOCK_SCENES.length];
    return (
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={t(`settings.lockScene.${next}`)}
        onPress={() => onPick(next)}
        style={({ pressed }) => [styles.arrow, corners.control, pressed && { backgroundColor: c.hover }]}
      >
        <View style={by < 0 && styles.backwards}>
          <Chev color={c.textSub} size={20} />
        </View>
      </Pressable>
    );
  };
  return (
    <Modal visible transparent animationType="none" statusBarTranslucent navigationBarTranslucent onRequestClose={onClose}>
      <Pressable
        ref={root}
        accessible={false}
        style={StyleSheet.absoluteFill}
        onPress={onClose}
        onLayout={() => root.current?.measureInWindow((x, y) => setOrigin({ x, y }))}
      >
        <View
          accessibilityViewIsModal
          // Keeps a touch between the arrows from reaching the ground, which closes it.
          onStartShouldSetResponder={() => true}
          onLayout={(e) => setSize({ w: e.nativeEvent.layout.width, h: e.nativeEvent.layout.height })}
          style={[
            styles.card,
            corners.card,
            { backgroundColor: c.overlay, boxShadow: floatShadow(dark), opacity: place ? 1 : 0 },
            place,
          ]}
        >
          <View style={[styles.picture, corners.control, picture, { backgroundColor: c.bg }]}>
            {LOCK_SCENES.map((scene) => (
              <Fading key={scene} shown={scene === value}>
                <LockStill
                  style={StyleSheet.absoluteFill}
                  scene={scene}
                  dark={dark}
                  ground={c.bg}
                  surface={c.surface}
                  ink={c.text}
                  accent={accent}
                />
              </Fading>
            ))}
          </View>
          <View style={styles.foot}>
            {arrow(-1)}
            <View style={styles.middle}>
              <Text accessibilityLiveRegion="polite" style={[styles.caption, { color: c.text }]}>
                {t(`settings.lockScene.${value}`)}
              </Text>
              <View style={styles.dots}>
                {LOCK_SCENES.map((scene) => (
                  <View
                    key={scene}
                    style={[styles.dot, scene === value ? { backgroundColor: accent } : { backgroundColor: c.text, opacity: 0.35 }]}
                  />
                ))}
              </View>
            </View>
            {arrow(1)}
          </View>
        </View>
      </Pressable>
    </Modal>
  );
}

function Fading({ shown, children }: { shown: boolean; children: ReactNode }) {
  const still = useMotion().motion === 'off';
  const opacity = useRef(new Animated.Value(shown ? 1 : 0)).current;
  useEffect(() => {
    Animated.timing(opacity, { toValue: shown ? 1 : 0, duration: still ? 0 : 200, useNativeDriver: true }).start();
  }, [shown, still, opacity]);
  return (
    <Animated.View importantForAccessibility="no-hide-descendants" style={[StyleSheet.absoluteFill, { opacity }]}>
      {children}
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  measure: { position: 'absolute', top: 0, left: 0, width: 4000, flexDirection: 'row', opacity: 0 },
  field: { flexDirection: 'row', alignItems: 'center', gap: CARET_GAP, minHeight: 40, paddingHorizontal: PAD },
  name: { fontSize: TYPE.body },
  shown: { flex: 1 },
  // The chevron points back. A quarter turn points it down, and one the other way up.
  caret: { transform: [{ rotate: '-90deg' }] },
  caretOpen: { transform: [{ rotate: '90deg' }] },
  card: { position: 'absolute', padding: PAD, gap: 6, alignItems: 'center' },
  picture: { overflow: 'hidden' },
  foot: { width: PICTURE, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  arrow: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  backwards: { transform: [{ scaleX: -1 }] },
  middle: { flexShrink: 1, alignItems: 'center', gap: 4 },
  caption: { fontSize: TYPE.subline, textAlign: 'center' },
  dots: { flexDirection: 'row', gap: 4 },
  dot: { width: 6, height: 6, borderRadius: 3 },
});
