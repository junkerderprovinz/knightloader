// The extension's colour engine keeps GlimStone's promises: every ink, hover
// and lit menu row is the one the web UI computes for the same colour, every ink reaches 4.5:1 on
// a fill and as text on the stone card and the accent's wash of either ramp, a
// filled control's hover keeps its ink at 4.5:1 and shows wherever a step can,
// the system's colour shows in a browser that reports it and gives way to the
// theme's gold in one that does not, OLED is this browser's own, and an
// instance that names no light, glyphs or layout leaves them as they were.
//
// The check runs appearance.js against a stand-in root, storage and relay, and
// measures with the web UI's contrast.ts, its types stripped.
//
// Run by CI and by hand: `node extension/check-accent.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const read = (...p) => readFileSync(join(here, ...p), 'utf8');
const web = await import(pathToFileURL(join(here, '..', 'web', 'src', 'lib', 'contrast.ts')).href);
const problems = [];
const check = (what, ok) => {
  if (!ok) problems.push(what);
};

const FIREFOX = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:150.0) Gecko/20100101 Firefox/150.0';
const CHROME = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36';

/** A page with appearance.js loaded in a browser with this user agent, whose system accent is `system`. */
function page(ua, { stored = {}, system = 'rgb(224, 56, 62)', instance } = {}) {
  const attrs = {};
  const props = {};
  const storage = structuredClone(stored);
  const ctx = vm.createContext({
    navigator: { userAgent: ua },
    CSS: { supports: (_, value) => value === 'AccentColor' },
    getComputedStyle: () => ({ color: system }),
    document: {
      createElement: () => ({ style: {}, remove() {} }),
      documentElement: {
        append() {},
        style: { setProperty: (k, v) => (props[k] = v), removeProperty: (k) => delete props[k] },
        setAttribute: (k, v) => (attrs[k] = v),
        removeAttribute: (k) => delete attrs[k],
        getAttribute: (k) => attrs[k] ?? null,
      },
    },
    chrome: {
      storage: {
        local: {
          get: async (keys) => {
            const list = typeof keys === 'string' ? [keys] : keys;
            return Object.fromEntries(list.filter((k) => k in storage).map((k) => [k, storage[k]]));
          },
          set: async (patch) => Object.assign(storage, structuredClone(patch)),
          remove: async (keys) => {
            for (const k of typeof keys === 'string' ? [keys] : keys) delete storage[k];
          },
        },
      },
    },
    readDefaultTarget: async () => 'inst-a',
    withGroup: async (work) =>
      work({
        siblings: [{ instanceId: 'inst-a' }],
        call: async () => ({ status: 200, body: JSON.stringify(instance ?? {}) }),
      }),
  });
  vm.runInContext(read('src', 'appearance.js'), ctx, { filename: 'appearance.js' });
  return { ctx, attrs, props, storage };
}

{
  const { ctx } = page(CHROME);
  const steps = [0x00, 0x33, 0x66, 0x99, 0xcc, 0xff];
  const sweep = ['#FCC419', '#1D99F3', '#FF8389', '#BE95FF', '#FF832B', '#FF7EB6', '#7B7B7B', '#FFFF00', '#0000FF'];
  for (const r of steps) for (const g of steps) for (const b of steps) sweep.push('#' + [r, g, b].map((c) => c.toString(16).padStart(2, '0')).join('').toUpperCase());
  const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
  const hexOf = (c) => '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('').toUpperCase();
  const mix = (from, to, t) => hexOf(rgb(from).map((v, i) => v + (rgb(to)[i] - v) * t));
  for (const hex of sweep) {
    const ink = ctx.contrastOn(hex);
    check(`the ink on ${hex} reads at 4.5:1`, web.contrastRatio(ink, hex) >= 4.5);
    check(`the ink on ${hex} is the web UI's`, ink === web.contrastOn(hex));
    check(`${hex} as text gets the web UI's inks`, JSON.stringify(ctx.accentInks(hex)) === JSON.stringify(web.accentInks(hex)));
    check(`${hex} as a fill gets the web UI's hovers`, JSON.stringify(ctx.accentHovers(hex)) === JSON.stringify(web.accentHovers(hex)));
    check(`${hex} as a lit menu row gets the web UI's fill`, JSON.stringify(ctx.accentRaised(hex)) === JSON.stringify(web.accentRaised(hex)));

    const inks = ctx.accentInks(hex);
    for (const [ramp, card, step] of [
      ['light', web.stoneOf(hex, ...web.STONE.lightCard), web.darkenTo(hex, web.INK_LIGHTNESS.light)],
      ['dark', web.stoneOf(hex, ...web.STONE.darkCard), web.lightenTo(hex, web.INK_LIGHTNESS.dark)],
    ]) {
      const text = inks[ramp] ?? step;
      const wash = mix(card, hex, 0.14);
      check(`${hex} as text reads at 4.5:1 on the ${ramp} card, got ${text}`, web.contrastRatio(text, card) >= 4.5);
      check(`${hex} as text reads at 4.5:1 on its ${ramp} wash, got ${text}`, web.contrastRatio(text, wash) >= 4.5);
    }

    const hovers = ctx.accentHovers(hex);
    for (const [ramp, toward] of [['light', web.STONE.lightText], ['dark', web.STONE.darkText]]) {
      const hover = hovers[ramp] ?? mix(hex, web.stoneOf(hex, ...toward), 0.15);
      check(`${hex}'s ${ramp} hover keeps its ink at 4.5:1, got ${hover}`, web.contrastRatio(ink, hover) >= 4.5);
      const best = Math.max(...[[0, 0, 0], [255, 255, 255]].map((to) => mix(hex, hexOf(to), 0.15)).filter((c) => web.contrastRatio(ink, c) >= 4.5).map((c) => web.contrastRatio(hex, c)));
      if (best >= web.MIN_HOVER_STEP) check(`${hex}'s ${ramp} hover shows, got ${hover}`, web.contrastRatio(hex, hover) >= web.MIN_HOVER_STEP);
    }
  }
}

