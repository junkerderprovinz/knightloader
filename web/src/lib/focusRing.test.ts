// The app's focus ring stands outside every cascade layer, so it wins over the
// layered rules GlimStone's fields use to go without one (rule 14).
import { expect, it } from 'vitest';

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');
const css = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

it('leaves the ring off every field that shows its focus in its fill', () => {
  const spared = /^:focus-visible:not\(([^)]+)\)/m.exec(css)?.[1].split(',').map((s) => s.trim()) ?? [];
  // An indented selector stands inside a layer.
  const fields = [...css.matchAll(/([^{};]+)\{\s*outline: none;/g)]
    .flatMap(([, selector]) => selector.split(','))
    .flatMap((s) => /^\s* (\.glim-[\w-]+):focus-visible\s*$/.exec(s)?.[1] ?? []);
  expect(fields).toContain('.glim-input');
  expect(spared).toEqual(expect.arrayContaining(fields));
});
