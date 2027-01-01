// The lock screen: nothing of the app shows while it is locked, the picture
// stands in a window above any open sheet, and once the phone's lock is open
// the picture opens the way while the app under it takes the touches.
//
// src/lock/LockScreen.tsx is mounted with stand-ins, and the picture's native
// side is one that records what it is told.
//
// Run by hand and by CI, from mobile/: `node check-lock-screen.mjs`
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

let scene;
let width = 390;
let reach = 1;
let refused;
let shakes = 0;
let exits = 0;
const timings = [];
const value = (v) => ({ v, interpolate: () => v });

const { LockScreen } = compile(join(here, 'src', 'lock', 'LockScreen.tsx'), {
  'react-native': {
    Animated: {
      View: 'Animated.View',
      Image: 'Animated.Image',
      Value: function Value(v) {
        return value(v);
      },
      timing: (_v, config) => ({ start: () => void timings.push(config) }),
      sequence: (parts) => ({ start: () => parts.forEach((p) => p.start()) }),
    },
    BackHandler: { exitApp: () => void exits++ },
    Easing: { bezier: () => 'curve' },
    Image: 'Image',
    Modal: 'Modal',
    StyleSheet: { create: (s) => s, absoluteFill: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0 } },
    View: 'View',
    useWindowDimensions: () => ({ width, height: 800 }),
  },
  'react-native-safe-area-context': { useSafeAreaInsets: () => ({ top: 24, bottom: 16 }) },
  '../../assets/android-icon-foreground.png': 1,
  '../../modules/app-lock': {
    KnightAppLock: { addListener: (name, f) => ((refused = name === 'onRefused' ? f : refused), { remove: () => (refused = undefined) }) },
  },
  '../../modules/lock-picture': { LockPicture: 'LockPicture' },
  '../components/glim': { GlimButton: 'GlimButton' },
  '../components/Text': { Text: 'Text' },
  '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
  '../theme/AppearanceContext': {
    useAppearance: () => ({ c: { bg: '#1c1917', surface: '#292524', text: '#fff', textSub: '#ddd' }, corners: { card: {} }, dark: true, light: 'edge', lockScene: scene }),
  },
  '../theme/MotionContext': {
    useMotion: () => ({ n: { signinReach: reach } }),
    useShake: () => ({ style: { transform: [], opacity: 1 }, shake: () => void shakes++ }),
  },
  '../theme/font': { NAME_FONT: 'BreeSerif' },
  '../theme/light': { raisedShadow: () => '' },
  '../theme/tokens': { TYPE: { body: 15 } },
});

const of = (view, type) => view.shown().elements.filter((e) => e.type === type);
const flat = (style) => Object.assign({}, ...[style].flat(Infinity).filter(Boolean));
const grounds = (view) => of(view, 'View').filter((e) => flat(e.props.style).backgroundColor === '#1c1917' && flat(e.props.style).position === 'absolute').length;

/** The lock's page as the window hands it its props, with a picture that records its orders. */
function openPage(props) {
  const told = [];
  let gone;
  const order = (name) => (...args) => (told.push([name, ...args]), Promise.resolve());
  const drawn = { ...Object.fromEntries(['form', 'point', 'lift', 'strike', 'refuse'].map((n) => [n, order(n)])), leave: () => (told.push(['leave']), new Promise((r) => (gone = r))) };
  const view = mount(() => props.type(props.props));
  const picture = () => of(view, 'LockPicture')[0];
  if (picture()) picture().props.ref.current = drawn;
  return { view, told, picture, gone: () => gone() };
}

function lockScreen(lock) {
  const state = { locked: true, on: true, turn: 0, unlock() {}, ...lock };
  const view = mount(() => LockScreen({ lock: state }));
  const page = () => view.shown().elements.find((e) => typeof e.type === 'function');
  return { state, view, page };
}

