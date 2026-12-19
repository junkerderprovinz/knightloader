import { describe, expect, it } from 'vitest';

interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

// Vitest hands a test every stylesheet empty, so the tokens are read off the disk.
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule(
  'node:fs',
);
const css = fs.readFileSync('src/index.css', 'utf8');

function spinSeconds(block: RegExp): number {
  const body = css.match(block)?.[1];
  const value = body?.match(/--motion-spin-dur:\s*([\d.]+)s;/)?.[1];
  if (!value) throw new Error(`no --motion-spin-dur in ${block}`);
  return Number(value);
}

describe('the busy ring', () => {
  it('turns briskly enough at every moving level that a wait reads as work', () => {
    expect(spinSeconds(/:root\[data-motion="subtle"\]\s*\{([^}]*)\}/)).toBeLessThanOrEqual(1.2);
    expect(spinSeconds(/\/\* The top visible level[^]*?:root\s*\{([^}]*)\}/)).toBeLessThan(1.2);
    expect(spinSeconds(/:root\[data-motion="storm"\]\s*\{([^}]*)\}/)).toBeLessThan(0.9);
  });

  it('starts the inner arc ahead outside the property it turns, so a lap ends where the next begins', () => {
    const inner = css.match(/\.glim-busy-ring-arc--inner\s*\{([^}]*)\}/)?.[1] ?? '';
    expect(inner).not.toMatch(/transform:/);
    expect(inner).toMatch(/rotate:\s*-0\.4turn;/);
  });
});
