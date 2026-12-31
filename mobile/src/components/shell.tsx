import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import {
  AccessibilityInfo,
  ActivityIndicator,
  Animated,
  BackHandler,
  Image,
  Pressable,
  StyleSheet,
  TouchableOpacity,
  View,
} from 'react-native';
import { useT } from '../i18n/I18nContext';
import { FloatingPalette, useAppearance } from '../theme/AppearanceContext';
import { useMotion, usePress } from '../theme/MotionContext';
import { floatShadow, raisedShadow } from '../theme/light';
import { arrivalDelay } from '../theme/motionNative';
import { NUM, TYPE } from '../theme/tokens';
import { askInk, useAsk } from './glim';
import { Glyph, type GlyphName } from './glyphs';
import { InfoTip } from './InfoTip';
import { Text } from './Text';
import { useScreenTop } from '../theme/layout';

// The phone's frame in GlimStone's shape: the app head with the mark, the
// title and the gear, the sub head with its back chevron, the bar of tabs at
// the foot, the action button and its menu, and the toasts. Named as the
// shared design names them (apphead, subhead, nav, fab, toasts), so each can
// be swapped for GlimStone's own.

/** The adaptive icon's foreground, the mark alone without the launcher's tile. */
const MARK = require('../../assets/android-icon-foreground.png');

/** How far a head sits above the usual space under the status bar: its own
 *  56 points already centre the title. */
const HEAD_LIFT = 12;

/** A square button in a head, 44 points for a thumb, with its glyph alone. */
export function HeadIcon({
  glyph,
  label,
  onPress,
  color,
  size = 24,
}: {
  glyph: GlyphName;
  label: string;
  onPress: () => void;
  color?: string;
  size?: number;
}) {
  const { c, corners } = useAppearance();
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      accessibilityLabel={label}
      style={({ pressed }) => [styles.icon, corners.control, pressed && { backgroundColor: c.hover }]}
    >
      <Glyph name={glyph} size={size} color={color ?? c.text} />
    </Pressable>
  );
}