scene = 'grains';
{
  const { view } = lockScreen({ on: false });
  expect('a start shows the ground until the switch is read', [grounds(view), of(view, 'Modal').length], [1, 0]);
}
{
  const { state, view } = lockScreen({ locked: false, on: false });
  await view.settle();
  state.on = true;
  await view.settle();
  expect('switching the lock on in the settings locks nothing yet', [grounds(view), of(view, 'Modal').length], [0, 0]);
}
{
  scene = undefined;
  const { view, page } = lockScreen();
  expect('no picture comes up before the chosen one is known', [grounds(view), page()], [1, undefined]);
  scene = 'glass';
}
{
  let asked = 0;
  const { state, view, page } = lockScreen({ unlock: () => void asked++ });
  await view.settle();
  const window = of(view, 'Modal')[0];
  expect('the lock is a window above an open sheet, and the app under it is covered', [grounds(view), window?.props.visible], [1, true]);
  expect('that window reaches under both system bars', [window.props.statusBarTranslucent, window.props.navigationBarTranslucent], [true, true]);
  window.props.onRequestClose();
  expect('Back leaves the app', exits, 1);

  const el = page();
  const props = { type: el.type, props: { ...el.props } };
  const open = openPage(props);
  await open.view.settle();
  const drawing = open.picture().props;
  expect('the picture is the chosen one, in the page’s colours', [drawing.scene, drawing.dark, drawing.ground, drawing.reach], ['glass', true, '#1c1917', 1]);
  expect('it carries the name, one line and one button', open.view.shown().words, ['KnightLoader', 'lock.title', 'lock.unlock']);
  const name = of(open.view, 'Text')[0].props;
  expect('the name stays on one line in the house’s serif', [name.numberOfLines, name.adjustsFontSizeToFit, flat(name.style).fontFamily], [1, true, 'BreeSerif']);
  const form = open.view.shown().elements.find((e) => e.props.onLayout);
  form.props.onLayout({ nativeEvent: { layout: { x: 24, y: 512 } } });
  expect('the picture hears where the name begins', open.told.at(-1), ['form', 24, 512]);

  const surface = open.view.shown().elements[0].props;
  surface.onTouchStart({ nativeEvent: { pageX: 100, pageY: 200 } });
  surface.onTouchMove({ nativeEvent: { pageX: 110, pageY: 210 } });
  surface.onTouchEnd();
  expect('a finger reaches the picture', open.told.slice(-3), [['point', 100, 200], ['point', 110, 210], ['lift']]);
  of(open.view, 'GlimButton')[0].props.onPress();
  expect('the button sends its wave and asks again', [open.told.at(-1), asked], [['strike'], 1]);
  refused();
  expect('a finger the phone does not know is refused', [open.told.at(-1), shakes], [['refuse'], 1]);

  state.locked = false;
  await view.settle();
  expect('the open lock uncovers the app under its window', [grounds(view), of(view, 'Modal').length], [0, 1]);
  timings.length = 0;
  props.props = page().props;
  await open.view.settle();
  expect('the picture opens', open.told.at(-1), ['leave']);
  expect('the form fades over 300 ms and takes no touches', [timings.map((t) => [t.toValue, t.duration]), open.view.shown().elements[0].props.pointerEvents], [[[0, 300]], 'none']);
  open.gone();
  await view.settle();
  expect('when the picture is gone the window goes', of(view, 'Modal').length, 0);

  Object.assign(state, { locked: true, turn: 1 });
  await view.settle();
  expect('the next lock is up again', [grounds(view), of(view, 'Modal').length], [1, 1]);
}
{
  const { state, view, page } = lockScreen();
  await view.settle();
  const el = page();
  const props = { type: el.type, props: el.props };
  const open = openPage(props);
  state.locked = false;
  await view.settle();
  props.props = page().props;
  await open.view.settle();
  Object.assign(state, { locked: true, turn: 1 });
  await view.settle();
  open.view.unmount();
  open.gone();
  state.locked = false;
  await view.settle();
  expect('a lock that closed over an opening picture keeps its own window', of(view, 'Modal').length, 1);
}
{
  reach = 0;
  const { page } = lockScreen();
  timings.length = 0;
  const el = page();
  const props = { type: el.type, props: { ...el.props } };
  const open = openPage(props);
  expect('with motion off the picture stands still', open.picture().props.reach, 0);
  props.props = { ...props.props, locked: false };
  await open.view.settle();
  expect('and the form is gone at once', timings.filter((t) => t.toValue === 0).map((t) => t.duration), [0]);
  reach = 1;
}
{
  width = 800;
  const { page } = lockScreen();
  const open = openPage(page());
  const beside = open.view.shown().elements.find((e) => flat(e.props.style).justifyContent === 'center');
  expect('a wide window has the form to the right of the picture in every language', [flat(open.view.shown().elements[0].props.style).direction, flat(beside?.props.style).alignItems], ['ltr', 'flex-end']);
  width = 390;
}
{
  scene = 'plain';
  const { state, view, page } = lockScreen();
  await view.settle();
  const el = page();
  const props = { type: el.type, props: el.props };
  const open = openPage(props);
  expect('the plain screen is a card of the app’s own', [of(open.view, 'LockPicture').length, open.view.shown().words], [0, ['KnightLoader', 'lock.title', 'lock.unlock']]);
  const red = flat(of(open.view, 'Animated.Image')[0]?.props.style);
  expect('a red copy lies unseen over the logo', [red.tintColor, red.opacity?.v], ['rgb(226, 44, 46)', 0]);
  await open.view.settle();
  shakes = 0;
  timings.length = 0;
  refused();
  expect('it shakes at a refusal', shakes, 1);
  expect('and its logo is red from 90 to 500 ms, gone at 900', timings.map((t) => [t.toValue, t.delay ?? 0, t.duration]), [[0.8, 0, 90], [0, 410, 400]]);
  state.locked = false;
  await view.settle();
  props.props = page().props;
  await open.view.settle();
  await view.settle();
  expect('and goes at once', of(view, 'Modal').length, 0);
}
{
  reach = 0;
  const open = openPage(lockScreen().page());
  await open.view.settle();
  timings.length = 0;
  refused();
  expect('with motion off the logo keeps its colours', timings, []);
  reach = 1;
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('lock screen: ok');
