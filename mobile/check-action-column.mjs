// A page's action button opens into a column of its choices, each a button of
// its own that rises after the one below it.
//
// Run by hand and by CI, from mobile/: `node check-action-column.mjs`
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

const motion = compile(join(here, 'src', 'theme', 'motionNative.ts'), {});
let level = 'wild';
let back = null;
const timed = [];
const { Fab } = compile(join(here, 'src', 'components', 'shell.tsx'), {
  'react-native': {
    AccessibilityInfo: {},
    ActivityIndicator: 'ActivityIndicator',
    Animated: {
      View: 'Animated.View',
      Value: function Value(at) {
        this.at = at;
        this.setValue = (v) => void (this.at = v);
        this.interpolate = () => 0;
      },
      timing: (value, { toValue, duration, delay }) => ({ start: () => void timed.push([toValue, duration, delay]), stop() {} }),
    },
    BackHandler: {
      addEventListener: (_, f) => {
        back = f;
        return { remove: () => void (back = null) };
      },
    },
    Image: 'Image',
    Pressable: 'Pressable',
    StyleSheet: { create: (s) => s, absoluteFill: {} },
    TouchableOpacity: 'TouchableOpacity',
    View: 'View',
  },
  '../../assets/android-icon-foreground.png': 1,
  '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
  '../theme/AppearanceContext': {
    FloatingPalette: 'FloatingPalette',
    useAppearance: () => ({ c: { overlay: 'overlay' }, corners: { control: {}, card: {} }, accent: 'accent', accentContrast: 'ink', dark: true }),
  },
  '../theme/MotionContext': {
    useMotion: () => ({ n: motion.NATIVE_MOTION[level] }),
    usePress: () => ({ scale: 1 }),
  },
  '../theme/motionNative': motion,
  '../theme/light': { floatShadow: () => 'float', raisedShadow: () => '' },
  '../theme/tokens': { NUM: {}, TYPE: { body: 14 } },
  '../theme/layout': { useScreenTop: () => 0 },
  './glim': { askInk: () => 'ink', useAsk: () => ({ asking: false, running: false, press: () => {} }) },
  './glyphs': { Glyph: 'Glyph' },
  './InfoTip': { InfoTip: 'InfoTip' },
  './Text': { Text: 'Text' },
});

const did = [];
const actions = ['pin', 'trash', 'add'].map((glyph) => ({ label: glyph, glyph, onPress: () => did.push(glyph) }));
const entriesOf = (shown) => shown.elements.filter((e) => typeof e.type === 'function').map((e) => ({ view: mount(() => e.type(e.props)), props: e.props }));
const flat = (style) => Object.assign({}, ...[style].flat(3).filter(Boolean));

async function opened() {
  const page = mount(() => Fab({ actions }));
  const button = () => page.shown().elements.filter((e) => e.type === 'TouchableOpacity').at(-1);
  button().props.onPress();
  await page.settle();
  return { page, button };
}

{
  const { page } = await opened();
  timed.length = 0;
  const entries = entriesOf(page.shown());
  expect('the column holds the choices, the usual one nearest to the button', entries.map((e) => e.props.action.label), ['pin', 'trash', 'add']);
  const buttons = entries.map((e) => e.view.shown().elements.find((x) => x.type === 'TouchableOpacity'));
  expect('each is 48 high on the raised surface', buttons.map((b) => [flat(b.props.style).minHeight, flat(b.props.style).backgroundColor, flat(b.props.style).boxShadow]), Array(3).fill([48, 'overlay', 'float']));
  expect('each shows its glyph at 20', entries.map((e) => e.view.shown().elements.find((x) => x.type === 'Glyph').props.size), [20, 20, 20]);
  const column = page.shown().elements.find((e) => flat(e.props.style).gap === 10);
  expect('they stand 10 apart', column !== undefined, true);
  expect('the nearest rises first', timed.map(([, , delay]) => delay), [130, 65, 0]);
}

{
  const { page, button } = await opened();
  button().props.onPress();
  await page.settle();
  expect('a second press closes the column', entriesOf(page.shown()).length, 0);
}
{
  const { page } = await opened();
  back();
  await page.settle();
  expect('Back closes it', entriesOf(page.shown()).length, 0);
}
{
  const { page } = await opened();
  page.shown().elements.find((e) => e.type === 'Pressable').props.onPress();
  await page.settle();
  expect('a touch beside it closes it', entriesOf(page.shown()).length, 0);
}
{
  const { page } = await opened();
  entriesOf(page.shown())[2].view.shown().elements.find((x) => x.type === 'TouchableOpacity').props.onPress();
  await page.settle();
  expect('a choice is carried out', did, ['add']);
  expect('and closes it', entriesOf(page.shown()).length, 0);
}

level = 'off';
{
  const { page } = await opened();
  timed.length = 0;
  entriesOf(page.shown());
  expect('without motion they stand at once', timed, []);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('action column: ok');
