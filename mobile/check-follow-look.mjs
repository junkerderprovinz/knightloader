// The phone takes the light, the glyph style, the layout and the ground tone
// from the instance the way it takes the shape: while it follows, the
// instance's values show, a pick here takes the axis over, and the follow
// switch puts the phone's own values away and brings them back.
//
// src/theme/AppearanceContext.tsx is mounted with stand-ins. The modules it
// computes with are the real ones.
//
// Run by hand and by CI, from mobile/: `node check-follow-look.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const theme = (file) => join(here, 'src', 'theme', file);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const discoLoop = compile(theme('discoLoop.ts'), {});
const accentSource = compile(theme('accentSource.ts'), {});
const appearance = compile(theme('appearance.ts'), {
  './accentSource': accentSource,
  './discoLoop': discoLoop,
  './contrast': compile(theme('contrast.ts'), {}),
});

const speedUnits = [];
const deviceLooks = [];

function start(stored = {}) {
  const store = new Map(Object.entries(stored));
  const AsyncStorage = {
    getItem: async (k) => store.get(k) ?? null,
    setItem: async (k, v) => void store.set(k, v),
    removeItem: async (k) => void store.delete(k),
  };
  const { AppearanceProvider } = compile(theme('AppearanceContext.tsx'), {
    'react-native': { useColorScheme: () => 'dark', Appearance: { setColorScheme: (look) => void deviceLooks.push(look) } },
    '@react-native-async-storage/async-storage': { __esModule: true, default: AsyncStorage },
    './appearance': appearance,
    './accentSource': accentSource,
    './discoLoop': discoLoop,
    './MotionContext': { useMotion: () => ({ chosen: 'subtle', reduced: false }) },
    '../lock/lockScene': compile(join(here, 'src', 'lock', 'lockScene.ts'), {}),
    '../api/speedUnit': { takeSpeedUnit: (unit) => void speedUnits.push(unit) },
    './systemAccent': { useSystemTones: () => undefined, watchSystemAccent: () => () => {} },
    './tokens': { TYPE: {}, cornersFor: () => ({}), glyphFor: () => '', inkFor: () => '', paletteFor: (look) => ({ look }) },
  });
  const view = mount(() => AppearanceProvider({ children: null }));
  const now = () => view.shown().elements[0].props.value;
  const look = () => [now().light, now().glyphs, now().layout];
  return { view, now, look, store };
}

const glowing = { light: 'glow', glyphs: 'line', layout: 'flat' };

{
  const { view, now, look } = start();
  await view.settle();
  expect('with no instance GlimStone draws edge, filled, cards', look(), ['edge', 'filled', 'cards']);
  now().setInstanceAppearance(glowing);
  await view.settle();
  expect('while following, the instance look shows', look(), ['glow', 'line', 'flat']);
  now().setInstanceAppearance({ ...glowing, speedUnit: 'bits' });
  now().setInstanceAppearance(undefined);
  await view.settle();
  expect('the unit for speeds is the instance\'s, and stays while it cannot be reached', speedUnits, [undefined, 'bits']);
  now().setInstanceAppearance({ light: 'neon', glyphs: 'bold', layout: 'grid' });
  await view.settle();
  expect('an instance value nobody offers draws the default', look(), ['edge', 'filled', 'cards']);
}

{
  const { view, now, look, store } = start();
  now().setInstanceAppearance(glowing);
  await view.settle();
  now().setLight('off');
  await view.settle();
  expect('a pick here wins over the instance', look(), ['off', 'line', 'flat']);
  expect('and the switch shows the look as set here', now().overridden.light, true);
  expect('the pick is stored with the other overrides', JSON.parse(store.get('glim-appearance-override') ?? '{}').light, 'off');

  now().followInstance();
  await view.settle();
  expect('following again wears the instance look', look(), ['glow', 'line', 'flat']);
  expect('and nothing is set here any more', now().overridden.light, false);
  now().snapshotAsLocal();
  await view.settle();
  expect("leaving it brings the phone's own light back", look(), ['off', 'line', 'flat']);
}

{
  const { view, now, look } = start();
  now().setInstanceAppearance(glowing);
  await view.settle();
  now().snapshotAsLocal();
  await view.settle();
  now().setInstanceAppearance({ light: 'edge', glyphs: 'filled', layout: 'cards' });
  await view.settle();
  expect('a phone that stops following keeps the look it wore', look(), ['glow', 'line', 'flat']);
}

{
  const { view, now, look } = start({ 'glim-appearance-override': JSON.stringify({ light: 'stone', glyphs: 'bold', layout: 'flat' }) });
  now().setInstanceAppearance(glowing);
  await view.settle();
  expect('a stored light and layout are kept, an unknown glyph style follows the instance', look(), ['stone', 'line', 'flat']);
}

{
  const { view, now } = start();
  const tone = () => [now().tone, now().toneStrength];
  await view.settle();
  expect('with no instance the stone follows the accent at the soft strength', tone(), [null, 'soft']);
  now().setInstanceAppearance({ tone: '#1D99F3', toneStrength: 'strong' });
  await view.settle();
  expect('while following, the instance tone shows', tone(), ['#1D99F3', 'strong']);
  now().setInstanceAppearance({ tone: 'blue', toneStrength: 'loud' });
  await view.settle();
  expect('an instance tone that is no colour follows the accent', tone(), [null, 'soft']);
  now().setInstanceAppearance({ tone: '#1D99F3', toneStrength: 'strong' });
  now().setToneStrength('neutral');
  await view.settle();
  expect('a strength picked here wins over the instance', tone(), ['#1D99F3', 'neutral']);
  now().setTone('#FF8389');
  await view.settle();
  expect('so does a tone', tone(), ['#FF8389', 'neutral']);
  expect('and the switch shows the look as set here', now().overridden.tone, true);
  now().setTone(undefined);
  await view.settle();
  expect('following the accent is a choice here too', tone(), [null, 'neutral']);
  now().followInstance();
  await view.settle();
  expect('following again wears the instance tone', tone(), ['#1D99F3', 'strong']);
  now().snapshotAsLocal();
  await view.settle();
  expect("leaving it brings the phone's own tone back", tone(), [null, 'neutral']);
}

{
  deviceLooks.length = 0;
  const { view, now } = start({ 'glim-appearance-override': JSON.stringify({ theme: 'light' }) });
  await view.settle();
  now().setTheme('dark');
  await view.settle();
  now().setTheme(undefined);
  await view.settle();
  expect("Android's own surfaces wear the chosen look, or the phone's", deviceLooks, ['auto', 'light', 'dark', 'auto']);
}

{
  const seeded = (rainbowSeed) => appearance.rainbowFromSettings({ rainbow: true, rainbowRotate: true, rainbowSeed });
  expect('a seed below zero still gives every row a colour', appearance.rainbowAt(seeded(-1), 0), appearance.rainbowAt(seeded(7), 0));
  expect('and one past the palette', appearance.rainbowAt(seeded(-8001), 3), appearance.rainbowAt(seeded(7), 3));
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('the phone follows the instance light, glyph style, layout and ground tone');
