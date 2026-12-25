// A badge that has something to explain opens its bubble itself, as the default
// instance's star does. An (i) beside it takes width the name on the card needs.
// The card around it is a control only where it opens something: a screen
// reader reads a control as one piece and never reaches the badge inside. What
// went wrong with an instance stands on its card, in the fail ink.
//
// Run by hand and by CI, from mobile/: `node check-badge-hint.mjs`
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const src = join(dirname(fileURLToPath(import.meta.url)), 'src');
const problems = [];
let badges = 0;
for (const file of readdirSync(src, { recursive: true })) {
  if (!file.endsWith('.tsx')) continue;
  const text = readFileSync(join(src, file), 'utf8');
  badges += [...text.matchAll(/<\w*Badge\b/g)].length;
  for (const m of text.matchAll(/<\w*Badge\b[^<>]*\/>\s*(?:\{[^{}<]*)?<InfoTip\b/g)) {
    problems.push(`${file}:${text.slice(0, m.index).split('\n').length}: an (i) stands beside a badge, wrap the badge in Tip`);
  }
}
const anything = new Proxy({}, { get: () => 14 });
const { Conn } = compile(join(src, 'components', 'rows.tsx'), {
  'react-native': { I18nManager: {}, Image: 'Image', Pressable: 'Pressable', StyleSheet: { create: (s) => s }, View: 'View' },
  '../theme/AppearanceContext': { useAppearance: () => ({ c: { statusFailText: 'red' }, card: {}, accent: '#fff', corners: {} }) },
  '../theme/tokens': { NUM: {}, TYPE: anything },
  '../theme/appearance': { contrastOn: () => '#000' },
  '../theme/light': { raisedShadow: () => '' },
  './ButtonRow': { ButtonRow: 'ButtonRow' },
  './glyphs': { Glyph: 'Glyph' },
  './InfoTip': { InfoTip: 'InfoTip' },
  './Text': { Text: 'Text' },
  '../../assets/app-mark.png': 1,
});
const isControl = (props) => mount(() => Conn({ name: 'Firefox', ...props })).shown().elements.some((e) => e.type === 'Pressable');
if (isControl({})) problems.push('a card with nothing to open is a control');
if (!isControl({ onPress: () => {} })) problems.push('a card that opens something is no control');

// A card that failed says why in the fail ink, in up to three lines.
const failed = mount(() => Conn({ name: 'Attic', problem: 'It did not answer.' })).shown().elements.find((e) => e.props.children === 'It did not answer.');
if (failed?.props.numberOfLines !== 3) problems.push('what went wrong does not get three lines on the card');
if (!failed || !failed.props.style.some((s) => s.color === 'red')) problems.push('what went wrong is not in the fail ink');

if (!badges) problems.push('no badge found, so nothing was checked');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`ok: none of the ${badges} badges has an (i) beside it, a card is a control only where it opens something, and it says what went wrong`);
