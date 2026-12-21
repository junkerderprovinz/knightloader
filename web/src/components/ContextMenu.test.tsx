// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { ContextMenu, type MenuGroup } from './ContextMenu';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');

let root: Root;
let host: HTMLDivElement;
let onClose = vi.fn<() => void>();
let toggled = vi.fn<() => void>();

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
  onClose = vi.fn<() => void>();
  toggled = vi.fn<() => void>();
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
});

const glyph = <svg viewBox="0 0 16 16" />;

function groups(): MenuGroup[] {
  return [
    {
      id: 'act',
      items: [
        { id: 'rename', label: 'Rename', icon: glyph, shortcut: 'F2', onSelect: () => {} },
        { id: 'check', label: 'Check again', icon: glyph, detail: '3', onSelect: () => {} },
        {
          id: 'priority',
          label: 'Priority',
          icon: glyph,
          submenu: [
            {
              id: 'p',
              items: [
                { id: 'high', label: 'High', checked: false, onSelect: () => {} },
                { id: 'standard', label: 'Standard', checked: true, onSelect: () => {} },
              ],
            },
          ],
        },
        { id: 'paste', label: 'Paste', icon: glyph, disabled: true },
        { id: 'retry', label: 'Retry failed', icon: glyph, count: 2, onSelect: () => {} },
      ],
    },
    { id: 'show', heading: 'Show', many: true, items: [{ id: 'finished', label: 'Finished', checked: true, onSelect: toggled }] },
  ];
}

// GlimStone tells a menu opened with the mouse from one opened with a key by
// the last input the page saw.
const pointerLast = () => document.dispatchEvent(new Event('pointerdown', { bubbles: true }));
const keyLast = () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Shift', bubbles: true }));

function open() {
  act(() => root.render(<ContextMenu anchor={{ x: 10, y: 10 }} label="Package" groups={groups()} onClose={onClose} />));
}

const menus = () => [...document.querySelectorAll<HTMLElement>('[role="menu"]')];
const row = (name: string) =>
  [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')].find((r) => r.textContent?.includes(name))!;

function hover(el: HTMLElement) {
  act(() => {
    el.dispatchEvent(new MouseEvent('mouseover', { bubbles: true }));
  });
}

function key(el: HTMLElement, name: string) {
  act(() => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true }));
  });
}

describe("the context menu's rows", () => {
  it("are GlimStone's menu rows and carry no ink of their own", () => {
    open();
    expect(menus()[0].classList.contains('glim-menu')).toBe(true);
    for (const name of ['Rename', 'Check again', 'Priority', 'Paste']) expect(row(name).className).toBe('glim-menu-item');
  });

  it('put each glyph, detail, key, count and caret in its own mark', () => {
    open();
    expect(row('Rename').querySelector('.glim-menu-glyph > svg')).not.toBeNull();
    expect(row('Rename').querySelector('kbd.glim-kbd.glim-menu-end')?.textContent).toBe('F2');
    expect(row('Check again').querySelector('.glim-menu-detail')?.textContent).toBe('3');
    expect(row('Retry failed').querySelector('.glim-menu-end.glim-menu-count')?.textContent).toBe('2');
    expect(row('Priority').querySelector('.glim-menu-end.glim-menu-caret svg')).not.toBeNull();
    expect(row('Priority').querySelector('.glim-menu-label')?.textContent).toBe('Priority');
  });

  it('split the groups with a hairline and head a group in the house style', () => {
    open();
    expect(menus()[0].querySelectorAll('.glim-menu-sep')).toHaveLength(1);
    expect(menus()[0].querySelector('.glim-menu-head')?.textContent).toBe('Show');
  });

  it('keep the row of an open submenu as plain as the rest, so the lit fill brings its ink', () => {
    pointerLast();
    open();
    hover(row('Priority'));
    expect(menus()).toHaveLength(2);
    expect(row('Priority').getAttribute('aria-expanded')).toBe('true');
    expect(row('Priority').className).toBe('glim-menu-item');
  });

  it('wash and tick the value in force', () => {
    open();
    hover(row('Priority'));
    const standard = row('Standard');
    expect(standard.getAttribute('role')).toBe('menuitemradio');
    expect(standard.classList.contains('glim-menu-item--current')).toBe(true);
    expect(standard.querySelector('.glim-menu-tick')).not.toBeNull();
    expect(row('High').classList.contains('glim-menu-item--current')).toBe(false);
    expect(row('High').querySelector('.glim-menu-tick')).toBeNull();
  });

  it('give a set that switches independently a box and stay open on a press', () => {
    open();
    const finished = row('Finished');
    expect(finished.getAttribute('role')).toBe('menuitemcheckbox');
    expect(finished.firstElementChild?.classList.contains('glim-checkbox-box')).toBe(true);
    act(() => finished.click());
    expect(toggled).toHaveBeenCalledOnce();
    expect(onClose).not.toHaveBeenCalled();
  });
});

