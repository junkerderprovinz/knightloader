// An empty card on the phone shows the picture the web interface shows for the
// same place, drawn from the same kit in the same colours.
//
//   kit       src/pictures/kit.ts is what copy-kit.mjs makes of the web's kit
//             folder today, so a piece redrawn there reaches the app.
//   drawings  The kinds and their drawings are the web's emptyArt.tsx, word
//             for word, and every piece and group they name is in the kit.
//   frame     Every piece stands inside the 200 by 150 picture box: on
//             Android an svg clips at its own frame.
//   colours   Every role of the palette is a colour on the light, dark and
//             OLED ramps for every preset accent, the shades darker than what
//             they shade, and every fill and stroke a piece asks for is one.
//   motion    The mote circles and the plus drifts while the level moves a
//             picture, and both hold still at off and under reduced motion.
//   screens   Each empty state that has a counterpart on the web shows its
//             picture.
//
// Run by hand and by CI, from mobile/: `node check-empty-pictures.mjs`
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { KIT_FILE, kitSource } from './copy-kit.mjs';
import { compile, mount } from './stand-in-react.mjs';

// The app imports its own modules without an extension, which Metro resolves
// and Node does not, and tokens.ts reads one constant from React Native.
registerHooks({
  resolve(specifier, context, next) {
    if (specifier === 'react-native' && context.parentURL?.includes('/mobile/src/')) return { url: 'data:text/javascript,export const I18nManager = { isRTL: false };', shortCircuit: true };
    const app = context.parentURL?.includes('/mobile/src/');
    if (app && /^\.\.?\//.test(specifier) && !/\.\w+$/.test(specifier)) return next(`${specifier}.ts`, context);
    return next(specifier, context);
  },
});

const here = dirname(fileURLToPath(import.meta.url));
const load = (...p) => import(pathToFileURL(join(here, ...p)).href);
const read = (...p) => readFileSync(join(here, ...p), 'utf8').replace(/\r\n/g, '\n');

const problems = [];
const check = (what, ok) => {
  if (!ok) problems.push(what);
};

// kit
check(
  'src/pictures/kit.ts differs from the web kit; run node copy-kit.mjs',
  readFileSync(KIT_FILE, 'utf8').replace(/\r\n/g, '\n') === kitSource(),
);

// drawings
const drawings = (src) => {
  const from = src.indexOf('export type EmptyKind =');
  const to = src.indexOf('\n};\n', src.indexOf('const DRAWINGS'));
  return src.slice(from, to).replace('export const DRAWINGS', 'const DRAWINGS');
};
const webArt = read('..', 'web', 'src', 'components', 'pictures', 'emptyArt.tsx');
const phoneArt = read('src', 'pictures', 'emptyArt.ts');
check('src/pictures/emptyArt.ts has other kinds or drawings than the web emptyArt.tsx', drawings(phoneArt) === drawings(webArt));

const { KIT } = await load('src', 'pictures', 'kit.ts');
const { DRAWINGS } = await load('src', 'pictures', 'emptyArt.ts');
const kinds = [...phoneArt.slice(0, phoneArt.indexOf(';', phoneArt.indexOf('export type EmptyKind'))).matchAll(/\| '(\w+)'/g)].map((m) => m[1]);
check('no kinds found in EmptyKind', kinds.length > 0);
const groups = (nodes) => nodes.flatMap(([, attrs, children]) => [attrs.kit, ...groups(children ?? [])]).filter(Boolean);
for (const kind of kinds) {
  const draw = DRAWINGS[kind];
  if (typeof draw !== 'function') {
    problems.push(`${kind}: no drawing`);
    continue;
  }
  for (const p of draw().pieces) {
    const piece = KIT[p.name];
    if (!piece) {
      problems.push(`${kind}: no piece ${p.name} in the kit`);
      continue;
    }
    for (const g of p.only ?? []) check(`${kind}: ${p.name} has no group ${g}`, groups(piece.nodes).includes(g));
    // frame
    const h = (piece.box[3] * p.width) / piece.box[2];
    const [left, right, top, bottom] = [p.x - p.width / 2, p.x + p.width / 2, p.y - h / 2, p.y + h / 2];
    check(`${kind}: ${p.name} leaves the picture box, which Android clips`, left >= 0 && right <= 200 && top >= 0 && bottom <= 150);
  }
}

// colours
const { paletteFor } = await load('src', 'theme', 'tokens.ts');
const { lightnessOf } = await load('src', 'theme', 'contrast.ts');
const { artPalette } = await load('src', 'pictures', 'palette.ts');
const ROLES = ['accent', 'accent-shade', 'stone', 'stone-shade', 'deep', 'detail', 'cut', 'ok', 'ok-shade'];
const PRESETS = ['#FCC419', '#1D99F3', '#6FDC8C', '#FF8389', '#BE95FF', '#FF832B', '#3DDBD9', '#FF7EB6'];
const hex = (v) => typeof v === 'string' && /^#[0-9a-fA-F]{6}$/.test(v);
const sample = artPalette(paletteFor('dark', PRESETS[0]), PRESETS[0], '#FCC419', 'dark');
for (const look of ['light', 'dark', 'oled']) {
  for (const accent of PRESETS) {
    const c = paletteFor(look, accent);
    const paint = artPalette(c, accent, accent, look);
    const at = `${look} ${accent}`;
    check(`${at}: the roles are ${Object.keys(paint).sort()}`, JSON.stringify(Object.keys(paint).sort()) === JSON.stringify([...ROLES].sort()));
    for (const role of ROLES) check(`${at}: ${role} is ${paint[role]}, not a colour`, hex(paint[role]));
    check(`${at}: the accent's shade is not darker than the accent`, lightnessOf(paint['accent-shade']) < lightnessOf(paint.accent));
    check(`${at}: the green's shade is not darker than the green`, lightnessOf(paint['ok-shade']) < lightnessOf(paint.ok));
    const [stone, shade, deep] = [paint.stone, paint['stone-shade'], paint.deep].map(lightnessOf);
    check(`${at}: the stone's shade does not sink toward the ground`, (shade - stone) * (deep - stone) > 0 && Math.abs(shade - stone) < Math.abs(deep - stone));
  }
}

// What a piece asks for is drawn in a colour, and its clips and masks point
// at ids drawn in the same picture.
const svg = { Circle: 'Circle', ClipPath: 'ClipPath', Defs: 'Defs', G: 'G', Mask: 'Mask', Path: 'Path', Rect: 'Rect' };
const kitModule = await load('src', 'pictures', 'kit.ts');
const art = compile(join(here, 'src', 'pictures', 'art.tsx'), { 'react-native-svg': svg, './kit': kitModule });
for (const kind of kinds) {
  const els = DRAWINGS[kind]().pieces.flatMap((p, i) => mount(() => art.Kit({ ...p, paint: sample, id: `k${i}` })).shown().elements);
  const ids = new Set(els.map((e) => e.props.id).filter(Boolean));
  for (const e of els) {
    for (const prop of ['fill', 'stroke']) {
      if (prop in e.props) check(`${kind}: a ${e.type} has the ${prop} ${e.props[prop]}`, hex(e.props[prop]) || e.props[prop] === 'none' || /^#[0-9a-f]{3}$/i.test(e.props[prop]));
    }
    for (const prop of ['clipPath', 'mask']) {
      const ref = e.props[prop]?.match(/^url\(#(.+)\)$/)?.[1];
      if (e.props[prop]) check(`${kind}: ${prop} ${e.props[prop]} points at no id of the picture`, ids.has(ref));
    }
    check(`${kind}: a ${e.type} keeps the kit's id placeholder`, !JSON.stringify(e.props, (k, v) => (k === 'children' ? undefined : v)).includes('__ID__'));
  }
}

// motion
const { motionNumbers } = await load('src', 'theme', 'motion.ts');
let loops = [];
class Value {
  setValue() {}
  interpolate(cfg) {
    return { interpolated: cfg };
  }
}
const Animated = {
  Value,
  View: 'Animated.View',
  timing: (value, cfg) => cfg,
  loop: (timing) => {
    const loop = { timing, running: false, start: () => (loop.running = true), stop: () => (loop.running = false) };
    loops.push(loop);
    return loop;
  },
};
let motion = motionNumbers('wild', false);
const { EmptyPicture } = compile(join(here, 'src', 'pictures', 'EmptyPicture.tsx'), {
  'react-native': { Animated, Easing: { linear: 'linear' }, StyleSheet: { create: (s) => s }, View: 'View' },
  'react-native-svg': { default: 'Svg', __esModule: true },
  '../theme/AppearanceContext': { useAppearance: () => ({ c: paletteFor('dark', PRESETS[0]), accent: PRESETS[0], accentInk: PRESETS[0] }) },
  '../theme/MotionContext': { useMotion: () => ({ n: motion }) },
  './art': { Kit: 'Kit', LitCircle: 'LitCircle', LitPath: 'LitPath' },
  './emptyArt': { DRAWINGS },
  './palette': { artPalette },
});
const running = () => loops.filter((l) => l.running);
const picture = (kind, level, reduced = false) => {
  loops = [];
  motion = motionNumbers(level, reduced);
  const shown = mount(() => EmptyPicture({ kind })).shown();
  return { shown, running: running() };
};
for (const kind of kinds) {
  const plus = Boolean(DRAWINGS[kind]().plus);
  const { shown, running: moving } = picture(kind, 'wild');
  const drawn = shown.elements.filter((e) => e.type === 'Kit').map((e) => e.props.name);
  check(`${kind}: draws ${drawn}, not its pieces`, JSON.stringify(drawn) === JSON.stringify(DRAWINGS[kind]().pieces.map((p) => p.name)));
  check(`${kind}: ${moving.length} marks move at wild, want ${plus ? 2 : 1}`, moving.length === (plus ? 2 : 1));
  const box = shown.elements[0].props.style;
  check(`${kind}: stands ${box.width} by ${box.height}, not 160 tall in the proportion it is drawn in`, box.height === 160 && Math.abs(box.width / box.height - 200 / 150) < 1e-9);
  check(`${kind}: has a mote`, shown.elements.some((e) => e.type === 'LitCircle'));
  check(`${kind}: ${plus ? 'has no plus' : 'has a plus the web does not draw'}`, shown.elements.some((e) => e.type === 'LitPath') === plus);
  for (const [level, reduced] of [['off', false], ['wild', true], ['storm', true]]) {
    check(`${kind}: a mark moves at ${level}${reduced ? ' under reduced motion' : ''}`, picture(kind, level, reduced).running.length === 0);
  }
}
{
  const round = (level) => (picture('server', level).running[0]?.timing.duration ?? 0);
  check('the mote circles slower at storm than at subtle, as the web counts it in beats', round('storm') > round('wild') && round('wild') > round('subtle'));
}

// screens
const screens = [
  ['src/screens/ConnectionsScreen.tsx', 'server'],
  ['src/screens/CaptchasScreen.tsx', 'captcha'],
  ['src/screens/RelayConnectScreen.tsx', 'computer'],
  ['src/screens/SubscriptionsScreen.tsx', 'feed'],
];
for (const [file, kind] of screens) {
  check(`${file}: the empty state shows no ${kind} picture`, new RegExp(`<EmptyState\\b[^>]*\\bart="${kind}"`).test(read(file)));
}
check('src/components/PackageList.tsx: the empty list hands no picture to EmptyState', /<EmptyState\b[^>]*\bart=\{emptyArt\}/.test(read('src/components/PackageList.tsx')));
const downloads = read('src/screens/DownloadsScreen.tsx').match(/emptyArt=\{([\s\S]*?)\}\n/)?.[1] ?? '';
for (const kind of ['downloads', 'collector', 'search']) {
  check(`src/screens/DownloadsScreen.tsx: the empty list never shows the ${kind} picture`, downloads.includes(`'${kind}'`));
}

if (problems.length) {
  console.error('Empty pictures:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log(`Empty pictures: ${kinds.length} kinds drawn as the web draws them, in the app's colours, moving only where the level lets them.`);
