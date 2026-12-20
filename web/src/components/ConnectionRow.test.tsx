// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { VPN_MARKS } from '../lib/catalogs/vpnMarks';
import { ConnectionRow, type ConnectionTest } from './ConnectionRow';
import { LabelBadge } from './ui';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let phone: boolean;

beforeEach(() => {
  phone = false;
  vi.stubGlobal('matchMedia', () => ({ matches: phone, addEventListener() {}, removeEventListener() {} }));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

const text = { test: 'Test', edit: 'Edit', remove: 'Remove' };
const tile = () => host.querySelector<HTMLElement>('.glim-connection-tile')!;
// Remove's hook stands on the box around GlimStone's button, which takes no attributes of its own.
const button = (which: string) => {
  const hook = host.querySelector(`[data-connection="${which}"]`);
  return hook instanceof HTMLButtonElement ? hook : (hook?.querySelector('button') ?? null);
};

function render(props: { test?: ConnectionTest; onTest?: () => void; onEdit?: () => void; onRemove?: () => void } = {}) {
  act(() =>
    root.render(
      <ConnectionRow name="Mullvad VPN" mark={VPN_MARKS.mullvad} status="Signed in as maria" text={text} {...props} />,
    ),
  );
}

describe('a connection row', () => {
  it('lights a catalog mark on its brand colours and names the row after the service', () => {
    render();
    expect(tile().style.getPropertyValue('--tile')).toBe(VPN_MARKS.mullvad.tile);
    expect(tile().style.getPropertyValue('--tile-ink')).toBe(VPN_MARKS.mullvad.ink);
    expect(host.querySelector('[role="group"]')!.getAttribute('aria-label')).toBe('Mullvad VPN');
    expect(host.querySelector('.glim-connection-status')!.textContent).toBe('Signed in as maria');
  });

  it('lets a wordmark take the width of its tile', () => {
    act(() =>
      root.render(<ConnectionRow name="AllDebrid" mark={{ svg: '<svg></svg>', tile: '#fbc624', ink: '#161616', wordmark: true }} text={text} />),
    );
    expect(host.querySelector('.glim-connection-mark')!.className).toContain('glim-connection-mark--wordmark');
  });

  it('puts the accent behind a mark that brings no colours', () => {
    act(() => root.render(<ConnectionRow name="Backup server" mark={<svg />} text={text} />));
    expect(tile().getAttribute('style')).toBeNull();
  });

  it('marks a badge so the row can size it like its buttons', () => {
    act(() => root.render(<ConnectionRow name="Backup server" mark={<svg />} text={text} badges={<LabelBadge label="Disabled" />} />));
    expect(host.querySelector('.glim-connection-badges .glim-badge')?.textContent).toBe('Disabled');
  });

  it('shows only the buttons it is given handlers for', () => {
    render({ onEdit: () => {} });
    expect(button('edit')).not.toBeNull();
    expect(button('test')).toBeNull();
    expect(button('remove')).toBeNull();
  });

  it("puts the row's own buttons before Test, Edit and Remove", () => {
    act(() =>
      root.render(
        <ConnectionRow
          name="Patreon"
          mark={<svg />}
          text={text}
          actions={[{ id: 'again', label: 'Sign in here', icon: <svg />, onClick: () => {} }]}
          onTest={() => {}}
          onEdit={() => {}}
          onRemove={() => {}}
        />,
      ),
    );
    const order = [...host.querySelectorAll('.glim-connection-actions button')].map((b) =>
      b.closest('[data-connection]')!.getAttribute('data-connection'),
    );
    expect(order).toEqual(['again', 'test', 'edit', 'remove']);
  });

  it("lets an action of the row's own report on itself, as the test does", () => {
    const draw = (state: Partial<ConnectionTest>) =>
      act(() =>
        root.render(
          <ConnectionRow
            name="Seedbox"
            mark={<svg />}
            text={text}
            actions={[{ id: 'mount', label: 'Mount', icon: <svg />, onClick: () => {}, ...state }]}
          />,
        ),
      );
    draw({ busy: true });
    expect(button('mount')!.disabled).toBe(true);
    draw({ tone: 'danger', title: 'The share refused the login' });
    expect(button('mount')!.className).toContain('bg-statusFailWash');
    expect(host.querySelector('[role="status"]')!.textContent).toBe('The share refused the login');
    draw({ tone: 'ok', title: 'Mounted' });
    expect(button('mount')!.className).toContain('bg-statusOkWash');
  });

  it('turns the test green or red with what it found', () => {
    render({ onTest: () => {}, test: { tone: 'ok', title: 'Reached' } });
    expect(button('test')!.className).toContain('bg-statusOkWash');
    expect(host.querySelector('[role="status"]')!.textContent).toBe('Reached');
    render({ onTest: () => {}, test: { tone: 'danger', title: 'Refused' } });
    expect(button('test')!.className).toContain('bg-statusFailWash');
  });

  it('holds the test while it runs', () => {
    render({ onTest: () => {}, test: { busy: true } });
    expect(button('test')!.disabled).toBe(true);
  });

  it('shows the glyphs alone on a phone, each named by its words', () => {
    phone = true;
    render({ onEdit: () => {}, onRemove: () => {} });
    expect(button('edit')!.textContent).toBe('');
    expect(button('edit')!.getAttribute('aria-label')).toBe('Edit');
    expect(button('remove')!.querySelector('.glim-btn-label')).toBeNull();
    expect(button('remove')!.textContent).toBe('Remove');
  });

  it('removes only on a second press of Remove, which asks first', () => {
    const removed = vi.fn();
    render({ onRemove: removed });
    act(() => button('remove')!.click());
    expect(removed).not.toHaveBeenCalled();
    expect(button('remove')!.textContent).toBe('Really remove?');
    act(() => button('remove')!.click());
    expect(removed).toHaveBeenCalledOnce();
  });

  it('lets Remove fall back on Escape or a press elsewhere', () => {
    const removed = vi.fn();
    render({ onEdit: () => {}, onRemove: removed });
    act(() => button('remove')!.click());
    act(() => {
      button('remove')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(button('remove')!.textContent).toBe('Remove');
    act(() => button('remove')!.click());
    act(() => {
      button('edit')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    });
    expect(button('remove')!.textContent).toBe('Remove');
    expect(removed).not.toHaveBeenCalled();
  });
});

describe("a connection row's tile", () => {
  /** The one call of node:fs used here; the web build carries no Node types. */
  interface NodeFs {
    readFileSync(path: string, encoding: 'utf8'): string;
  }
  // Vitest hands a test every stylesheet empty, so the rules are read off the disk.
  const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');
  const css = fs.readFileSync('src/index.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, selector, body]) => ({ selector: selector.trim(), body }));
  const rule = (selector: string) => rules.find((r) => r.selector === selector)?.body;

  it('keeps its edge only toward the name, so no frame runs along the row', () => {
    expect(rule('.glim-connection-tile')).toMatch(/box-shadow:\s*inset -1px 0 0 var\(--tile-edge, transparent\);/);
    expect(rule('[dir="rtl"] .glim-connection-tile')).toMatch(/box-shadow:\s*inset 1px 0 0 var\(--tile-edge, transparent\);/);
  });

  it('puts the state badge at the top end of the row, across from the name that takes the room', () => {
    expect(css).toMatch(/\.glim-connection-head,\s*\.glim-connection-foot\s*\{[^}]*justify-content:\s*flex-end/);
    expect(rule('.glim-connection-head')).not.toMatch(/justify-content/);
    expect(rule('.glim-connection-name')).toMatch(/flex:\s*1 1 12rem/);
  });

  it('keeps a badge a size below the buttons beside it', () => {
    const badge = rule('.glim-connection-badges .glim-badge');
    expect(badge).toMatch(/height:\s*1\.5rem/);
    expect(badge).not.toMatch(/var\(--btn-h\)/);
  });

  it('steps its buttons one surface above the row, hovering to the accent', () => {
    expect(rule('.glim-connection .glim-btn-subtle')).toMatch(/background-color:\s*var\(--stone-surface3\)/);
    expect(rule('.glim-connection .glim-btn-subtle:not(:disabled):is(:hover, :focus-visible)')).toMatch(
      /background-color:\s*var\(--hover\)/,
    );
  });

  it('fills a neutral badge halfway between the well and the buttons, with no ring', () => {
    const neutral = rule('.glim-connection-badges .bg-stone-surface2');
    expect(neutral).toMatch(/background-color:\s*color-mix\(in srgb, var\(--stone-surface2\), var\(--stone-surface3\)\)/);
    expect(neutral).not.toMatch(/box-shadow/);
  });

  it('hides the resting drawing of a logo in one ink, as of every other, beside the lit one', () => {
    expect(rule('.glim-connection-tile :is(.glim-mark-rest, .glim-logo-ink.glim-mark-rest)')).toMatch(/display:\s*none/);
  });
});