/** The head of a page the tabs lead to: the mark, the page's title, its tools and the gear. */
export function AppHead({
  title,
  sub,
  tools,
  onSettings,
}: {
  title: string;
  /** A short state under the title, such as a connection still being made. */
  sub?: ReactNode;
  tools?: ReactNode;
  onSettings?: () => void;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const top = useScreenTop();
  return (
    <View style={[styles.apphead, { paddingTop: top - HEAD_LIFT, backgroundColor: c.bg }]}>
      <Image source={MARK} style={styles.mark} resizeMode="contain" />
      <View style={styles.headText}>
        <Text style={[styles.appTitle, { color: c.text }]} numberOfLines={2}>
          {title}
        </Text>
        {sub}
      </View>
      <View style={styles.tools}>
        {tools}
        {onSettings && <HeadIcon glyph="gear" label={t('settings.title')} onPress={onSettings} />}
      </View>
    </View>
  );
}

/** The head of a page under another: the way back, the title, an (i) where the
 *  title needs one, and the page's tools. */
export function SubHead({
  title,
  sub,
  warn,
  info,
  tools,
  onBack,
}: {
  title: string;
  /** What the page belongs to, such as the instance whose subscriptions it lists. */
  sub?: string;
  /** Draws `sub` in the warning colour. */
  warn?: boolean;
  info?: string;
  tools?: ReactNode;
  onBack: () => void;
}) {
  const { t } = useT();
  const { c } = useAppearance();
  const top = useScreenTop();
  return (
    <View style={[styles.subhead, { paddingTop: top - HEAD_LIFT, backgroundColor: c.bg }]}>
      <HeadIcon glyph="back" label={t('settings.back')} onPress={onBack} size={20} />
      <View style={styles.subText}>
        <Text style={[styles.subTitle, { color: c.text }]} numberOfLines={2}>
          {title}
        </Text>
        {sub ? (
          <Text style={[styles.subSub, { color: warn ? c.statusWarnText : c.textMuted }]} numberOfLines={2}>
            {sub}
          </Text>
        ) : null}
      </View>
      {info ? <InfoTip text={info} /> : null}
      <View style={styles.tools}>{tools}</View>
    </View>
  );
}

export interface Tab<K extends string> {
  key: K;
  label: string;
  glyph: GlyphName;
  /** What waits there; nothing is drawn at zero. */
  count?: number;
}

/** The bar of tabs at the foot of the screen, each a glyph with its count, its name only spoken. */
export function NavBar<K extends string>({
  tabs,
  current,
  onGo,
}: {
  tabs: Tab<K>[];
  current: K | null;
  onGo: (key: K) => void;
}) {
  const { c, card, dark, light, accent, accentContrast, corners } = useAppearance();
  const inner = { ...corners.card, borderRadius: Math.max(2, corners.card.borderRadius - 3) };
  return (
    <View style={styles.shell}>
      <View
        accessibilityRole="tablist"
        style={[styles.nav, corners.card, { backgroundColor: card.surface, boxShadow: raisedShadow(light, dark) }]}
      >
        {tabs.map((tab) => {
          const on = tab.key === current;
          return (
            <Pressable
              key={tab.key}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              accessibilityLabel={tab.count ? `${tab.label}, ${tab.count}` : tab.label}
              onPress={() => onGo(tab.key)}
              style={({ pressed }) => [
                styles.tab,
                inner,
                on ? { backgroundColor: accent } : pressed && { backgroundColor: c.hover },
              ]}
            >
              <Glyph name={tab.glyph} size={28} color={on ? accentContrast : c.textMuted} />
              {tab.count ? (
                <View style={[styles.cnt, { backgroundColor: c.surface3 }]}>
                  <Text style={[styles.cntText, NUM, { color: c.text }]}>{tab.count}</Text>
                </View>
              ) : null}
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

export interface FabAction {
  label: string;
  glyph: GlyphName;
  onPress: () => unknown;
  /** The question the first press asks, for an action that cannot be taken back. */
  ask?: string;
}

/** One entry of the action column, which asks first where it has a question. */
function FabEntry({ action, place, onDone }: { action: FabAction; place: number; onDone: () => void }) {
  const { c, dark, corners } = useAppearance();
  const { n } = useMotion();
  const rise = useRef(new Animated.Value(n.toast === 0 ? 1 : 0)).current;
  useEffect(() => {
    if (n.toast === 0) return;
    const up = Animated.timing(rise, { toValue: 1, duration: n.toast, delay: arrivalDelay(place, n), useNativeDriver: true });
    up.start();
    return () => up.stop();
  }, [rise, place, n]);
  const question = useAsk();
  const press = usePress();
  const asking = action.ask !== undefined && question.asking;
  const ground = asking ? c.statusFailSolid : c.overlay;
  const ink = asking ? askInk(dark) : c.text;
  const act = () => {
    onDone();
    action.onPress();
  };
  // A question keeps the menu open until the work behind it is done.
  const actAsked = () => Promise.resolve(action.onPress()).finally(onDone);
  return (
    <Animated.View
      style={{
        opacity: rise,
        transform: [{ translateY: rise.interpolate({ inputRange: [0, 1], outputRange: [12, 0] }) }, { scale: press.scale }],
      }}
    >
      <TouchableOpacity
        activeOpacity={0.85}
        accessibilityRole="button"
        accessibilityLabel={asking ? action.ask : action.label}
        onPress={action.ask === undefined ? act : () => question.press(actAsked)}
        disabled={question.running}
        onPressIn={press.onPressIn}
        onPressOut={press.onPressOut}
        style={[styles.fabact, corners.control, { backgroundColor: ground, boxShadow: floatShadow(dark) }]}
      >
        {question.running ? <ActivityIndicator size={20} color={ink} /> : <Glyph name={action.glyph} size={20} color={ink} />}
        <Text style={[styles.fabactText, asking && styles.strong, { color: ink }]}>
          {asking ? action.ask : action.label}
        </Text>
      </TouchableOpacity>
    </Animated.View>
  );
}

/**
 * The action button at the foot of a page. With one action it is that action;
 * with more it opens into a column of buttons over a scrim, the usual one last
 * and so nearest to the finger.
 */
export function Fab({ actions, face = 'add' }: { actions: FabAction[]; face?: GlyphName }) {
  const { t } = useT();
  const { c, dark, accent, accentContrast, corners } = useAppearance();
  const press = usePress();
  const [open, setOpen] = useState(false);
  const single = actions.length === 1 && actions[0].ask === undefined ? actions[0] : null;

  useEffect(() => {
    if (!open) return;
    const back = BackHandler.addEventListener('hardwareBackPress', () => {
      setOpen(false);
      return true;
    });
    return () => back.remove();
  }, [open]);

  if (actions.length === 0) return null;
  return (
    <>
      {open && (
        <Pressable
          style={[StyleSheet.absoluteFill, { backgroundColor: c.scrim }]}
          onPress={() => setOpen(false)}
          accessibilityLabel={t('common.close')}
        />
      )}
      {open && (
        <View style={styles.fabmenu} pointerEvents="box-none">
          <FloatingPalette>
            {actions.map((a, i) => (
              <FabEntry key={a.label} action={a} place={actions.length - 1 - i} onDone={() => setOpen(false)} />
            ))}
          </FloatingPalette>
        </View>
      )}
      <Animated.View style={[styles.fabSpot, { transform: [{ scale: press.scale }] }]}>
        <TouchableOpacity
          activeOpacity={0.85}
          accessibilityRole="button"
          accessibilityLabel={single ? single.label : open ? t('common.close') : t('actions.more')}
          accessibilityState={single ? undefined : { expanded: open }}
          onPress={single ? single.onPress : () => setOpen((o) => !o)}
          onPressIn={press.onPressIn}
          onPressOut={press.onPressOut}
          style={[styles.fab, corners.card, { backgroundColor: accent, boxShadow: floatShadow(dark) }]}
        >
          <Glyph name={single ? single.glyph : open ? 'close' : face} size={24} color={accentContrast} />
        </TouchableOpacity>
      </Animated.View>
    </>
  );
}

/** Room a page leaves at its foot so its last card clears the action button. */
export const FAB_ROOM = 80;

const ToastCtx = createContext<(line: string) => void>(() => {});

/** Says a short line at the foot of the screen for a moment, as a toast. */
export function useToast(): (line: string) => void {
  return useContext(ToastCtx);
}

/** How long a toast stays. */
const TOAST_MS = 2600;

/**
 * Holds the one toast on screen. `bottom` is where the foot of the screen's
 * content is, above the tab bar when one is shown, and `besideFab` keeps the
 * toast clear of the action button.
 */
export function ToastProvider({ bottom, besideFab, children }: { bottom: number; besideFab: boolean; children: ReactNode }) {
  const { c, dark, corners } = useAppearance();
  const { n } = useMotion();
  const [line, setLine] = useState<{ text: string; at: number } | null>(null);
  const v = useRef(new Animated.Value(0)).current;
  const say = useCallback((text: string) => setLine({ text, at: Date.now() }), []);
  useEffect(() => {
    if (!line) return;
    AccessibilityInfo.announceForAccessibility(line.text);
    v.setValue(n.toast === 0 ? 1 : 0);
    if (n.toast > 0) Animated.timing(v, { toValue: 1, duration: n.toast, useNativeDriver: true }).start();
    const id = setTimeout(() => setLine(null), TOAST_MS);
    return () => clearTimeout(id);
  }, [line, v, n.toast]);
  return (
    <ToastCtx.Provider value={say}>
      {children}
      {line && (
        <Animated.View
          pointerEvents="none"
          style={[
            styles.toasts,
            { bottom: bottom + 10, end: besideFab ? 84 : 12 },
            { opacity: v, transform: [{ translateY: v.interpolate({ inputRange: [0, 1], outputRange: [12, 0] }) }] },
          ]}
        >
          <View style={[styles.toast, corners.card, { backgroundColor: c.overlay, boxShadow: floatShadow(dark) }]}>
            <Text style={[styles.toastText, { color: c.text }]}>{line.text}</Text>
          </View>
        </Animated.View>
      )}
    </ToastCtx.Provider>
  );
}

const styles = StyleSheet.create({
  icon: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center', flexShrink: 0 },
  apphead: { minHeight: 56, flexDirection: 'row', alignItems: 'center', gap: 10, paddingStart: 14, paddingEnd: 8, paddingBottom: 4 },
  // The foreground's ink fills the middle of its box, so the box is drawn
  // larger and the margins take its empty edge back: about 36 points of mark.
  mark: { width: 56, height: 56, marginVertical: -10, marginStart: -6, marginEnd: -10 },
  headText: { flex: 1, minWidth: 0 },
  appTitle: { fontSize: 26, lineHeight: 31, fontWeight: '600', letterSpacing: -0.26 },
  subhead: { minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: 4, paddingHorizontal: 8, paddingBottom: 4 },
  subText: { flexShrink: 1, minWidth: 0 },
  subSub: { fontSize: TYPE.subline },
  subTitle: { flexShrink: 1, fontSize: 18, lineHeight: 23, fontWeight: '600', letterSpacing: -0.18 },
  tools: { marginStart: 'auto', flexDirection: 'row', alignItems: 'center' },
  shell: { paddingHorizontal: 8, paddingBottom: 8 },
  // GlimStone's bar: glyphs alone, 28 high, in a strip fixed at 48.
  nav: { flexDirection: 'row', gap: 2, padding: 4, height: 48 },
  tab: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  cnt: {
    position: 'absolute',
    top: 1,
    left: '50%',
    marginLeft: 9,
    minWidth: 16,
    height: 16,
    paddingHorizontal: 4,
    borderRadius: 8,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cntText: { fontSize: 11, lineHeight: 13, fontWeight: '600' },
  fabSpot: { position: 'absolute', end: 16, bottom: 16 },
  fab: { width: 56, height: 56, alignItems: 'center', justifyContent: 'center' },
  fabmenu: { position: 'absolute', start: 16, end: 16, bottom: 82, alignItems: 'flex-end', gap: 10 },
  fabact: { minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: 10, paddingVertical: 8, paddingHorizontal: 16 },
  fabactText: { flexShrink: 1, fontSize: TYPE.body, fontWeight: '500' },
  strong: { fontWeight: '600' },
  toasts: { position: 'absolute', start: 12 },
  toast: { minHeight: 44, paddingVertical: 12, paddingHorizontal: 16, justifyContent: 'center' },
  toastText: { fontSize: TYPE.body },
});
