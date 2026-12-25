import type { ReactNode } from 'react';
import { I18nManager, Image, Pressable, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { contrastOn } from '../theme/appearance';
import { raisedShadow } from '../theme/light';
import { NUM, TYPE } from '../theme/tokens';
import { ButtonRow } from './ButtonRow';
import { Glyph, type GlyphName } from './glyphs';
import { InfoTip } from './InfoTip';
import { Text } from './Text';

const APP_MARK = require('../../assets/app-mark.png');

// GlimStone's list parts for the phone, under the names the shared design
// gives them (row, tile, chev, navtile, sqtile, pill, conn), so each can be
// swapped for GlimStone's own once it has them.

/** The chevron at the end of a row that opens something, pointing the way
 *  reading goes. */
export function Chev({ color, size = 16 }: { color?: string; size?: number }) {
  const { c } = useAppearance();
  return (
    <View style={!I18nManager.isRTL && styles.forward}>
      <Glyph name="back" size={size} color={color ?? c.textMuted} />
    </View>
  );
}

/** The square at the start of a row: a glyph in the accent on its soft
 *  wash, or a brand's own mark on a neutral ground. */
export function Tile({ glyph, mark }: { glyph?: GlyphName; mark?: ReactNode }) {
  const { c, accentSoft, accentGlyph, corners } = useAppearance();
  return (
    <View style={[styles.tile, corners.control, { backgroundColor: mark ? c.tileRest : accentSoft }]}>
      {mark ?? (glyph && <Glyph name={glyph} size={22} color={accentGlyph} />)}
    </View>
  );
}

/**
 * One line of a list: a tile, the name with a sub line under it, something at
 * the end such as a badge, and a chevron when the row opens something. The row
 * reaches 8 points past the card's padding on either side, so its pressed
 * ground has room while its text lines up with the card's.
 */
export function Row({
  tile,
  name,
  sub,
  end,
  info,
  onPress,
  chev = !!onPress,
  style,
}: {
  tile?: ReactNode;
  name: string;
  sub?: ReactNode;
  end?: ReactNode;
  /** An (i) beside the name, only where the name does not say it all. */
  info?: string;
  onPress?: () => void;
  chev?: boolean;
  style?: StyleProp<ViewStyle>;
}) {
  const { c, corners } = useAppearance();
  return (
    <Pressable
      disabled={!onPress}
      onPress={onPress}
      accessibilityRole={onPress ? 'button' : undefined}
      style={({ pressed }) => [styles.row, corners.control, pressed && { backgroundColor: c.hover }, style]}
    >
      {tile}
      <View style={styles.tx}>
        <View style={styles.nmLine}>
          <Text style={[styles.nm, { color: c.text }]}>{name}</Text>
          {info ? <InfoTip text={info} /> : null}
        </View>
        {typeof sub === 'string' ? <Text style={[styles.sb, NUM, { color: c.textSub }]}>{sub}</Text> : sub}
      </View>
      {end}
      {chev && <Chev />}
    </Pressable>
  );
}

/** Rows stacked with the small gap GlimStone keeps between them. */
export function RowList({ children }: { children: ReactNode }) {
  return <View style={styles.list}>{children}</View>;
}

/** A count on a tile, filled with the accent, or quiet for one that asks for nothing. */
export function Pill({ n, quiet }: { n: number; quiet?: boolean }) {
  const { c, accent, accentContrast, corners } = useAppearance();
  return (
    <View style={[styles.pill, corners.pill, { backgroundColor: quiet ? c.surface3 : accent }]}>
      <Text style={[styles.pillText, NUM, { color: quiet ? c.text : accentContrast }]}>{n}</Text>
    </View>
  );
}

/** A page of the settings, opened from the settings' own first page. */
export function NavTile({
  glyph,
  label,
  end,
  onPress,
}: {
  glyph: GlyphName;
  label: string;
  end?: ReactNode;
  onPress: () => void;
}) {
  const { c, card, dark, light, accentGlyph, corners } = useAppearance();
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      accessibilityLabel={label}
      style={({ pressed }) => [
        styles.navtile,
        corners.card,
        { backgroundColor: pressed ? c.hover : card.surface, boxShadow: raisedShadow(light, dark) },
      ]}
    >
      <Glyph name={glyph} size={20} color={accentGlyph} />
      <Text style={[styles.navLabel, { color: c.text }]} numberOfLines={2}>
        {label}
      </Text>
      {end}
      <Chev />
    </Pressable>
  );
}

