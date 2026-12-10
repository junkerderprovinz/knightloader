// A page's first card stands with its edge on the rail's top line and its badge
// in the gutter above, and every page stands 2rem from the rail, Settings'
// list included. jsdom does no layout, so this reads the class strings and the
// stylesheet the layout comes from.
import { describe, expect, it } from 'vitest';

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');
const read = (file: string) => fs.readFileSync(`src/${file}`, 'utf8');
const layout = read('app/Layout.tsx');
const settings = read('pages/Settings.tsx');
const css = read('index.css').replace(/\/\*[\s\S]*?\*\//g, '');

const startPadding = 'md:ps-[calc(var(--space-12)-var(--page-gutter))]';

describe('the page column beside the rail', () => {
  const main = /<main\s+className=\{`([^`]*)`\}/.exec(layout)?.[1] ?? '';

  it('reaches up through the gutter and pads its top by as much', () => {
    expect(main).toContain('-mt-[var(--page-gutter)]');
    expect(main).toMatch(/'overflow-y-auto pt-\[var\(--page-gutter\)\]'/);
  });

  it('tops the gutter up to 2rem at its start and keeps 2rem at its end', () => {
    const inset = /const pageInset = '([^']*)'/.exec(layout)?.[1] ?? '';
    expect(inset).toContain(startPadding);
    expect(inset).toContain('md:pe-8');
    expect(inset).not.toMatch(/\bmd:px-/);
  });

  it('gives no first card a margin for its badge', () => {
    expect(layout).not.toContain('glim-column-top');
    expect(css).not.toContain('glim-column-top');
  });
});

describe('the settings column', () => {
  const column = /data-settings-content[\s\S]*?className="([^"]*)"/.exec(settings)?.[1] ?? '';

  it('pads its top by the gutter the frame lets it reach into', () => {
    expect(column).toContain('pt-[var(--page-gutter)]');
    expect(css).not.toMatch(/\.glim-settings-page\s*\{[^}]*padding-top/);
  });

  it('stands as far from the rail as every other page', () => {
    expect(column).toContain(startPadding);
    expect(column).toContain('md:pe-8');
  });

  it("keeps GlimStone's 2rem between the list and the page", () => {
    const nav = /<SettingsNav\n([\s\S]*?)\n\s*>/.exec(settings)?.[1] ?? '';
    expect(nav).toContain('className="grow pb-4"');
  });
});
