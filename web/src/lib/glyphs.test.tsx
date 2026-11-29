import type { ComponentType, SVGProps } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import list from '../../scripts/glyphs.json';
import lineList from '../../scripts/glyphs-line.json';
import readmeBook from '../../../scripts/brand-paths/book.txt?raw';
import { MANUAL_SVG } from './appMarks';
import * as glyphs from './glyphs';

type Glyph = ComponentType<SVGProps<SVGSVGElement>>;

const components = Object.fromEntries(
  Object.entries(glyphs).filter(([name]) => name.startsWith('Icon')),
) as Record<string, Glyph>;

const drawn = list.filter((entry) => entry.name in components);

function markup(name: string): string {
  const Icon = components[name];
  return renderToStaticMarkup(<Icon />);
}

const filledPart = (svg: string) => /<g class="glim-glyph-filled"[^>]*>([\s\S]*?)<\/g>/.exec(svg);

/**
 * The box a glyph frames its filled drawing in. One with a line drawing sits on
 * the line set's grid and moves the filled one onto it, so its box is what the
 * grid shows of the filled drawing's own coordinates.
 */
function viewBox(svg: string): number[] {
  const moved = /class="glim-glyph-filled" transform="matrix\(([^)]+)\)"/.exec(svg);
  if (!moved) return /viewBox="([^"]+)"/.exec(svg)![1].split(' ').map(Number);
  const [s, , , , tx, ty] = moved[1].split(' ').map(Number);
  return [-tx / s, -ty / s, 24 / s, 24 / s];
}

/** The filled drawing alone, without the line one beside it. */
const filled = (svg: string) => filledPart(svg)?.[1] ?? svg;

describe('the generated glyphs', () => {
  it('are all drawings from the list', () => {
    const listed = new Set(list.map((entry) => entry.name));
    expect(Object.keys(components).filter((name) => !listed.has(name))).toEqual(['IconCheckDrawn']);
  });

  it.each(drawn)('$name shows its ink across three quarters of the box, in the middle', ({ name, viewBox: crop }) => {
    // The list's own square crop to the ink, widened by a third around its centre.
    const [x, y, side] = crop.split(' ').map(Number);
    const want = [x - side / 6, y - side / 6, (side * 4) / 3, (side * 4) / 3];
    viewBox(markup(name)).forEach((n, i) => expect(Math.abs(n - want[i])).toBeLessThan(side / 1000));
  });

  it.each(drawn)('$name drawn tight fills the box the list crops it to', ({ name, viewBox: crop }) => {
    const Icon = components[name] as ComponentType<glyphs.GlyphProps>;
    const [x, y, side] = crop.split(' ').map(Number);
    viewBox(renderToStaticMarkup(<Icon tight />)).forEach((n, i) =>
      expect(Math.abs(n - [x, y, side, side][i])).toBeLessThan(side / 1000),
    );
  });

  it.each(drawn)('$name is the drawing the list has', ({ name, svg }) => {
    const shapes = (s: string) => [...s.matchAll(/<(path|rect|circle|ellipse)\b/g)].length;
    const paths = (s: string) => [...s.matchAll(/ d="([^"]+)"/g)].map((m) => m[1]);
    const out = filled(markup(name));
    expect(paths(out)).toEqual(paths(svg));
    expect(shapes(out)).toBe(shapes(svg));
  });

  const lined = lineList.filter((entry) => entry.name in components);

  it.each(lined)('$name carries the line drawing beside the filled one', ({ name, svg }) => {
    const out = markup(name);
    const line = /<g class="glim-glyph-line"[^>]*>([\s\S]*?)<\/g><\/svg>/.exec(out)![1];
    expect(paths(line)).toEqual(paths(svg));
    expect(/viewBox="([^"]+)"/.exec(out)![1]).toBe('0 0 24 24');
  });

  const paths = (s: string) => [...s.matchAll(/ d="([^"]+)"/g)].map((m) => m[1]);
  const listed = (name: string) => paths(list.find((entry) => entry.name === name)!.svg);

  it("the book on its button is the README's book, shut, and the list's open one", () => {
    expect(paths(MANUAL_SVG)).toEqual([readmeBook.trim(), ...listed('IconManualOpen')]);
  });

  it('draw the check in over the check itself', () => {
    const plain = markup('IconCheck');
    const drawing = markup('IconCheckDrawn');
    viewBox(drawing).forEach((n, i) => expect(n).toBeCloseTo(viewBox(plain)[i], 3));
    expect(drawing).toContain(/<path[^>]*>/.exec(filled(plain))![0]);
  });
});
