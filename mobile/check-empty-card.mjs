// An empty card holds its picture, its title and its buttons (GlimStone, "Empty
// states"). The buttons stand under the state at the card's end, on a phone and
// on a tablet.
//
// A row of buttons stays on one line while it can (GlimStone, "Button rows"),
// and a button that asks before it removes something keeps its question, with
// a spinner, until the work it started is done.
//
// The check renders EmptyState and GlimButton from src/components/glim.tsx and
// ButtonRow.tsx on stand-ins for React Native and the theme.
//
// Run by hand and by CI, from mobile/: `node check-empty-card.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const component = (name) => join(here, 'src', 'components', name);
const fit = await import(pathToFileURL(component('buttonFit.ts')).href);
const flatten = (s) => Object.assign({}, ...[s].flat(Infinity).filter(Boolean));
const rowParts = compile(component('ButtonRow.tsx'), {
  'react-native': { StyleSheet: { create: (s) => s }, View: 'View' },
  './buttonFit': fit,
});

let width = 360;
const anything = new Proxy({}, { get: () => 14 });
const { EmptyState, GlimButton } = compile(component('glim.tsx'), {
  'react-native': {
    ActivityIndicator: 'ActivityIndicator',
    Animated: { Value: class {}, View: 'Animated.View' },
    I18nManager: { isRTL: false },
    Modal: 'Modal',
    Pressable: 'Pressable',
    StyleSheet: { create: (s) => s, flatten },
    TouchableOpacity: 'TouchableOpacity',
    View: 'View',
    useWindowDimensions: () => ({ width, height: 800, scale: 1, fontScale: 1 }),
  },
  '../theme/AppearanceContext': {
    CardPalette: 'CardPalette',
    WindowPalette: 'WindowPalette',
    useAppearance: () => ({
      c: { textMuted: '#888', statusFailSolid: 'red', disabledWash: 'grey', quiet: 'quiet' },
      card: { surface: '#222' },
      corners: { card: {}, pill: {} },
      rainbow: {},
      hueAt: () => undefined,
    }),
  },
  '../theme/MotionContext': { settle: () => {}, useMotion: () => ({ motion: 'on' }), usePress: () => ({}) },
  '../theme/light': { accentLight: () => '', controlShadow: () => '', raisedShadow: () => '' },
  '../theme/tokens': { BRAND: {}, BTN_H_KEY: 40, TYPE: anything, glyphFor: () => '#000' },
  '../theme/appearance': { contrastOn: () => '#000', valid: () => true },
  '../theme/contrast': { lightnessOf: () => 0.5 },
  '../i18n/I18nContext': { useT: () => ({ t: (k) => k }) },
  './InfoTip': { InfoTip: 'InfoTip', Tip: 'Tip' },
  './IconBadge': { Check: 'Check', boxForInk: (n) => n },
  './glyphs': { Glyph: 'Glyph' },
  './Moving': { Arrive: 'Arrive', NoArrival: 'NoArrival' },
  './Text': { Text: 'Text' },
  '../pictures/EmptyPicture': { EmptyPicture: 'EmptyPicture' },
  './ButtonRow': rowParts,
  './buttonFit': fit,
  './wellForm': { SEGMENT_PAD: 6, WELL_GAP: 2, WELL_PAD: 3, segmentFlex: () => ({}), wellForm: () => 'even' },
});

const isTitle = (e) => e.type === 'Text';
const add = { type: 'GlimButton', props: { label: 'Add' } };
for (width of [360, 800]) {
  const els = mount(() => EmptyState({ art: 'server', title: 'Nothing saved yet.', foot: add })).shown().elements;
  const at = (type) => els.findIndex((e) => e.type === type);
  const foot = els.find((e) => e.type === rowParts.ButtonRow);
  expect(`at ${width} the buttons stand in a row`, foot?.props.children, add);
  expect('the picture comes first, then the title, then the buttons', at('EmptyPicture') < els.findIndex(isTitle) && els.findIndex(isTitle) < at('GlimButton'), true);
}
const row = mount(() => rowParts.ButtonRow({ children: add })).shown().elements.find((e) => e.type === 'View');
expect('a row lines its buttons up at the end', flatten(row.props.style).justifyContent, 'flex-end');

const glyphed = mount(() => EmptyState({ glyph: () => 'glyph', art: 'server', title: 'Nothing saved yet.' })).shown();
expect('a picture takes the glyph\'s place', glyphed.words.includes('glyph'), false);

// button rows
const two = [
  { word: 100, glyph: 18 },
  { word: 100, glyph: 18 },
];
const need = (at) => two.reduce((sum, b) => sum + fit.buttonWidth(b, at), fit.ROW_GAP);
expect('a row with room keeps its normal size', fit.buttonRowFit(two, need('roomy')), 'roomy');
expect('then the buttons move closer together', fit.buttonRowFit(two, need('roomy') - 1), 'tight');
expect('then they drop their glyphs', fit.buttonRowFit(two, need('tight') - 1), 'words');
expect('and only then they wrap, at their normal size', fit.buttonRowFit(two, need('words') - 1), 'roomy');
expect('a question with room stands beside the others', fit.questionCovers([two[0]], two[1], need('roomy'), 'roomy'), false);
expect('a longer one covers the row', fit.questionCovers([two[0]], { word: 200, glyph: 18 }, need('roomy'), 'roomy'), true);

const button = (props) => () => GlimButton({ label: 'Remove', icon: () => 'glyph', onPress: () => {}, ...props });
const inRow = rowParts.ButtonRowContext;
inRow.value = { fit: 'words', over: null, report: () => {} };
expect('a button in a row without room for glyphs shows its word', mount(button()).shown().words.includes('glyph'), false);
inRow.value = null;
expect('and a button on its own keeps its glyph', mount(button()).shown().words.includes('glyph'), true);
expect('a button explains itself with an (i) on it', mount(button({ hint: 'Why.' })).shown().elements.some((e) => e.type === 'InfoTip'), true);

// a question before removing
let finish;
let removed = 0;
const asks = mount(
  button({
    ask: 'Really remove?',
    onPress: () => {
      removed++;
      return new Promise((done) => (finish = done));
    },
  }),
);
const tap = async () => {
  asks.shown().elements[0].props.onPress();
  await asks.settle();
};
const face = () => {
  const { elements } = asks.shown();
  const spins = elements.some((e) => e.type === 'ActivityIndicator');
  return [elements[0].props.accessibilityLabel, removed, spins, elements[0].props.disabled];
};
await tap();
expect('the first press asks', face(), ['Really remove?', 0, false, false]);
await tap();
expect('the second acts and keeps the question while the work runs', face(), ['Really remove?', 1, true, true]);
expect('in the question\'s red', flatten(asks.shown().elements[0].props.style).backgroundColor, 'red');
finish();
await asks.settle();
expect('and the button settles back once it is done', face(), ['Remove', 1, false, false]);
asks.unmount();

if (problems.length) {
  console.error('An empty card and its buttons:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: an empty card holds a picture, a title and its buttons at the end, a row stays on one line while it can, and a question stays until its work is done');
