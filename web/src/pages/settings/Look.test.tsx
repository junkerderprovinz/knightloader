// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import type { Settings } from '../../lib/api';
import { applyAccent, followsSystemAccent, setFollowsSystemAccent, setSystemAccent } from '../../lib/appearance';
import { I18nProvider } from '../../lib/i18n';
import { ToastProvider } from '../../lib/toast';
import { SettingsProvider, type SettingsDraft } from './context';
import { Look } from './Look';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { headers: { 'Content-Type': 'application/json' } })));
  setSystemAccent(undefined);
  setFollowsSystemAccent(false);
  document.documentElement.removeAttribute('data-oled');
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

function renderLook(look: Partial<Settings> = {}) {
  const cfg = { shape: 'soft', accent: '#1D99F3', rainbow: false, light: 'edge', glyphs: 'filled', layout: 'cards', ...look } as Settings;
  const patch = vi.fn();
  const draft = { cfg, saved: cfg, patch, patchNow: vi.fn(async () => {}) } as unknown as SettingsDraft;
  act(() =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <SettingsProvider draft={draft} features={{ features: { modules: [], pages: [] }, toggle: vi.fn() }}>
              <Look section="appearance" />
            </SettingsProvider>
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  return patch;
}

const button = (name: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`);
const accent = () => document.documentElement.style.getPropertyValue('--accent');

it('offers the wand only where the device has a colour', () => {
  renderLook();
  expect(button('System colour')).toBeNull();
  act(() => setSystemAccent('#E0383E'));
  expect(button('System colour')).not.toBeNull();
});

it('wears the device colour here without touching the instance accent', () => {
  setSystemAccent('#E0383E');
  const patch = renderLook();
  act(() => button('System colour')!.click());
  expect(followsSystemAccent()).toBe(true);
  expect(accent()).toBe('#E0383E');
  expect(button('System colour')!.getAttribute('aria-pressed')).toBe('true');
  expect(patch).not.toHaveBeenCalledWith(expect.objectContaining({ accent: expect.anything() }));
});

it('goes back to an instance accent when a circle is chosen after the wand', () => {
  setSystemAccent('#E0383E');
  const patch = renderLook();
  act(() => button('System colour')!.click());
  act(() => button('Blue')!.click());
  expect(followsSystemAccent()).toBe(false);
  expect(patch).toHaveBeenCalledWith({ accent: '#1D99F3' });
  act(() => applyAccent('#1D99F3'));
  expect(accent()).toBe('#1D99F3');
});

it('keeps OLED in this browser and out of the instance settings', () => {
  const patch = renderLook();
  const toggle = [...host.querySelectorAll<HTMLButtonElement>('[role="switch"]')].find(
    (s) => s.getAttribute('aria-label') === 'OLED',
  )!;
  act(() => toggle.click());
  expect(document.documentElement.hasAttribute('data-oled')).toBe(true);
  expect(localStorage.getItem('kl-oled')).toBe('1');
  expect(patch).not.toHaveBeenCalledWith(expect.objectContaining({ oled: expect.anything() }));
});

it('shades the lists moderately from the start and keeps another level in this browser', () => {
  const patch = renderLook();
  const level = (name: string) =>
    [...host.querySelectorAll<HTMLElement>('[data-new="list-shade"] [role="tab"]')].find((tab) => tab.textContent?.trim() === name)!;
  const picked = (name: string) => (level(name).getAttribute('aria-selected') ?? level(name).getAttribute('aria-checked')) === 'true';
  expect(picked('Moderate')).toBe(true);
  act(() => level('High contrast').click());
  expect(localStorage.getItem('kl-list-shade')).toBe('strong');
  act(() => level('Off').click());
  expect(localStorage.getItem('kl-list-shade')).toBe('off');
  act(() => level('Moderate').click());
  expect(localStorage.getItem('kl-list-shade')).toBeNull();
  expect(patch).not.toHaveBeenCalled();
});

it('refuses OLED while Light is chosen and keeps it switchable under System', () => {
  localStorage.setItem('kl-theme', 'light');
  renderLook();
  const oled = () =>
    [...host.querySelectorAll<HTMLButtonElement>('[role="switch"]')].find((s) => s.getAttribute('aria-label') === 'OLED')!;
  expect(oled().getAttribute('aria-disabled')).toBe('true');
  act(() => oled().click());
  expect(oled().getAttribute('aria-checked')).toBe('false');
  expect(oled().className).toMatch(/\bglim-shake\b/);
  expect(localStorage.getItem('kl-oled')).toBeNull();

  act(() => [...host.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find((b) => b.textContent === 'System')!.click());
  expect(oled().hasAttribute('aria-disabled')).toBe(false);
  act(() => oled().click());
  expect(oled().getAttribute('aria-checked')).toBe('true');
});

const choice = (picker: string, name: string) =>
  [...host.querySelectorAll<HTMLElement>(`[aria-label="${picker}"] [role="tab"]`)].find((tab) => tab.textContent?.trim() === name)!;
const chosen = (picker: string, name: string) =>
  (choice(picker, name).getAttribute('aria-selected') ?? choice(picker, name).getAttribute('aria-checked')) === 'true';

it('wears the lighting, the icons and the layout the instance holds', () => {
  localStorage.setItem('kl-appearance', JSON.stringify({ light: 'off', glyphs: 'filled', layout: 'cards' }));
  renderLook({ light: 'glow', glyphs: 'line', layout: 'flat' });
  expect(chosen('Lighting', 'Glow')).toBe(true);
  expect(chosen('Icons', 'Line')).toBe(true);
  expect(chosen('Layout', 'Without cards')).toBe(true);
  const root = document.documentElement;
  expect([root.getAttribute('data-light'), root.getAttribute('data-glyphs'), root.getAttribute('data-layout')]).toEqual([
    'glow',
    'line',
    'flat',
  ]);
});

it('saves the lighting, the icons and the layout with the instance', () => {
  const patch = renderLook();
  act(() => choice('Lighting', 'Glow').click());
  expect(patch).toHaveBeenCalledWith({ light: 'glow' });
  act(() => choice('Icons', 'Line').click());
  expect(patch).toHaveBeenCalledWith({ glyphs: 'line' });
  act(() => choice('Layout', 'Without cards').click());
  expect(patch).toHaveBeenCalledWith({ layout: 'flat' });
});
