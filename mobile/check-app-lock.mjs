// The app lock closes the app on a cold start and when it comes back after a
// while in the background, and never while the phone's own unlock dialog is the
// thing that sent it there.
//
// The time away is the phone's own, which setting its clock back does not
// shorten. Android draws the app's last screen before the app hears that it is
// back, so the windows are covered natively until the lock is up.
//
// src/lock/lockDecision.ts imports nothing at run time, so node strips its
// types and these checks call the real function. useAppLock.ts is mounted with
// stand-ins, and so is the provider of the app's words, which the phone's dialog
// waits for.
//
// Run by hand and by CI, from mobile/: `node check-app-lock.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const { AWAY_MS, shouldLockOnReturn } = await import(
  pathToFileURL(join(here, 'src', 'lock', 'lockDecision.ts')).href
);

const problems = [];
const expect = (what, got, want) => {
  if (JSON.stringify(got) !== JSON.stringify(want)) problems.push(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};

const base = { enabled: true, asking: false, leftAt: 1_000, now: 1_000 + AWAY_MS + 1 };

expect('a long absence locks', shouldLockOnReturn(base), true);
expect('a short glance does not lock', shouldLockOnReturn({ ...base, now: 1_000 + AWAY_MS }), false);
expect('a switched-off lock never locks', shouldLockOnReturn({ ...base, enabled: false }), false);
expect('the unlock dialog sending the app away does not lock it again', shouldLockOnReturn({ ...base, asking: true }), false);
expect('a start that was never left does not lock here', shouldLockOnReturn({ ...base, leftAt: null }), false);

{
  let running = 5_000;
  let heard;
  let given = true;
  let asked = 0;
  let uncovered = 0;
  const armed = [];
  const { useAppLock } = compile(join(here, 'src', 'lock', 'useAppLock.ts'), {
    'react-native': { AppState: { addEventListener: (_type, f) => ((heard = f), { remove() {} }) } },
    '../../modules/app-lock': {
      KnightAppLock: {
        confirm: async () => (asked++, given),
        hideContent() {},
        elapsed: () => running,
        coverAfter: (ms, colour) => void armed.push([ms, colour]),
        uncover: () => void uncovered++,
      },
    },
    './lockDecision': { AWAY_MS, shouldLockOnReturn },
    './lockSetting': { useAppLockSetting: () => ({ ready: true, enabled: true }) },
  });
  const away = async (ms) => {
    heard('background');
    running += ms;
    heard('active');
    await view.settle();
  };
  let lock;
  let worded = false;
  const view = mount(() => ((lock = useAppLock('', '', '#1c1917', worded)), null));
  expect('nothing covers the windows on return while the lock is up', armed.at(-1), [0, '#1c1917']);
  await view.settle();
  expect('nobody is asked before the words are there', asked, 0);
  worded = true;
  await view.settle();
  expect('the phone’s own lock opens the app', lock.locked, false);
  const [after, colour] = armed.at(-1);
  expect('the windows are covered on return in the ground’s colour', colour, '#1c1917');
  expect('no later than the lock closes', after > 0 && after < AWAY_MS, true);
  const first = lock.turn;

  uncovered = 0;
  await away(AWAY_MS);
  expect('a short glance brings the app back uncovered', [lock.locked, uncovered > 0], [false, true]);

  given = false;
  uncovered = 0;
  const wall = Date.now;
  Date.now = () => wall() - 24 * 60 * 60 * 1000;
  await away(AWAY_MS + 1);
  Date.now = wall;
  expect('a clock set back does not shorten the absence', lock.locked, true);
  expect('the windows stay covered under the lock', uncovered, 0);
  expect('each lock has a turn of its own', lock.turn > first, true);

  asked = 0;
  await away(1_000);
  expect('coming back to a closed lock soon leaves the asking to its button', asked, 0);
  await away(AWAY_MS + 1);
  expect('coming back to it late asks by itself', asked, 1);

  given = true;
  lock.unlock();
  await view.settle();
  expect('unlocking takes the cover off', [lock.locked, uncovered > 0], [false, true]);
}

for (const [what, stored, load, want] of [
  ['the language of the phone', async () => null, async (code) => ({ in: code }), ['de', 'de']],
  ['the language picked in the app', async () => 'fr', async (code) => ({ in: code }), ['fr', 'fr']],
  ['English where the words fail to load', async () => null, async () => Promise.reject(new Error('gone')), ['de', 'en']],
  ['the language of the phone where the picked one cannot be read', async () => Promise.reject(new Error('gone')), async (code) => ({ in: code }), ['de', 'de']],
]) {
  const { I18nProvider } = compile(join(here, 'src', 'i18n', 'I18nContext.tsx'), {
    'expo-localization': { getLocales: () => [{ languageCode: 'de' }] },
    './en': { en: { in: 'en' } },
    './index': { AVAILABLE: ['en', 'de', 'fr'], load, loaded: () => undefined },
    './bidi': { isolate: (s) => s, setRightToLeft() {} },
    './catalogue': { LANGUAGES: [] },
    '../storage/languagePreference': { getLanguageOverride: stored, setLanguageOverride: async () => {} },
  });
  const seen = [];
  const view = mount(() => {
    const { value } = I18nProvider({ children: null }).props;
    if (value.worded) seen.push([value.lang, value.t('in')]);
    return null;
  });
  expect(`${what} is not there at once`, seen, []);
  await view.settle();
  expect(`${what} is what the dialog is worded in`, [seen[0], seen.at(-1)], [want, want]);
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log('app lock: ok');
