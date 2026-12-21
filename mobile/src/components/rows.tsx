import type { ReactNode } from 'react';
import { I18nManager, Pressable, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';
import { useAppearance } from '../theme/AppearanceContext';
import { raisedShadow } from '../theme/light';
import { NUM, TYPE } from '../theme/tokens';
import { Glyph, type GlyphName } from './glyphs';
import { InfoTip } from './InfoTip';
import { Text } from './Text';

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

/** The square at the start of a row: a glyph in the accent's ink on its soft
 *  wash, or a brand's own mark on a neutral ground. */
export function Tile({ glyph, mark }: { glyph?: GlyphName; mark?: ReactNode }) {
  const { c, accentSoft, accentInk, corners } = useAppearance();
  return (
    <View style={[styles.tile, corners.control, { backgroundColor: mark ? c.tileRest : accentSoft }]}>
      {mark ?? (glyph && <Glyph name={glyph} size={22} color={accentInk} />)}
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
  const { c, card, dark, light, accentInk, corners } = useAppearance();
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
      <Glyph name={glyph} size={20} color={accentInk} />
      <Text style={[styles.navLabel, { color: c.text }]} numberOfLines={2}>
        {label}
      </Text>
      {end}
      <Chev />
    </Pressable>
  );
}

/** The settings' tiles in a row, each taking an equal share of it. */
export function Squares({ children }: { children: ReactNode }) {
  return <View style={styles.squares}>{children}</View>;
}

/** A square tile for a part of the app reached often, with its count in the corner. */
export function SqTile({
  glyph,
  label,
  count,
  onPress,
}: {
  glyph: GlyphName;
  label: string;
  count?: ReactNode;
  onPress: () => void;
}) {
  const { c, card, dark, light, accentInk, corners } = useAppearance();
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      accessibilityLabel={label}
      style={({ pressed }) => [
        styles.sqtile,
        corners.card,
        { backgroundColor: pressed ? c.hover : card.surface, boxShadow: raisedShadow(light, dark) },
      ]}
    >
      {count ? <View style={styles.sqCount}>{count}</View> : null}
      <Glyph name={glyph} size={24} color={accentInk} />
      <Text style={[styles.sqLabel, { color: c.text }]} numberOfLines={2}>
        {label}
      </Text>
    </Pressable>
  );
}

/**
 * The card of a connected service, which an instance wears too: a strip in the
 * service's colour with its mark, then the name with its state, a few lines of
 * facts and the card's buttons at the foot.
 */
export function Conn({
  mark,
  fill,
  name,
  end,
  lines,
  acts,
  onPress,
  style,
}: {
  mark: ReactNode;
  /** The strip's colour; the accent's when the service has none. */
  fill?: string;
  name: string;
  end?: ReactNode;
  lines?: ReactNode;
  acts?: ReactNode;
  onPress?: () => void;
  style?: StyleProp<ViewStyle>;
}) {
  const { c, card, accent, corners } = useAppearance();
  return (
    <Pressable
      disabled={!onPress}
      onPress={onPress}
      accessibilityRole={onPress ? 'button' : undefined}
      style={({ pressed }) => [styles.conn, corners.pill, { backgroundColor: pressed ? card.surface3 : card.surface2 }, style]}
    >
      <View style={[styles.strip, { backgroundColor: fill ?? accent }]}>{mark}</View>
      <View style={styles.cbody}>
        <View style={styles.chead}>
          <Text style={[styles.cname, { color: c.text }]} numberOfLines={1}>
            {name}
          </Text>
          {end}
        </View>
        {lines}
        {acts ? <View style={styles.cacts}>{acts}</View> : null}
      </View>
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
  squares: { flexDirection: 'row', gap: 10 },
  sqtile: { flex: 1, height: 96, alignItems: 'center', justifyContent: 'center', gap: 8, paddingHorizontal: 8 },
  sqCount: { position: 'absolute', top: 6, end: 6 },
  sqLabel: { fontSize: TYPE.subline, fontWeight: '500', textAlign: 'center' },
  conn: { flexDirection: 'row', minHeight: 132, overflow: 'hidden' },
  strip: { width: 72, alignItems: 'center', justifyContent: 'center', flexShrink: 0 },
  cbody: { flex: 1, minWidth: 0, paddingVertical: 12, paddingStart: 14, paddingEnd: 12, gap: 5 },
  chead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8 },
  cname: { flexShrink: 1, fontSize: TYPE.body, fontWeight: '500' },
  cacts: { flexDirection: 'row', justifyContent: 'flex-end', flexWrap: 'wrap', gap: 6, marginTop: 'auto', paddingTop: 4 },
});
