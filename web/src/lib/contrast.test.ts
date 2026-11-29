import { describe, expect, it } from 'vitest';

import { ACCENTS, RAINBOW } from './appearance';
import { INK_LIGHTNESS, MIN_HOVER_STEP, MIN_TEXT_CONTRAST, accentHovers, accentInks, contrastOn, contrastRatio, darkenTo, lightenTo } from './contrast';

const EXTREMES = {
  'near white': '#FAFAFA',
  'near black': '#050505',
  'mid grey': '#777777',
  'saturated blue': '#0000FF',
  yellow: '#FFFF00',
  'the crossover grey': '#7B7B7B',
};

// The grounds accent text sits on in each theme: the page and the card.
const LIGHT_GROUNDS = ['#FFFFFF', '#e8e8e8'];
const DARK_GROUNDS = ['#161616', '#262626'];
const OLED_GROUNDS = ['#000000', '#161616'];

// index.css's own steps, where applyAccent sets nothing.
const lightInk = (hex: string) => accentInks(hex).light ?? darkenTo(hex, INK_LIGHTNESS.light);
const darkInk = (hex: string) => accentInks(hex).dark ?? lightenTo(hex, INK_LIGHTNESS.dark);

describe('the contrast ratio', () => {
  it('is 21:1 for black on white and 1:1 for a colour on itself', () => {
    expect(contrastRatio('#000000', '#FFFFFF')).toBe(21);
    expect(contrastRatio('#FCC419', '#FCC419')).toBe(1);
  });

  it('is the same whichever colour comes first', () => {
    expect(contrastRatio('#1D99F3', '#161616')).toBe(contrastRatio('#161616', '#1D99F3'));
  });
});