{
  // The stylesheet and the engine move the accent onto the web UI's steps, or
  // the light ink would sit a shade off the web UI's on surface2.
  const step = (text, re) => Number(re.exec(text)?.[1]);
  const engine = step(read('src', 'appearance.js'), /const INK_LIGHTNESS = \{ light: ([\d.]+)/);
  const sheet = step(read('src', 'glimstone.css'), /^  --ink-l-light: ([\d.]+);/m);
  check(`appearance.js takes the light ink to ${engine}, the web UI to ${web.INK_LIGHTNESS.light}`, engine === web.INK_LIGHTNESS.light);
  check(`glimstone.css takes the light ink to ${sheet}, the web UI to ${web.INK_LIGHTNESS.light}`, sheet === web.INK_LIGHTNESS.light);

  // A glyph stays clean on the light theme, and the ring around it reads as ink.
  const hue = page(CHROME).ctx.hueVars(2);
  check('a palette glyph takes the glyph step on the light theme', hue['--item-hue-glyph'].includes('min(l, var(--glyph-l-light))'));
  check('a palette ring takes the ink step on the light theme', hue['--item-hue-ring'].includes('min(l, var(--ink-l-light))'));
  const gold = web.oklabOf('#FCC419')[0];
  const glyphStep = step(read('src', 'glimstone.css'), /^  --glyph-l-light: ([\d.]+);/m);
  check(`the default gold stays clean as a glyph, ${gold} against ${glyphStep}`, gold <= glyphStep);
}

{
  const { ctx, props } = page(FIREFOX);
  ctx.applyAccent('system');
  check(`Firefox paints the system's colour, got ${props['--accent']}`, props['--accent'] === '#E0383E');
  ctx.applyAccent('#777777');
  check('a mid-tone grey gets its own light hover', /^#[0-9A-F]{6}$/.test(props['--accent-hover-light'] ?? ''));
  check(`#777777 gets the web UI's hovers`, props['--accent-hover-light'] === web.accentHovers('#777777').light && !('--accent-hover-dark' in props));
  ctx.applyAccent('#FCC419');
  check(`Sunflower lights a menu row a deeper step on the light ramp, got ${props['--accent-raised-light']}`, props['--accent-raised-light'] === web.accentRaised('#FCC419').light && !('--accent-raised-dark' in props));
  ctx.applyAccent('#1D99F3');
  check('blue leaves the inks and hovers to the stylesheet', !['--accent-ink-light', '--accent-ink-dark', '--accent-hover-light', '--accent-hover-dark', '--accent-raised-light', '--accent-raised-dark'].some((k) => k in props));
  ctx.applyAccent('');
  check(`the default gold gets a dark hover that shows, got ${props['--accent-hover-dark']}`, /^#[0-9A-F]{6}$/.test(props['--accent-hover-dark'] ?? ''));
}

{
  const { ctx, props } = page(CHROME);
  check('Chrome counts as no source', ctx.browserAccent() === undefined);
  ctx.applyAccent('#1D99F3');
  ctx.applyAccent('system');
  check(`Chrome gives the system's colour back to the theme's gold, got ${props['--accent']}`, !('--accent' in props));
}

{
  const { ctx } = page(FIREFOX, { stored: { accent: 'system' } });
  const a = await ctx.readAppearance();
  check(`the word system survives a read, got ${a.accent}`, a.accent === 'system');
}

{
  // The accent and ground tone rows are GlimStone's AccentChoice and
  // ToneChoice: fixed presets, the system colour before them where the browser
  // gives one, and one swatch of one's own after them.
  const { ctx } = page(CHROME);
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  const presets = ['#FCC419', '#1D99F3', '#6FDC8C', '#FF8389', '#BE95FF', '#FF832B', '#3DDBD9', '#FF7EB6'];
  const accents = vm.runInContext('ACCENTS', ctx);
  check("the presets are GlimStone's eight, Magenta last", same(accents.map((a) => a.hex), presets) && accents[7].name === 'Magenta');
  check('without a system colour the accent row is the presets', same(ctx.accentChoices(undefined), presets));
  check('with a system colour the wand comes first', same(ctx.accentChoices('#E0383E'), ['system', ...presets]));
  check('an untouched accent checks Sunflower', ctx.accentChecked('', undefined) === 0);
  check('a preset is checked whatever its case', ctx.accentChecked('#1d99f3', undefined) === 1 && ctx.accentChecked('#1D99F3', '#E0383E') === 2);
  check('the system word checks the wand', ctx.accentChecked('system', '#E0383E') === 0);
  check('an own colour checks no preset', ctx.accentChecked('#123456', undefined) === -1);
  check('an own colour is the own swatch, a preset is not', ctx.ownColour('#ABCDEF') === '#abcdef' && ctx.ownColour('#1D99F3') === undefined && ctx.ownColour('system') === undefined);
  check('the tone row follows the accent first, then the presets', same(ctx.toneChoices(), ['', ...presets]));
  check('an untouched tone checks the accent', ctx.toneChecked('') === 0 && ctx.toneChecked(undefined) === 0);
  check('a preset tone is checked', ctx.toneChecked('#fcc419') === 1);
  check('an own tone checks no preset', ctx.toneChecked('#123456') === -1);
  check('the arrows go round the row', ctx.hueChoiceStep('ArrowRight', 8, 9, false) === 0 && ctx.hueChoiceStep('ArrowLeft', 0, 9, false) === 8);
  check('right to left turns the arrows round', ctx.hueChoiceStep('ArrowRight', 0, 9, true) === 8 && ctx.hueChoiceStep('ArrowDown', 0, 9, true) === 1);
  check('other keys leave the row alone', ctx.hueChoiceStep('Enter', 3, 9, false) === undefined);
}

{
  const { ctx, attrs, storage } = page(CHROME, {
    stored: { oled: true, followInstance: true, theme: 'dark', light: 'glow', glyphs: 'line', layout: 'flat' },
    instance: { theme: 'light', accent: '#1D99F3', shape: 'soft' },
  });
  await ctx.applyAppearance();
  check('a stored OLED puts data-oled on the page', attrs['data-oled'] === '');
  check('the stored light, glyphs and layout go on the root', attrs['data-light'] === 'glow' && attrs['data-glyphs'] === 'line' && attrs['data-layout'] === 'flat');
  await ctx.adoptFromInstance();
  check("taking the instance's look leaves OLED as it was", storage.oled === true);
  check("an instance that names no light, glyphs or layout leaves them as they were", storage.light === 'glow' && storage.glyphs === 'line' && storage.layout === 'flat');
}

{
  const { ctx, attrs } = page(CHROME, { stored: { light: 'sparkle', glyphs: 'dotted', layout: 'grid' } });
  await ctx.applyAppearance();
  check('unknown values fall back to edge, filled and cards', attrs['data-light'] === 'edge' && attrs['data-glyphs'] === 'filled' && attrs['data-layout'] === 'cards');
  const taps = { taps: 0 };
  const found = [1, 2, 3, 4, 5].map(() => ctx.stoneTap(taps, 'glow', 'glow'));
  check('the fifth tap on a chosen glow finds the stone', found.slice(0, 4).every((f) => f === undefined) && found[4] === 'stone');
  const reload = page(CHROME, { stored: { light: 'stone' } });
  await reload.ctx.applyAppearance();
  check('a found stone survives a reload', reload.attrs['data-light'] === 'stone');
}

if (problems.length) {
  console.error(`${problems.length} problem(s):`);
  for (const p of problems.slice(0, 20)) console.error(`  ${p}`);
  process.exit(1);
}
console.log("ok: the extension's inks and hovers are the web UI's and reach 4.5:1 on the stone, its hovers keep their ink and show, the system colour shows where the browser reports it, OLED stays this browser's, and light, glyphs and layout stay put where the instance names none");
