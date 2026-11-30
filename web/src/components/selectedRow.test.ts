// A picked row of the download list is filled with the accent and carries the
// accent's ink, the way a chosen tab or nav row does (GlimStone, "Let a
// selection take the components' fill").
import { describe, expect, it } from 'vitest';

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

// Vitest hands a test every stylesheet empty, so the source is read off the disk.
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');
const CSS = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const rules = [...CSS.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, selector, body]) => ({
  selector: selector.split(';').pop()!.trim().replace(/\s+/g, ' '),
  body,
}));

function decls(selector: string): Record<string, string> {
  const rule = rules.find((r) => r.selector === selector);
  expect(rule, `no rule ${selector}`).toBeTruthy();
  return Object.fromEntries([...rule!.body.matchAll(/([\w-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}

describe('a selected row', () => {
  it('is filled with the accent and sets its words in the accent ink', () => {
    const row = decls('.glim-row-selected, .glim-row-selected:hover');
    expect(row['background-color']).toBe('var(--accent-fixed)');
    expect(row['color']).toBe('var(--accent-contrast-fixed)');
  });

  it('turns every ink on it to the accent ink, so nothing on the fill reads in a colour of its own', () => {
    const row = decls('.glim-row-selected');
    for (const ink of ['--stone-text', '--stone-text-sub', '--stone-text-muted', '--accent-ink', '--status-ok-text', '--status-fail-text', '--status-warn-text']) {
      expect(row[ink], ink).toBe('var(--accent-contrast-fixed)');
    }
    for (const utility of ['--color-stone-text', '--color-stone-textSub', '--color-stone-textMuted', '--color-statusOk', '--color-statusFail']) {
      expect(row[utility], utility).toBe('var(--accent-contrast-fixed)');
    }
  });

  it('fills a rainbow row with the one accent, as the strip of buttons on it does', () => {
    expect(decls('[data-rainbow] .glim-tint.glim-row-selected')['box-shadow']).toBe('inset 0 0 0 999px var(--accent-fixed)');
  });
});
