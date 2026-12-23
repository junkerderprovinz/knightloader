// An empty card's buttons stand in a foot row under its empty state
// (GlimStone, "Empty states"). On a phone the two stack, so a long title never
// runs into a button, and the buttons stand in the middle under the title they
// belong to. From a tablet's width the state fills a block 120 tall with its
// glyph and title in the middle and the foot in the bottom corner, so every
// empty card stands as tall as the next. A picture takes the glyph's place.
//
// The check renders EmptyState from src/components/glim.tsx on stand-ins for
// React Native and the theme, at a phone's width and a tablet's.
//
// Run by hand and by CI, from mobile/: `node check-empty-card.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

let width = 360;
const anything = new Proxy({}, { get: () => 14 });
const { EmptyState } = compile(join(here, 'src', 'components', 'glim.tsx'), {
  'react-native': {
    ActivityIndicator: 'ActivityIndicator',
    Animated: { Value: class {}, View: 'Animated.View' },
    I18nManager: { isRTL: false },
    Modal: 'Modal',
    Pressable: 'Pressable',
    StyleSheet: { create: (s) => s, flatten: (s) => Object.assign({}, ...[s].flat(Infinity).filter(Boolean)) },
    TouchableOpacity: 'TouchableOpacity',
    View: 'View',
    useWindowDimensions: () => ({ width, height: 800, scale: 1, fontScale: 1 }),
  },
  '../theme/AppearanceContext': {
    CardPalette: 'CardPalette',
    WindowPalette: 'WindowPalette',
    useAppearance: () => ({ c: { textMuted: '#888' }, card: { surface: '#222' }, corners: { card: {} } }),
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
  './wellForm': { SEGMENT_PAD: 6, WELL_GAP: 2, WELL_PAD: 3, segmentFlex: () => ({}), wellForm: () => 'even' },
});

const flat = (s) => Object.assign({}, ...[s].flat(Infinity).filter(Boolean));
const holds = (node, pred) =>
  [node?.props?.children].flat(Infinity).some((c) => c && typeof c === 'object' && (pred(c) || holds(c, pred)));
const isTitle = (e) => e.type === 'Text';
const add = { type: 'GlimButton', props: { label: 'Add' } };
const card = () => mount(() => EmptyState({ glyph: () => 'glyph', title: 'Nothing saved yet.', foot: add })).shown();

const parts = (shown) => {
  const els = shown.elements;
  const title = els.findIndex((e) => e.type === 'Text');
  const button = els.findIndex((e) => e.type === 'GlimButton');
  // The foot is the View that holds the button.
  const foot = els.findLast((e, i) => e.type === 'View' && i < button && holds(e, (c) => c === add));
  const state = els.findLast((e, i) => e.type === 'View' && i < title && holds(e, isTitle));
  return { title, button, foot: flat(foot?.props.style), state: flat(state?.props.style) };
};

const phone = parts(card());
expect('on a phone the button comes after the title', phone.button > phone.title, true);
expect('in a row of its own under the state', phone.foot.position, undefined);
expect('in the middle of that row', [phone.foot.flexDirection, phone.foot.justifyContent], ['row', 'center']);
expect('and the state keeps its compact height', phone.state.minHeight, 58);

width = 800;
const tablet = parts(card());
expect('on a tablet the state fills a block 120 tall', tablet.state.minHeight, 120);
expect('with the foot in its bottom corner', [tablet.foot.position, tablet.foot.bottom, tablet.foot.justifyContent], ['absolute', 0, 'flex-end']);

const plain = mount(() => EmptyState({ title: 'Nothing here.', nested: true })).shown();
const nestedState = flat(plain.elements.findLast((e) => e.type === 'View' && holds(e, isTitle))?.props.style);
expect('a nested state that fills its card is as tall on a tablet', nestedState.minHeight, 120);

const pictured = mount(() => EmptyState({ glyph: () => 'glyph', art: 'server', title: 'Nothing saved yet.', foot: add })).shown();
const picture = pictured.elements.filter((e) => e.type === 'EmptyPicture');
expect('a picture stands in the glyph\'s place', [picture.map((e) => e.props.kind), pictured.words.includes('glyph')], [['server'], false]);
expect('above the title', pictured.elements.indexOf(picture[0]) < pictured.elements.findIndex(isTitle), true);

if (problems.length) {
  console.error('An empty card:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Empty card: the foot stacks in the middle under the state on a phone, stands in its corner on a tablet, and a picture takes the glyph\'s place.');