describe('every computed ink', () => {
  for (const [name, hex] of Object.entries(EXTREMES)) {
    it(`reaches 4.5:1 on a ${name} fill`, () => {
      expect(contrastRatio(contrastOn(hex), hex)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    });

    it(`reads at 4.5:1 for a ${name} accent as text in every theme`, () => {
      for (const g of LIGHT_GROUNDS) expect(contrastRatio(lightInk(hex), g), `light on ${g}`).toBeGreaterThanOrEqual(4.5);
      for (const g of DARK_GROUNDS) expect(contrastRatio(darkInk(hex), g), `dark on ${g}`).toBeGreaterThanOrEqual(4.5);
      for (const g of OLED_GROUNDS) expect(contrastRatio(darkInk(hex), g), `OLED on ${g}`).toBeGreaterThanOrEqual(4.5);
    });
  }
});

describe('the ink on a fill', () => {
  it('is near-black on a light fill and white on a dark one', () => {
    expect(contrastOn('#FAFAFA')).toBe('#161616');
    expect(contrastOn('#FFFF00')).toBe('#161616');
    expect(contrastOn('#050505')).toBe('#FFFFFF');
    expect(contrastOn('#0000FF')).toBe('#FFFFFF');
  });

  it('goes on toward black just far enough where neither ink reaches 4.5:1', () => {
    const ink = contrastOn('#7B7B7B');
    expect(ink).not.toBe('#161616');
    expect(ink).not.toBe('#FFFFFF');
    const v = parseInt(ink.slice(1, 3), 16);
    expect(v).toBeLessThan(0x16);
    const lighter = '#' + (v + 1).toString(16).padStart(2, '0').repeat(3);
    expect(contrastRatio(lighter, '#7B7B7B')).toBeLessThan(MIN_TEXT_CONTRAST);
  });

  it('is near-black on every preset, also on Blue, Red, Purple, Orange and Pink, where white reaches only 2.3 to 3.0:1', () => {
    for (const a of ACCENTS) expect(contrastOn(a.hex), a.name).toBe('#161616');
  });

  it('reaches 4.5:1 on every preset and every rainbow colour', () => {
    for (const hex of [...ACCENTS.map((a) => a.hex), ...RAINBOW]) {
      expect(contrastRatio(contrastOn(hex), hex), hex).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    }
  });

  it('is white for anything but a six-digit hex', () => {
    expect(contrastOn('red')).toBe('#FFFFFF');
  });
});

describe('the accent as text', () => {
  it('keeps the stylesheet ink on every preset', () => {
    for (const a of ACCENTS) expect(accentInks(a.hex), a.name).toEqual({ light: undefined, dark: undefined });
  });

  it('leaves a pale and a deep accent to the stylesheet, whose step already reads', () => {
    expect(accentInks('#FFFF00')).toEqual({ light: undefined, dark: undefined });
    expect(accentInks('#0000FF')).toEqual({ light: undefined, dark: undefined });
  });

  it('sets nothing for a colour that is not a six-digit hex', () => {
    expect(accentInks('#FFF')).toEqual({ light: undefined, dark: undefined });
  });
});

describe('the OKLab steps', () => {
  it('give every preset nearly the same contrast as text on white', () => {
    for (const a of ACCENTS) {
      const r = contrastRatio(darkenTo(a.hex, INK_LIGHTNESS.light), '#FFFFFF');
      expect(r, a.name).toBeGreaterThanOrEqual(5.7);
      expect(r, a.name).toBeLessThanOrEqual(6.4);
    }
  });

  it('give every preset 4.5:1 on surface2, the darkest ground accent text meets in the light theme', () => {
    for (const a of ACCENTS) {
      const r = contrastRatio(darkenTo(a.hex, INK_LIGHTNESS.light), '#e8e8e8');
      expect(r, a.name).toBeGreaterThanOrEqual(4.6);
      expect(r, a.name).toBeLessThanOrEqual(5.3);
    }
  });

  it('take Sunflower to #7C5F07 in the light theme', () => {
    expect(darkenTo('#FCC419', INK_LIGHTNESS.light)).toBe('#7C5F07');
  });

  it('give every preset at least 8.8:1 on white under the contrast step', () => {
    for (const a of ACCENTS) {
      const r = contrastRatio(darkenTo(a.hex, INK_LIGHTNESS.lightMore), '#FFFFFF');
      expect(r, a.name).toBeGreaterThanOrEqual(8.8);
      expect(r, a.name).toBeLessThanOrEqual(9.8);
    }
  });

  it('leave a colour already past the step as it is', () => {
    expect(darkenTo('#0E6027', INK_LIGHTNESS.light)).toBe('#0E6027');
    expect(lightenTo('#FCC419', INK_LIGHTNESS.dark)).toBe('#FCC419');
  });

  it('give every colour an ink that reads at 4.5:1 on the card and on its own wash', () => {
    const misses: string[] = [];
    for (let r = 0; r < 256; r += 15) {
      for (let g = 0; g < 256; g += 15) {
        for (let b = 0; b < 256; b += 15) {
          const hex = '#' + [r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('');
          const wash = (card: number) => '#' + [r, g, b].map((v) => Math.round(card + (v - card) * 0.14).toString(16).padStart(2, '0')).join('');
          for (const [ink, grounds] of [
            [lightInk(hex), ['#FFFFFF', wash(255)]],
            [darkInk(hex), ['#262626', wash(38)]],
          ] as const) {
            for (const ground of grounds) if (contrastRatio(ink, ground) < MIN_TEXT_CONTRAST) misses.push(`${hex} on ${ground}`);
          }
        }
      }
    }
    expect(misses).toEqual([]);
  });
});

describe('the hover of an accent fill', () => {
  it('steps away from the ink where the step toward the text colour would not read', () => {
    const { light, dark } = accentHovers('#777777');
    expect(contrastRatio(contrastOn('#777777'), light!)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
    expect(dark).toBeUndefined();
  });

  it('steps a light accent toward its ink on the dark theme, where the step toward the text would barely move it', () => {
    const { light, dark } = accentHovers('#FCC419');
    expect(light).toBeUndefined();
    expect(contrastRatio('#FCC419', dark!)).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
    expect(contrastRatio(contrastOn('#FCC419'), dark!)).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
  });

  it('hovers every preset a visible step on both themes and keeps its ink', () => {
    for (const a of ACCENTS) {
      for (const hover of Object.values(accentHovers(a.hex))) {
        if (hover === undefined) continue;
        expect(contrastRatio(a.hex, hover), a.name).toBeGreaterThanOrEqual(MIN_HOVER_STEP);
        expect(contrastRatio(contrastOn(a.hex), hover), a.name).toBeGreaterThanOrEqual(MIN_TEXT_CONTRAST);
      }
    }
  });

  it('sets nothing for a colour that is not a six-digit hex', () => {
    expect(accentHovers('red')).toEqual({ light: undefined, dark: undefined });
  });
});