/**
 * The card of a member of the group, instance, phone and extension alike: a
 * strip with the app's mark in one ink, as a connected service wears its own,
 * then the name with its state, a few lines of facts, what went wrong and the
 * card's buttons at the foot. It lies on the section card that gathers them.
 */
export function Conn({
  fill,
  name,
  end,
  lines,
  problem,
  acts,
  onPress,
  style,
}: {
  /** The strip's colour, the accent without one. */
  fill?: string;
  name: string;
  end?: ReactNode;
  lines?: ReactNode;
  problem?: string;
  acts?: ReactNode;
  onPress?: () => void;
  style?: StyleProp<ViewStyle>;
}) {
  const { c, card, accent, corners } = useAppearance();
  const body = (
    <>
      <View style={[styles.strip, { backgroundColor: fill ?? accent }]}>
        <Image source={APP_MARK} style={styles.appMark} tintColor={contrastOn(fill ?? accent)} resizeMode="contain" />
      </View>
      <View style={[styles.cbody, !lines && !problem && !acts && styles.nameOnly]}>
        <View style={styles.chead}>
          <Text style={[styles.cname, { color: c.text }]} numberOfLines={1}>
            {name}
          </Text>
          {end}
        </View>
        {lines}
        {problem ? (
          <Text style={[styles.problem, { color: c.statusFailText }]} numberOfLines={3}>
            {problem}
          </Text>
        ) : null}
        {acts ? <ButtonRow style={styles.cacts}>{acts}</ButtonRow> : null}
      </View>
    </>
  );
  // A screen reader takes a pressable card as one piece, so a card with nothing
  // to open is a plain view and its badges stay reachable.
  if (!onPress) return <View style={[styles.conn, corners.control, { backgroundColor: card.surface2 }, style]}>{body}</View>;
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      style={({ pressed }) => [styles.conn, corners.control, { backgroundColor: pressed ? card.surface3 : card.surface2 }, style]}
    >
      {body}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  forward: { transform: [{ scaleX: -1 }] },
  tile: { width: 40, height: 40, alignItems: 'center', justifyContent: 'center', flexShrink: 0 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 56, padding: 8, marginHorizontal: -8 },
  tx: { flex: 1, minWidth: 0 },
  nmLine: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  nm: { fontSize: TYPE.body, lineHeight: 19, fontWeight: '500', flexShrink: 1 },
  sb: { fontSize: TYPE.subline, lineHeight: 18 },
  list: { gap: 2 },
  pill: { minWidth: 22, height: 22, paddingHorizontal: 6, alignItems: 'center', justifyContent: 'center' },
  pillText: { fontSize: TYPE.meta, fontWeight: '600' },
  navtile: { flexDirection: 'row', alignItems: 'center', gap: 14, minHeight: 48, paddingStart: 16, paddingEnd: 12 },
  navLabel: { flex: 1, minWidth: 0, fontSize: TYPE.body, fontWeight: '500' },
  conn: { flexGrow: 1, flexDirection: 'row', minHeight: 132, overflow: 'hidden' },
  strip: { width: 72, alignItems: 'center', justifyContent: 'center', flexShrink: 0 },
  appMark: { width: 37, height: 48 },
  cbody: { flex: 1, minWidth: 0, paddingVertical: 12, paddingStart: 14, paddingEnd: 12, gap: 5 },
  nameOnly: { justifyContent: 'center' },
  // The badges go under a name they leave no room for.
  chead: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: 8, rowGap: 4 },
  cname: { flexShrink: 1, fontSize: TYPE.body, fontWeight: '500' },
  problem: { fontSize: TYPE.subline, lineHeight: 18 },
  cacts: { marginTop: 'auto', paddingTop: 4 },
});
