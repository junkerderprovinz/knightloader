// Whatever the pointer is over lights up in one colour, the accent's hue on
// surface3's lightness (GlimStone rule 21): a button, a row, a menu entry and a
// tile alike. check-hover-ramp.mjs holds the components to it.
import { describe, expect, it } from 'vitest';

import { ACCENTS, RAINBOW } from '../lib/appearance';
import { HOVER_RAISED, MIN_TEXT_CONTRAST, OVERLAY, STONE, contrastRatio, oklabOf, srgbOf, stoneOf } from '../lib/contrast';

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

// Vitest hands a test every stylesheet empty, even as ?raw, so the sources are
// read off the disk, from web/ where it runs.
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');
const read = (file: string) => fs.readFileSync(`src/${file}`, 'utf8');
const CSS = read('index.css').replace(/\/\*[\s\S]*?\*\//g, '');

// A selector starts after the last at-rule statement before it, such as @import.
const rules = [...CSS.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, selector, body]) => ({
  selector: selector.split(';').pop()!.trim(),
  body,
}));

/** The custom properties of the first rule whose selector is exactly `selector`. */
function block(selector: string): Record<string, string> {
  const rule = rules.find((r) => r.selector === selector);
  expect(rule, `no rule ${selector}`).toBeTruthy();
  return Object.fromEntries([...rule!.body.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}

const tint = (l: number) => `oklab(from var(--accent) ${l} calc(a * var(--hover-chroma)) calc(b * var(--hover-chroma)))`;
const both = (light: number, dark: number) => `light-dark(${tint(light)}, ${tint(dark)})`;

// GlimStone's lightness for the hover: light, dark and OLED.
const STEP = [0.885, 0.345, 0.315] as const;
// The raised step is the one accentRaised measures a quiet button's fill against.
const RAISED = [HOVER_RAISED.light, HOVER_RAISED.dark, HOVER_RAISED.oled] as const;
const CHROMA = HOVER_RAISED.chroma;

// What the colour picker can hand in: twelve hues at low, mid and high chroma
// on four lightness steps, and a run of greys.
const SWEEP = [
  ...[0.45, 0.6, 0.75, 0.9].flatMap((l) =>
    [0.02, 0.08, 0.2].flatMap((c) =>
      Array.from({ length: 12 }, (_, i) => srgbOf([l, c * Math.cos((i * Math.PI) / 6), c * Math.sin((i * Math.PI) / 6)])),
    ),
  ),
  ...['#222222', '#555555', '#6B6B6B', '#777777', '#7B7B7B', '#888888', '#999999', '#BBBBBB', '#DDDDDD'],
];

describe('the hover', () => {
  it("is GlimStone's one colour, declared again inside a rainbow position", () => {
    const own = block(':root,\n[data-theme],\n[data-rainbow] .glim-hue');
    expect(own['--hover-chroma']).toBe(String(CHROMA));
    expect(own['--hover']).toBe(both(STEP[0], STEP[1]));
    expect(own['--hover-raised']).toBe(both(RAISED[0], RAISED[1]));
  });

  it('moves one step down with OLED', () => {
    expect(block('[data-oled],\n[data-oled][data-rainbow] .glim-hue')).toEqual({
      '--hover': both(STEP[0], STEP[2]),
      '--hover-raised': both(RAISED[0], RAISED[2]),
    });
  });

  it("measures a lit menu row against the menu's ground index.css paints", () => {
    const css = read('index.css');
    expect(OVERLAY.light).toBe(1);
    expect(css).toContain(`--surface-overlay:    oklch(from var(--tone) ${OVERLAY.dark} `);
    expect(css).toContain(`--surface-overlay:    oklch(from var(--tone) ${OVERLAY.oled} `);
  });

  it('follows a rainbow position as a Tailwind colour too', () => {
    expect(block('@theme')['--color-hover']).toBe('var(--hover)');
    expect(block('[data-rainbow] .glim-hue')['--color-hover']).toBe('var(--hover)');
    expect(block('[data-rainbow] .glim-hue')['--color-hoverRaised']).toBe('var(--hover-raised)');
  });

  it("fills a quiet button on the raised step with the position's own raised accent", () => {
    expect(block('@theme')['--color-accentRaised']).toBe('var(--accent-raised)');
    expect(block('[data-rainbow] .glim-hue')['--accent-raised']).toBe('var(--item-hue-raised)');
    expect(block('[data-rainbow] .glim-hue')['--color-accentRaised']).toBe('var(--item-hue-raised)');
  });

  it('keeps the text and the secondary text at 4.5:1 for every picked accent in every theme', () => {
    // The text and the secondary text in the accent's stone, as index.css paints them.
    type Step = readonly [number, number, number];
    const light: Step[] = [STONE.lightText, [0.43, 0.07, 0.011]];
    const dark: Step[] = [STONE.darkText, [0.8, 0.05, 0.009]];
    const themes = [
      { name: 'light', side: 0, steps: light },
      { name: 'dark', side: 1, steps: dark },
      { name: 'OLED', side: 2, steps: dark },
    ];
    const misses: string[] = [];
    for (const accent of [...ACCENTS.map((a) => a.hex), ...RAINBOW, ...SWEEP]) {
      const [, a, b] = oklabOf(accent);
      for (const { name, side, steps } of themes) {
        const ground = srgbOf([STEP[side], a * CHROMA, b * CHROMA]);
        for (const ink of steps.map((step) => stoneOf(accent, ...step))) {
          const r = contrastRatio(ink, ground);
          if (r < MIN_TEXT_CONTRAST) misses.push(`${accent} ${ink} on ${name}: ${r.toFixed(2)}`);
        }
      }
    }
    expect(misses).toEqual([]);
  });
});

// The one hover ground, and the grounds that come from the accent, a rainbow
// position, a brand tile or a state hue.
const LIT = /var\(--(hover(?:-raised)?|accent[\w-]*|item-hue[\w-]*|tile[\w-]*|brand[\w-]*|status-[\w-]+)\)|currentColor/;
const SYSTEM = /^(Highlight|HighlightText|ButtonFace|ButtonText|Canvas|CanvasText|LinkText|GrayText|SelectedItem)$/;

describe('every hover in the stylesheet', () => {
  const hovered = rules.filter(({ selector }) => /:hover|\[data-highlighted\]/.test(selector.replace(/:not\([^()]*\)/g, '')));

  it('lights its ground with the accent', () => {
    expect(hovered.length).toBeGreaterThan(20);
    const grey = hovered.flatMap(({ selector, body }) =>
      [...body.matchAll(/(?<![\w-])background(?:-color)?\s*:\s*([^;]+);/g)]
        .map((m) => m[1].trim())
        .filter((v) => v !== 'transparent' && v !== 'none' && !SYSTEM.test(v) && !LIT.test(v))
        .map((v) => `${selector.replace(/\s+/g, ' ')}: ${v}`),
    );
    expect(grey).toEqual([]);
  });

  it('lights a shaded list row', () => {
    expect(block(':where([data-shade]) > [data-band]:is(:hover, :has(:focus-visible))')).toEqual({});
    const band = rules.find((r) => r.selector === ':where([data-shade]) > [data-band]:is(:hover, :has(:focus-visible))');
    expect(band?.body).toMatch(/background-color:\s*var\(--hover\);/);
  });

  it('gives a button and a row the same colour', () => {
    const grounds = rules
      .filter((r) => /^:is\(\.glim-btn-neutral, \.glim-btn-subtle\):not\(\.glim-badge-quiet\):not\(:disabled\):is\(:hover, :focus-visible\)$/.test(r.selector))
      .map((r) => r.body.match(/background-color:\s*([^;]+);/)?.[1].trim());
    expect(grounds).toEqual(['var(--hover)']);
  });
});

describe('a glyph with no ground of its own', () => {
  it('takes the accent under the pointer: the number steppers, the password eye and a version number', () => {
    const ui = read('components/ui.tsx');
    expect(ui.match(/const STEPPER =\s*([\s\S]*?);/)?.[1]).toMatch(/'hover:text-accentGlyphLit /);
    expect(ui.match(/onClick=\{\(\) => setReveal\(\(r\) => !r\)\}[\s\S]*?className="([^"]+)"/)?.[1]).toMatch(/hover:text-accentGlyphLit$/);
    expect(read('index.css')).toMatch(/a\.glim-version-number:hover \{ color: var\(--accent-ink\); \}/);
  });
});

describe('a row and a button under the pointer', () => {
  it('take the same colour in the link collector and the downloads', () => {
    const list = read('components/TaskList.tsx');
    const rows = [...list.matchAll(/py-\[var\(--row-pad\)\] transition-colors\s+(hover:bg-[\w-]+) has-\[:focus-visible\]:(bg-[\w-]+)/g)];
    expect(rows.map((m) => [m[1], m[2]])).toEqual([
      ['hover:bg-hover', 'bg-hover'],
      ['hover:bg-hover', 'bg-hover'],
    ]);
  });
});
