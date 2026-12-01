// Every ink the app computes reaches 4.5:1, whatever colour feeds it
// (GlimStone's rule 45), and it is the ink the web interface computes for the
// same colour. A picked colour or Material You can be anything, so the check
// runs a sweep of colours through both copies of contrast.ts and measures the
// result on every stone ground accent text sits on, which that colour tints.
// The stone ramps keep their own promises too: the text steps read on every
// surface, a switch's track stands off the card and the knob, under OLED a
// card stays a visible step off the black, and a quiet button stands off a
// window.
//
// The files import nothing at run time, so node strips their types and these
// checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-contrast.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const load = (...p) => import(pathToFileURL(join(here, ...p)).href);
const phone = await load('src', 'theme', 'contrast.ts');
const { FLOATING_QUIET, RAMPS } = await load('src', 'theme', 'stone.ts');
const web = await load('..', 'web', 'src', 'lib', 'contrast.ts');

const problems = [];
const check = (what, ok) => {
  if (!ok) problems.push(what);
};

/** A ramp's step on the stone of `hex`, or its fixed colour. */
const on = (hex, step) => (typeof step === 'string' ? step : phone.stoneOf(hex, ...step));

// The page and the card of each ramp, and the light ramp's surface2, the
// darkest ground accent text stands on there.
const lightGrounds = (hex) => [on(hex, RAMPS.light.surface), on(hex, RAMPS.light.surface2)];
const darkGrounds = (hex) => ['dark', 'oled'].flatMap((look) => [on(hex, RAMPS[look].ground), on(hex, RAMPS[look].surface)]);

const PRESETS = ['#FCC419', '#1D99F3', '#6FDC8C', '#FF8389', '#BE95FF', '#FF832B', '#3DDBD9', '#FF7EB6'];
const sweep = [...PRESETS, '#FAFAFA', '#050505', '#777777', '#7B7B7B', '#0000FF', '#FFFF00'];
const steps = [0x00, 0x24, 0x49, 0x6d, 0x92, 0xb6, 0xdb, 0xff];
for (const r of steps) for (const g of steps) for (const b of steps) sweep.push('#' + [r, g, b].map((c) => c.toString(16).padStart(2, '0')).join(''));

for (const hex of sweep) {
  const fill = phone.contrastOn(hex);
  check(`the ink on ${hex} reads at 4.5:1`, phone.contrastRatio(fill, hex) >= 4.5);
  check(`the ink on ${hex} is the web's`, fill === web.contrastOn(hex));

  const inks = phone.accentInks(hex);
  check(`${hex} as text gets the web's inks`, JSON.stringify(inks) === JSON.stringify(web.accentInks(hex)));
  // tokens.inkFor's steps, without react-native.
  const light = inks.light ?? phone.darkenTo(hex, phone.INK_LIGHTNESS.light);
  const dark = inks.dark ?? phone.lightenTo(hex, phone.INK_LIGHTNESS.dark);
  for (const g of lightGrounds(hex)) check(`${hex} as text reads at 4.5:1 on ${g}`, phone.contrastRatio(light, g) >= 4.5);
  for (const g of darkGrounds(hex)) check(`${hex} as text reads at 4.5:1 on ${g}`, phone.contrastRatio(dark, g) >= 4.5);
}

check(
  `the light ink step is the web's, ${phone.INK_LIGHTNESS.light} against ${web.INK_LIGHTNESS.light}`,
  phone.INK_LIGHTNESS.light === web.INK_LIGHTNESS.light,
);

for (const hex of PRESETS) {
  check(`preset ${hex} keeps its own ink as text`, phone.accentInks(hex).light === undefined && phone.accentInks(hex).dark === undefined);
  check(`preset ${hex} carries near-black`, phone.contrastOn(hex) === '#161616');
}

// The stone of every preset and of a grey, which leaves the stone untinted.
for (const hex of [...PRESETS, '#777777']) {
  for (const [look, ramp] of Object.entries(RAMPS)) {
    const step = (name) => on(hex, ramp[name]);
    for (const text of ['text', 'textSub', 'textMuted']) {
      for (const ground of ['ground', 'surface', 'surface2']) {
        const r = phone.contrastRatio(step(text), step(ground));
        check(`${look} ${text} on ${ground} for ${hex} reads at 4.5:1, not ${r.toFixed(2)}`, r >= 4.5);
      }
    }
    for (const against of ['surface', 'toggleKnob']) {
      const r = phone.contrastRatio(step('toggleOff'), step(against));
      check(`${look} switch track stands 3:1 off its ${against} for ${hex}, not ${r.toFixed(2)}`, r >= 3);
    }
  }
  const card = on(hex, RAMPS.oled.surface);
  check(`under OLED the card for ${hex} stands 1.2:1 off the black`, phone.contrastRatio(card, '#000000') >= 1.2);

  // GlimStone's visible step, the 1.08:1 a hover has to move by, between a
  // window and the quiet button on it, and the button's words on it.
  for (const [look, ramp] of Object.entries(RAMPS)) {
    const quiet = on(hex, FLOATING_QUIET[look]);
    const off = phone.contrastRatio(quiet, on(hex, ramp.overlay));
    check(`${look} quiet button stands 1.08:1 off a window for ${hex}, not ${off.toFixed(2)}`, off >= 1.08);
    const words = phone.contrastRatio(on(hex, ramp.text), quiet);
    check(`${look} text on a quiet button in a window for ${hex} reads at 4.5:1, not ${words.toFixed(2)}`, words >= 4.5);
  }
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems) console.error(`  ${p}`);
  process.exit(1);
}
console.log(`ok: ${sweep.length} colours read at 4.5:1 as fill and as text on every stone, the same as on the web, and the stone keeps its contrasts`);
