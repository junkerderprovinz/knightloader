// The lock screen's picture is picked in one field on the Appearance page. It
// opens on a large upright picture that stays open while the arrows step
// through the four, and that never leaves the window.
//
// src/components/underField.ts imports nothing at run time, so node strips its
// types and these checks call the real function. LockSceneChoice.tsx is
// mounted with stand-ins.
//
// Run by hand and by CI, from mobile/: `node check-lock-choice.mjs`
import { readFileSync } from 'node:fs';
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

const { underField } = compile(join(here, 'src', 'components', 'underField.ts'), {});

const tall = { width: 390, top: 24, bottom: 820 };
const size = { w: 248, h: 402 };
const field = (y, x = 206) => ({ x, y, w: 168, h: 36 });
expect('it opens under the field and ends where the field ends', underField(field(200), size, tall, false), { left: 126, top: 244 });
expect('from the right it starts where the field starts', underField(field(200, 16), size, tall, true), { left: 16, top: 244 });
expect('without room below it opens above', underField(field(600), size, tall, false), { left: 126, top: 190 });
const low = { width: 800, top: 24, bottom: 360 };
const small = { w: 248, h: 300 };
expect('in a low window it stands beside the field', underField(field(160, 600), small, low, false), { left: 344, top: 32 });
expect('and on its other side from the right', underField(field(160, 32), small, low, true), { left: 208, top: 32 });
expect('without room beside it either it stays inside the window', underField(field(300), size, { width: 390, top: 24, bottom: 600 }, false), { left: 126, top: 117 });
expect('it keeps 8 from the edges', underField(field(100, 100), { w: 380, h: 200 }, { width: 390, top: 24, bottom: 820 }, false), { left: 8, top: 144 });

let window = { width: 390, height: 844 };
const picked = [];
const { LockSceneChoice, pictureSize } = compile(join(here, 'src', 'components', 'LockSceneChoice.tsx'), {
  'react-native': {
    Animated: {
      View: 'Animated.View',
      Value: function Value(v) {
        return { v };
      },
      timing: (value, { toValue }) => ({ start: () => void (value.v = toValue) }),
    },
    I18nManager: { isRTL: false },
    Modal: 'Modal',
    Pressable: 'Pressable',
    StyleSheet: { create: (s) => s, absoluteFill: {} },
    View: 'View',
    useWindowDimensions: () => window,
  },
  'react-native-safe-area-context': { useSafeAreaInsets: () => ({ top: 24, bottom: 24 }) },
  '../../modules/lock-picture': { LockStill: 'LockStill' },
  '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
  '../lock/lockScene': compile(join(here, 'src', 'lock', 'lockScene.ts'), {}),
  '../theme/AppearanceContext': {
    useAppearance: () => ({ c: {}, corners: { control: {}, card: {} }, accent: '#e6bc59', dark: true, lockScene: 'grains', setLockScene: (s) => picked.push(s) }),
  },
  '../theme/MotionContext': { useMotion: () => ({ motion: 'subtle' }) },
  '../theme/light': { floatShadow: () => '' },
  '../theme/tokens': { TYPE: { body: 14, subline: 13 } },
  './FieldRows': { FieldRows: 'FieldRows' },
  './Text': { Text: 'Text' },
  './glyphs': { Glyph: 'Glyph' },
  './rows': { Chev: 'Chev' },
  './underField': { underField },
});

expect('the picture stands upright at its full size', pictureSize(844), { width: 224, height: 322 });
expect('a low window shrinks it in the same proportion', pictureSize(360), { width: 173, height: 248 });

{
  const view = mount(() => LockSceneChoice());
  const row = view.shown().elements.find((e) => e.type === 'FieldRows').props.fields[0];
  expect('the field is named and explained', [row.label, row.info], ['settings.lockScene', 'settings.lockSceneHint']);
  const trigger = row.field.type === 'Pressable' ? row.field : row.field.props.children[0];
  expect('it says which picture is chosen', trigger.props.accessibilityLabel, 'settings.lockScene: settings.lockScene.grains');
  expect('nothing is open at first', view.shown().elements.some((e) => typeof e.type === 'function' && e.type.name === 'Pictures'), false);
  trigger.props.ref.current = { measureInWindow: (f) => f(206, 200, 168, 36) };
  trigger.props.onPress();
  await view.settle();
  const el = view.shown().elements.find((e) => typeof e.type === 'function' && e.type.name === 'Pictures');
  const open = mount(() => el.type(el.props));
  const arrows = () => open.shown().elements.filter((e) => e.type === 'Pressable' && e.props.accessibilityLabel);
  expect('each arrow is named after the picture it leads to', arrows().map((a) => a.props.accessibilityLabel), ['settings.lockScene.paper', 'settings.lockScene.glass']);
  arrows()[1].props.onPress();
  await view.settle();
  expect('a step is kept at once', picked, ['glass']);
  expect('and the picture stays open', view.shown().elements.some((e) => typeof e.type === 'function' && e.type.name === 'Pictures'), true);
  const last = mount(() => el.type({ ...el.props, value: 'glass' }));
  expect('the last leads on to the first', last.shown().elements.filter((e) => e.type === 'Pressable' && e.props.accessibilityLabel).map((a) => a.props.accessibilityLabel), ['settings.lockScene.grains', 'settings.lockScene.plain']);
  expect('all four pictures are ready to show', open.shown().elements.filter((e) => e.type === 'LockStill').map((e) => e.props.scene), ['plain', 'paper', 'grains', 'glass']);
  open.shown().elements.find((e) => e.type === 'Modal').props.onRequestClose();
  await view.settle();
  expect('Back closes it', view.shown().elements.some((e) => typeof e.type === 'function' && e.type.name === 'Pictures'), false);
}

{
  const screen = readFileSync(join(here, 'src', 'screens', 'SettingsScreen.tsx'), 'utf8');
  const at = (text) => screen.indexOf(text);
  const choice = at('<LockSceneChoice />');
  expect('the field stands on the Appearance page, over the switch that follows the instance', at("page === 'appearance'") < choice && choice < at("t('settings.followInstance')"), true);
  expect('the lock’s switch stays with this device', at("page === 'pairing'") < at("name={t('settings.appLock')}"), true);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('lock choice: ok');