describe('a menu opened with the pointer', () => {
  it('lights no row until a key is pressed in it', () => {
    pointerLast();
    open();
    const menu = menus()[0];
    expect(menu.hasAttribute('data-pointer')).toBe(true);
    expect(document.activeElement).toBe(row('Rename'));
    key(menu, 'ArrowDown');
    expect(menu.hasAttribute('data-pointer')).toBe(false);
    expect(document.activeElement).toBe(row('Check again'));
  });

  it('leaves the focus on the row whose submenu it opened', () => {
    pointerLast();
    open();
    hover(row('Priority'));
    expect(menus()[1].contains(document.activeElement)).toBe(false);
  });
});

describe('a menu opened from the keyboard', () => {
  it('lights its first row at once', () => {
    keyLast();
    open();
    expect(menus()[0].hasAttribute('data-pointer')).toBe(false);
    expect(document.activeElement).toBe(row('Rename'));
  });

  it('moves the focus into a submenu it opens', () => {
    keyLast();
    open();
    const menu = menus()[0];
    key(menu, 'ArrowDown');
    key(menu, 'ArrowDown');
    key(menu, 'ArrowRight');
    expect(document.activeElement).toBe(row('Standard'));
  });
});

describe('a row that cannot be undone', () => {
  let removed = vi.fn<() => void>();

  function openAsking() {
    removed = vi.fn<() => void>();
    const asking: MenuGroup[] = [
      { id: 'act', items: [{ id: 'rename', label: 'Rename', icon: glyph, onSelect: () => {} }] },
      { id: 'gone', items: [{ id: 'remove', label: 'Remove', icon: glyph, shortcut: 'Del', ask: { verb: 'remove' }, onSelect: removed }] },
    ];
    act(() => root.render(<ContextMenu anchor={{ x: 10, y: 10 }} label="Package" groups={asking} onClose={onClose} />));
  }

  it('asks in place on the first press and keeps the menu open', () => {
    openAsking();
    act(() => row('Remove').click());
    expect(removed).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
    const asked = row('Really remove?');
    expect(asked.classList.contains('glim-menu-item--asking')).toBe(true);
    expect(asked.querySelector('kbd')).toBeNull();
    expect(document.activeElement).toBe(asked);
  });

  it('runs on the second press and closes the menu', () => {
    openAsking();
    act(() => row('Remove').click());
    act(() => row('Really remove?').click());
    expect(removed).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
  });

  it('falls back on Escape without closing the menu', () => {
    openAsking();
    act(() => row('Remove').click());
    key(row('Really remove?'), 'Escape');
    expect(row('Remove').classList.contains('glim-menu-item--asking')).toBe(false);
    expect(onClose).not.toHaveBeenCalled();
    expect(removed).not.toHaveBeenCalled();
  });

  it('asks in the language the app is set to', () => {
    localStorage.setItem('kl-lang', 'de');
    removed = vi.fn<() => void>();
    act(() =>
      root.render(
        <I18nProvider>
          <ContextMenu
            anchor={{ x: 10, y: 10 }}
            label="Paket"
            groups={[{ id: 'gone', items: [{ id: 'remove', label: 'Entfernen', ask: { verb: 'remove' }, onSelect: removed }] }]}
            onClose={onClose}
          />
        </I18nProvider>,
      ),
    );
    act(() => row('Entfernen').click());
    expect(row('Wirklich entfernen?')).toBeTruthy();
    localStorage.clear();
  });
});

describe("the menu's stylesheet", () => {
  const squeeze = (css: string) =>
    css
      .replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/\s+/g, ' ')
      .replace(/\s*([{};,>])\s*/g, '$1');
  const rules = (css: string) => [...squeeze(css).matchAll(/[^{}]+\{[^{}]*\}/g)].map(([r]) => r.trim());
  const ours = squeeze(fs.readFileSync('src/index.css', 'utf8'));
  const tokens = fs.readFileSync('node_modules/@glimstone/core/tokens.css', 'utf8');

  it("holds every rule of GlimStone's context menu", () => {
    const start = tokens.indexOf('/* The context menu and the menus of the bar');
    const end = tokens.indexOf("/* The menu bar of a desktop-style app's head row");
    const missing = rules(tokens.slice(start, end)).filter((r) => !ours.includes(r));
    expect(missing).toEqual([]);
  });

  it("holds GlimStone's key cap and the ring a pointer-opened menu hides", () => {
    for (const r of rules(tokens).filter((r) => r.startsWith('.glim-kbd{') || r.startsWith('.glim-menu[data-pointer]')))
      expect(ours).toContain(r);
  });
});
