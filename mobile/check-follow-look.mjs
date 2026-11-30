// The phone takes the light, the glyph style and the layout from the instance
// the way it takes the shape: while it follows, the instance's values show,
// a pick here takes the axis over, and the follow switch puts the phone's own
// values away and brings them back.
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
const appearance = compile(theme('appearance.ts'), {
  './discoLoop': discoLoop,
  './contrast': compile(theme('contrast.ts'), {}),
});

function start(stored = {}) {
  const store = new Map(Object.entries(stored));
  const AsyncStorage = {
    getItem: async (k) => store.get(k) ?? null,
    setItem: async (k, v) => void store.set(k, v),
    removeItem: async (k) => void store.delete(k),
  };
  const { AppearanceProvider } = compile(theme('AppearanceContext.tsx'), {
    'react-native': { useColorScheme: () => 'dark' },
    '@react-native-async-storage/async-storage': { __esModule: true, default: AsyncStorage },
    './appearance': appearance,
    './accentSource': compile(theme('accentSource.ts'), {}),
    './discoLoop': discoLoop,
    './MotionContext': { useMotion: () => ({ chosen: 'subtle', reduced: false }) },
    './systemAccent': { useSystemTones: () => undefined, watchSystemAccent: () => () => {} },
    './tokens': { TYPE: {}, cornersFor: () => ({}), inkFor: () => '', paletteFor: (look) => ({ look }) },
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

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('the phone follows the instance light, glyph style and layout');
