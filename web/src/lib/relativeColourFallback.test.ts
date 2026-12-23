// A browser without relative colours, such as Chromium before 119 or Firefox
// before 128, drops every value mixed from another colour, which leaves cards
// clear and text in the browser's own colour. Every rule of the stylesheet that
// mixes one stands once more under @supports not, with the same selector in the
// same media and layer and a value of plain colours.
import { describe, expect, it } from 'vitest';

/** The one call of node:fs used here, since the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');

const FALLBACK = '@supports not (color: oklch(from red l c h))';

interface Rule {
  /** The at-rules around it, outermost first. */
  within: string[];
  selector: string;
  decls: Map<string, string>;
}

const tidy = (s: string) => s.replace(/\s+/g, ' ').trim();

function rules(css: string): Rule[] {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '');
  const out: Rule[] = [];
  const stack: string[] = [];
  let buf = '';
  for (const ch of text) {
    if (ch === '{') {
      stack.push(tidy(buf));
      buf = '';
    } else if (ch === '}') {
      const head = stack.pop() ?? '';
      if (!head.startsWith('@') && buf.trim()) {
        const decls = new Map<string, string>();
        for (const d of buf.split(';')) {
          const at = d.indexOf(':');
          if (at > 0) decls.set(d.slice(0, at).trim(), tidy(d.slice(at + 1)));
        }
        out.push({ within: stack.filter((s) => s.startsWith('@')), selector: head, decls });
      }
      buf = '';
    } else if (ch === ';' && stack.length > 0 && !stack[stack.length - 1].startsWith('@')) {
      buf += ch;
    } else if (ch === ';') {
      buf = '';
    } else {
      buf += ch;
    }
  }
  return out;
}

const css = fs.readFileSync('src/index.css', 'utf8');
const all = rules(css);
const mixed = (v: string) => /\(from\s/.test(v);
const key = (within: string[], selector: string) => [...within, selector].join(' | ');

describe('the fallback for browsers without relative colours', () => {
  const fallback = new Map<string, Map<string, string>>();
  for (const r of all) {
    const at = r.within.indexOf(FALLBACK);
    if (at < 0) continue;
    const within = r.within.filter((_, i) => i !== at);
    fallback.set(key(within, r.selector), r.decls);
  }

  it('exists', () => {
    expect(fallback.size).toBeGreaterThan(0);
  });

  it('gives every relative colour a plain twin under the same selector', () => {
    const missing: string[] = [];
    for (const r of all) {
      if (r.within.includes(FALLBACK)) continue;
      for (const [prop, value] of r.decls) {
        if (!mixed(value)) continue;
        const twin = fallback.get(key(r.within, r.selector))?.get(prop);
        if (twin === undefined || mixed(twin)) missing.push(`${key(r.within, r.selector)} ${prop}`);
      }
    }
    expect(missing).toEqual([]);
  });

  it('sets only what a rule above mixes', () => {
    const extra: string[] = [];
    for (const [where, decls] of fallback) {
      for (const prop of decls.keys()) {
        // check-scrim asks every block that sets the surface for its scrim too.
        if (prop === '--glim-scrim' && decls.has('--stone-surface')) continue;
        // The contrast step lowers --glyph-l-light, which :root's mix reads.
        if (prop === '--accent-glyph' && where.startsWith('@media (prefers-contrast: more)')) continue;
        const original = all.find((r) => !r.within.includes(FALLBACK) && key(r.within, r.selector) === where && r.decls.has(prop));
        if (!original || !mixed(original.decls.get(prop)!)) extra.push(`${where} ${prop}`);
      }
    }
    expect(extra).toEqual([]);
  });
});
