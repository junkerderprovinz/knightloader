// The picture over the locked app is this phone's own choice: it is stored
// here, no instance changes it, and a settings backup carries it. The logo, its
// middle and its colours are the ones the web's sign-in page draws with, and
// GlimStone's order, default and motion figures hold here too.
//
// src/theme/AppearanceContext.tsx is mounted with stand-ins. The modules it
// computes with are the real ones.
//
// Run by hand and by CI, from mobile/: `node check-lock-picture.mjs`
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...path) => join(here, 'src', ...path);
const read = (...path) => readFileSync(join(here, ...path), 'utf8').replaceAll('\r\n', '\n');

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const lockScene = compile(src('lock', 'lockScene.ts'), {});
const discoLoop = compile(src('theme', 'discoLoop.ts'), {});
const accentSource = compile(src('theme', 'accentSource.ts'), {});
const appearance = compile(src('theme', 'appearance.ts'), {
  './accentSource': accentSource,
  './discoLoop': discoLoop,
  './contrast': compile(src('theme', 'contrast.ts'), {}),
});

function start(stored = {}) {
  const store = new Map(Object.entries(stored));
  const AsyncStorage = {
    getItem: async (k) => store.get(k) ?? null,
    setItem: async (k, v) => void store.set(k, v),
    removeItem: async (k) => void store.delete(k),
  };
  const { AppearanceProvider, storedLook } = compile(src('theme', 'AppearanceContext.tsx'), {
    'react-native': { useColorScheme: () => 'dark', Appearance: { setColorScheme() {} } },
    '@react-native-async-storage/async-storage': { __esModule: true, default: AsyncStorage },
    './appearance': appearance,
    './accentSource': accentSource,
    './discoLoop': discoLoop,
    './MotionContext': { useMotion: () => ({ chosen: 'subtle', reduced: false }) },
    '../api/speedUnit': { takeSpeedUnit() {} },
    '../lock/lockScene': lockScene,
    './systemAccent': { useSystemTones: () => undefined, watchSystemAccent: () => () => {} },
    './tokens': { TYPE: {}, cornersFor: () => ({}), glyphFor: () => '', inkFor: () => '', paletteFor: (look) => ({ look }) },
  });
  const view = mount(() => AppearanceProvider({ children: null }));
  return { view, now: () => view.shown().elements[0].props.value, store, storedLook };
}

const KEY = 'knightloader-lock-scene';

expect('the pictures come in GlimStone’s order', lockScene.LOCK_SCENES, ['plain', 'paper', 'grains', 'glass']);

{
  const { view, now, store } = start();
  expect('no picture is named before the stored one is read', now().lockScene, undefined);
  await view.settle();
  expect('a phone nobody chose a picture on shows the grains', now().lockScene, 'grains');
  now().setLockScene('glass');
  await view.settle();
  expect('a choice shows at once', now().lockScene, 'glass');
  expect('and is stored on the phone', store.get(KEY), 'glass');
  now().setInstanceAppearance({ light: 'glow' });
  now().followInstance();
  await view.settle();
  expect('following the instance leaves it alone', now().lockScene, 'glass');
}
{
  const { view, now, storedLook } = start({ [KEY]: 'paper' });
  await view.settle();
  expect('the stored picture comes back', now().lockScene, 'paper');
  expect('the backup from the settings carries it', now().filedLook.lockScene, 'paper');
  expect('and so does the one made in the background', (await storedLook()).lockScene, 'paper');
  now().restoreLook({ look: {}, shelf: null, disco: false, oled: false, lockScene: 'plain' });
  await view.settle();
  expect('a restore brings the filed picture', now().lockScene, 'plain');
  now().restoreLook({ look: {}, shelf: null, disco: false, oled: false, lockScene: '' });
  await view.settle();
  expect('a backup from before the pictures brings the grains', now().lockScene, 'grains');
}
{
  const { view, now } = start({ [KEY]: 'marble' });
  await view.settle();
  expect('a name nobody draws shows the grains', now().lockScene, 'grains');
}

{
  const web = read('..', 'web', 'src', 'lib', 'signInPicture.ts');
  const kotlin = read('modules', 'lock-picture', 'android', 'src', 'main', 'java', 'design', 'halleluja', 'knightloader', 'lockpicture', 'LockMark.kt');
  const logo = ['modules', 'lock-picture', 'android', 'src', 'main', 'res', 'raw', 'logo.svg'];
  expect(`${logo.join('/')} is a copy of web/src/assets/logo.svg`, read(...logo) === read('..', 'web', 'src', 'assets', 'logo.svg'), true);
  expect('the web still numbers the logo’s groups the way LockMark.kt does', web.includes('.replace(/^ {6}<g>/gm, () => `<g data-sheet="${part++ ? 2 : 1}">`)'), true);
  const colours = (text) => [...text.matchAll(/#[0-9a-f]{6}/g)].map(([c]) => c);
  expect('the five colours are the web’s', colours(kotlin), colours(web.match(/colours: \[.*\]/)[0]));
  const middle = web.match(/middle: \[([\d.]+), ([\d.]+)\]/).slice(1).map(Number);
  expect('the middle of the logo is the web’s', kotlin.match(/MIDDLE = ([\d.]+)f to ([\d.]+)f/)?.slice(1).map(Number), middle);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('lock picture: ok');
