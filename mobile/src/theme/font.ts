import type { TextStyle } from 'react-native';
import { IBMPlexSans_400Regular } from '@expo-google-fonts/ibm-plex-sans/400Regular';
import { IBMPlexSans_500Medium } from '@expo-google-fonts/ibm-plex-sans/500Medium';
import { IBMPlexSans_600SemiBold } from '@expo-google-fonts/ibm-plex-sans/600SemiBold';
import { NotoSans_400Regular } from '@expo-google-fonts/noto-sans/400Regular';
import { NotoSans_500Medium } from '@expo-google-fonts/noto-sans/500Medium';
import { NotoSans_600SemiBold } from '@expo-google-fonts/noto-sans/600SemiBold';

/**
 * IBM Plex Sans, GlimStone's house font, in the three weights it sets: 400 for
 * running text, 500 for a name or a label that stands out a little, 600 for a
 * heading or a figure. Plex draws Latin, Cyrillic, Greek and Vietnamese.
 *
 * Noto Sans stands in for Hindi, whose Devanagari Plex does not draw. Arabic,
 * Hebrew, Thai and the CJK scripts fall back per character to the system's own
 * font, which on stock Android is Noto as well, the cut tokens.css names for
 * them.
 *
 * A font loaded at runtime is registered on Android under one name and one
 * style, so fontWeight cannot pick a cut out of a family: a weight of 700 or
 * more asks for a bold variant nobody registered and gets the system's bold
 * instead. Every weight is therefore a family of its own, and the Text in
 * components/Text.tsx trades the weight for the family.
 *
 * Imported per weight, since a package root requires every cut and the bundler
 * would ship them all.
 */
const PLEX = [
  { weight: 400, family: 'IBMPlexSans_400Regular', source: IBMPlexSans_400Regular },
  { weight: 500, family: 'IBMPlexSans_500Medium', source: IBMPlexSans_500Medium },
  { weight: 600, family: 'IBMPlexSans_600SemiBold', source: IBMPlexSans_600SemiBold },
];

const NOTO = [
  { weight: 400, family: 'NotoSans_400Regular', source: NotoSans_400Regular },
  { weight: 500, family: 'NotoSans_500Medium', source: NotoSans_500Medium },
  { weight: 600, family: 'NotoSans_600SemiBold', source: NotoSans_600SemiBold },
];

/** The languages whose script Plex does not draw and Noto Sans does. */
const NOTO_LANGUAGES = ['hi'];

/** Bree Serif, which the lock screen sets the app's name in as the web's sign-in page does. */
export const NAME_FONT = 'BreeSerif';

/** The map expo-font's useFonts loads, family name to bundled file. */
export const HOUSE_FONTS: Record<string, number> = {
  ...Object.fromEntries([...PLEX, ...NOTO].map((c) => [c.family, c.source])),
  [NAME_FONT]: require('../../assets/fonts/BreeSerif.ttf'),
};

const NAMED_WEIGHTS: Record<string, number> = {
  thin: 100,
  ultralight: 200,
  light: 300,
  normal: 400,
  regular: 400,
  condensed: 400,
  medium: 500,
  semibold: 600,
  bold: 700,
  condensedBold: 700,
  heavy: 800,
  black: 900,
};

/**
 * The family of the cut nearest to `weight` for the language `lang`, with no
 * weight read as 400. A bold asked for anywhere lands on 600, the strongest of
 * the three.
 */
export function familyFor(weight: TextStyle['fontWeight'], lang = 'en'): string {
  const cuts = NOTO_LANGUAGES.includes(lang) ? NOTO : PLEX;
  const w = weight === undefined ? 400 : typeof weight === 'number' ? weight : (NAMED_WEIGHTS[weight] ?? Number(weight));
  let best = cuts[0];
  for (const c of cuts) if (Math.abs(c.weight - w) < Math.abs(best.weight - w)) best = c;
  return best.family;
}
