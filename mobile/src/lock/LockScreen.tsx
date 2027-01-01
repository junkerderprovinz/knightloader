import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import {
  Animated,
  BackHandler,
  Easing,
  Image,
  Modal,
  StyleSheet,
  View,
  useWindowDimensions,
  type GestureResponderEvent,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { KnightAppLock } from '../../modules/app-lock';
import { LockPicture, type LockPictureRef } from '../../modules/lock-picture';
import { GlimButton } from '../components/glim';
import { Text } from '../components/Text';
import { useT } from '../i18n/I18nContext';
import { useAppearance } from '../theme/AppearanceContext';
import { useMotion, useShake } from '../theme/MotionContext';
import { NAME_FONT } from '../theme/font';
import { raisedShadow } from '../theme/light';
import { TYPE } from '../theme/tokens';
import type { LockScene } from './lockScene';
import type { AppLock } from './useAppLock';

/**
 * The screen over a locked app (GlimStone, "The lock screen of a phone app").
 * With the lock on it is a window of its own, since an open sheet is one too
 * and would stay in reach above a view. The app itself is covered as well, so
 * a start shows nothing of it before the switch and the picture are read.
 */
export function LockScreen({ lock: { locked, on, turn, unlock } }: { lock: AppLock }) {
  const { c, lockScene } = useAppearance();
  // The window outlasts the lock while its picture opens the way.
  const [up, setUp] = useState(false);
  useEffect(() => {
    if (locked && on) setUp(true);
  }, [locked, on]);
  const gone = useCallback(() => setUp(false), []);
  return (
    <>
      {locked && <View style={[StyleSheet.absoluteFill, { backgroundColor: c.bg }]} />}
      {on && lockScene && (locked || up) && (
        <Modal
          key={turn}
          visible
          transparent
          statusBarTranslucent
          navigationBarTranslucent
          animationType="none"
          onRequestClose={BackHandler.exitApp}
        >
          <LockPage scene={lockScene} locked={locked} onUnlock={unlock} onGone={gone} />
        </Modal>
      )}
    </>
  );
}

/** From this width on the form stands beside the picture, as in SignInStage.kt. */
const WIDE = 700;

const OUT = Easing.bezier(0.16, 1, 0.3, 1);

/** The plain card's logo after a refusal, GlimStone's REFUSED and its times in milliseconds. */
const RED = { colour: 'rgb(226, 44, 46)', share: 0.8, full: 90, until: 500, gone: 900 };

function LockPage({
  scene,
  locked,
  onUnlock,
  onGone,
}: {
  scene: LockScene;
  locked: boolean;
  onUnlock: () => void;
  /** Once nothing of the screen is left over the app. */
  onGone: () => void;
}) {
  const { c, corners, dark, light } = useAppearance();
  const { t } = useT();
  const reach = useMotion().n.signinReach;
  const { style: refusal, shake } = useShake();
  const { width } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const drawn = useRef<LockPictureRef>(null);
  const shown = useRef(new Animated.Value(1)).current;
  const red = useRef(new Animated.Value(0)).current;

  useEffect(() => {
    if (locked) return;
    let mine = true;
    const gone = () => {
      if (mine) onGone();
    };
    Animated.timing(shown, { toValue: 0, duration: reach ? 300 : 0, easing: OUT, useNativeDriver: true }).start();
    if (drawn.current) drawn.current.leave().then(gone, gone);
    else gone();
    return () => {
      mine = false;
    };
  }, [locked, reach, shown, onGone]);

  useEffect(() => {
    const heard = KnightAppLock?.addListener('onRefused', () => {
      void drawn.current?.refuse();
      shake();
      if (scene !== 'plain' || !reach) return;
      // A second refusal starts from the red in sight.
      Animated.sequence([
        Animated.timing(red, { toValue: RED.share, duration: RED.full, easing: Easing.linear, useNativeDriver: true }),
        Animated.timing(red, { toValue: 0, delay: RED.until - RED.full, duration: RED.gone - RED.until, easing: Easing.linear, useNativeDriver: true }),
      ]).start();
    });
    return () => heard?.remove();
  }, [shake, scene, reach, red]);

  const name = (align: 'left' | 'center') => (
    <Text
      numberOfLines={1}
      adjustsFontSizeToFit
      minimumFontScale={20 / 43}
      // Larger than this it would push the button off a low window.
      maxFontSizeMultiplier={1.3}
      accessibilityRole="header"
      style={[styles.name, { color: c.text, textAlign: align }]}
    >
      KnightLoader
    </Text>
  );
  const line = (align: 'left' | 'center') => (
    <Text style={[styles.line, { color: c.textSub, textAlign: align }]}>{t('lock.title')}</Text>
  );
  const button = (
    <GlimButton
      label={t('lock.unlock')}
      onPress={() => {
        void drawn.current?.strike();
        onUnlock();
      }}
    />
  );

  if (scene === 'plain') {
    return (
      <View style={[StyleSheet.absoluteFill, styles.plain, { backgroundColor: c.bg }]}>
        <Animated.View
          style={[styles.card, corners.card, { backgroundColor: c.surface, boxShadow: raisedShadow(light, dark) }, refusal]}
        >
          <View style={styles.logo}>
            <Image source={require('../../assets/android-icon-foreground.png')} style={styles.logoImage} />
            <Animated.Image
              source={require('../../assets/android-icon-foreground.png')}
              style={[styles.logoImage, styles.logoRed, { opacity: red }]}
            />
          </View>
          {name('center')}
          {line('center')}
          {button}
        </Animated.View>
      </View>
    );
  }

  const follow = (e: GestureResponderEvent) => void drawn.current?.point(e.nativeEvent.pageX, e.nativeEvent.pageY);
  const lift = () => void drawn.current?.lift();
  const wide = width >= WIDE;
  const align = wide ? 'left' : 'center';
  return (
    <View
      style={[StyleSheet.absoluteFill, styles.page]}
      pointerEvents={locked ? 'auto' : 'none'}
      onTouchStart={follow}
      onTouchMove={follow}
      onTouchEnd={lift}
      onTouchCancel={lift}
    >
      <LockPicture ref={drawn} style={StyleSheet.absoluteFill} scene={scene} dark={dark} ground={c.bg} reach={reach} />
      <Animated.View
        style={[
          StyleSheet.absoluteFill,
          { paddingTop: insets.top + EDGE, paddingBottom: insets.bottom + EDGE, opacity: shown },
          wide ? [styles.beside, { paddingRight: width * 0.09 }] : styles.under,
          { transform: [{ translateY: shown.interpolate({ inputRange: [0, 1], outputRange: [14, 0] }) }] },
        ]}
      >
        <Animated.View
          style={[{ width: wide ? Math.min(368, Math.max(272, width * 0.28)) : Math.min(468, width) - 2 * EDGE }, refusal]}
          onLayout={({ nativeEvent: { layout } }) => void drawn.current?.form(layout.x, layout.y)}
        >
          <Rise order={0} still={!reach}>
            {name(align)}
          </Rise>
          <Rise order={1} still={!reach}>
            {line(align)}
          </Rise>
          <Rise order={2} still={!reach}>
            {button}
          </Rise>
        </Animated.View>
      </Animated.View>
    </View>
  );
}

/** One part of the form, which comes up after the one before it as the screen opens. */
function Rise({ order, still, children }: { order: number; still: boolean; children: ReactNode }) {
  const up = useRef(new Animated.Value(still ? 1 : 0)).current;
  useEffect(() => {
    Animated.timing(up, { toValue: 1, duration: 700, delay: 350 + order * 70, easing: OUT, useNativeDriver: true }).start();
  }, [up, order]);
  return (
    <Animated.View style={{ opacity: up, transform: [{ translateY: up.interpolate({ inputRange: [0, 1], outputRange: [18, 0] }) }] }}>
      {children}
    </Animated.View>
  );
}

const EDGE = 24;

const styles = StyleSheet.create({
  // The picture stands on the left in every language, so the form keeps to the right.
  page: { direction: 'ltr' },
  beside: { justifyContent: 'center', alignItems: 'flex-end' },
  under: { justifyContent: 'flex-end', alignItems: 'center' },
  // Android cuts a letter off at its line, and the serif reaches below a line
  // of its own height. The margin takes the extra room back.
  name: { fontFamily: NAME_FONT, fontSize: 43, lineHeight: 59, marginBottom: -14, includeFontPadding: false },
  line: { fontSize: TYPE.body, lineHeight: 20, marginTop: 16, marginBottom: 20 },
  plain: { alignItems: 'center', justifyContent: 'center', padding: EDGE },
  card: { width: '100%', maxWidth: 384, padding: EDGE },
  // The launcher icon leaves a third of its canvas empty around the shield.
  logo: { height: 96, marginBottom: 16, alignItems: 'center', justifyContent: 'center' },
  logoImage: { width: 156, height: 156 },
  logoRed: { position: 'absolute', tintColor: RED.colour },
});
