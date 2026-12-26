// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { dismissedNoticeCount, setNoticeDismissed } from '@glimstone/core';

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

function renderLook(look: Partial<Settings> = {}, section: 'general' | 'appearance' = 'appearance') {
  const cfg = { shape: 'soft', accent: '#1D99F3', rainbow: false, light: 'edge', glyphs: 'filled', layout: 'cards', ...look } as Settings;
  const patch = vi.fn();
  const draft = {
    cfg,
    saved: cfg,
    patch,
    patchNow: vi.fn(async () => {}),
    fieldError: () => undefined,
    showRefusalsAt: () => {},
  } as unknown as SettingsDraft;
  act(() =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <SettingsProvider draft={draft} features={{ features: { modules: [], pages: [] }, toggle: vi.fn() }}>
              <Look section={section} />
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
const accentCircle = (name: string) =>
  host.querySelector<HTMLButtonElement>(`[aria-label="Accent colour"] button[aria-label="${name}"]`);

it('has no card for the window and the tray icon in a browser tab', () => {
  renderLook();
  expect(host.textContent).not.toContain('Window and tray icon');
});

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
  expect(button('System colour')!.getAttribute('aria-checked')).toBe('true');
  expect(patch).not.toHaveBeenCalledWith(expect.objectContaining({ accent: expect.anything() }));
});

it('goes back to an instance accent when a circle is chosen after the wand', () => {
  setSystemAccent('#E0383E');
  const patch = renderLook();
  act(() => button('System colour')!.click());
  act(() => accentCircle('Blue')!.click());
  expect(followsSystemAccent()).toBe(false);
  expect(patch).toHaveBeenCalledWith({ accent: '#1D99F3' });
  act(() => applyAccent('#1D99F3'));
  expect(accent()).toBe('#1D99F3');
});

it('offers the presets as fixed colours and Sunflower as the way back', () => {
  const patch = renderLook({ accent: '#123456' });
  expect(button('Own colour #123456')!.getAttribute('aria-pressed')).toBe('true');
  expect(host.querySelector('[aria-label="Accent colour"] [aria-checked="true"]')).toBeNull();
  act(() => accentCircle('Sunflower')!.click());
  expect(patch).toHaveBeenCalledWith({ accent: '#FCC419' });
  expect(line('Accent colour').querySelector('[aria-label="Default"]')).toBeNull();
});

const tone = (name: string) => host.querySelector<HTMLButtonElement>(`[aria-label="Ground tone"] button[aria-label="${name}"]`)!;

it('wears the ground tone and its strength the instance holds, and remembers them for the next load', () => {
  renderLook({ tone: '#3DDBD9', toneStrength: 'strong' });
  const root = document.documentElement;
  expect(root.style.getPropertyValue('--tone')).toBe('#3DDBD9');
  expect(root.getAttribute('data-tone')).toBe('strong');
  expect(tone('Teal').getAttribute('aria-checked')).toBe('true');
  expect(chosen('Strength', 'Strong')).toBe(true);
  expect(JSON.parse(localStorage.getItem('kl-appearance')!)).toMatchObject({ tone: '#3DDBD9', toneStrength: 'strong' });
});

it('lets the stone follow the accent at a soft lean until told otherwise', () => {
  renderLook({ tone: '', toneStrength: 'soft' });
  expect(document.documentElement.style.getPropertyValue('--tone')).toBe('');
  expect(document.documentElement.getAttribute('data-tone')).toBe('soft');
  expect(tone('Like the accent').getAttribute('aria-checked')).toBe('true');
});

it('saves the ground tone and its strength with the instance', () => {
  const patch = renderLook({ tone: '#3DDBD9', toneStrength: 'soft' });
  act(() => tone('Blue').click());
  expect(patch).toHaveBeenCalledWith({ tone: '#1D99F3' });
  act(() => tone('Like the accent').click());
  expect(patch).toHaveBeenCalledWith({ tone: '' });
  act(() => choice('Strength', 'Neutral').click());
  expect(patch).toHaveBeenCalledWith({ toneStrength: 'neutral' });
});

it('puts the ground tone\'s strength under OLED and its colours under the accent', () => {
  renderLook();
  const first = host.querySelector('[data-new="display-card"]')!;
  const strength = first.querySelector('[aria-label="Strength"]');
  const oled = first.querySelector('[data-new="oled"]');
  expect(strength).not.toBeNull();
  expect(oled!.compareDocumentPosition(strength!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  const colours = host.querySelector('[aria-label="Accent colour"]')!;
  const ground = host.querySelector('[aria-label="Ground tone"]')!;
  expect(first.contains(ground)).toBe(false);
  expect(colours.compareDocumentPosition(ground) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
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

const line = (name: string) => host.querySelector<HTMLElement>(`[role="radiogroup"][aria-label="${name}"]`)!;
const disc = (name: string, colour: string) => line(name).querySelector<HTMLButtonElement>(`[role="radio"][aria-label="${colour}"]`)!;

it('offers each speed line the colours of the accent row after its default', () => {
  renderLook({ accent: '#1D99F3', downloadLine: '', seedingLine: '' });
  const colours = (name: string) => [...line(name).querySelectorAll('[role="radio"]')].map((d) => d.getAttribute('aria-label'));
  expect(colours('Download graph')).toEqual(['Default colour', ...colours('Accent colour')]);
  expect(colours('Upload graph')).toEqual(colours('Download graph'));
  expect(disc('Download graph', 'Default colour').getAttribute('aria-checked')).toBe('true');
});

it('stores the colour picked for a speed line, and nothing for its default', () => {
  const patch = renderLook({ accent: '#1D99F3', downloadLine: '#E0383E' });
  expect(disc('Download graph', 'Default colour').getAttribute('aria-checked')).toBe('false');
  act(() => disc('Download graph', 'Green').click());
  expect(patch).toHaveBeenCalledWith({ downloadLine: expect.stringMatching(/^#[0-9a-f]{6}$/i) });
  act(() => disc('Download graph', 'Default colour').click());
  expect(patch).toHaveBeenCalledWith({ downloadLine: '' });
});

it('lays the speed lines out as rows of the colours card', () => {
  renderLook();
  expect(line('Accent colour').closest('.glim-card')).toBe(line('Upload graph').closest('.glim-card'));
  expect(line('Upload graph').closest('.glim-subcard')).toBeNull();
});

it('offers the language as GlimStone\'s picker, each language beside its flag', () => {
  renderLook();
  const picker = host.querySelector('[data-glim="LanguagePicker"]')!;
  expect(picker.textContent).toContain('English');
  expect(picker.querySelector('.glim-flag[data-flag="gb"]')).not.toBeNull();
});

it('shows speeds in MB/s until the instance is told to show them in Mbit/s', () => {
  const patch = renderLook();
  const choice = host.querySelector('[data-glim="SpeedUnitChoice"]')!;
  expect(choice.querySelector('[aria-pressed="true"], [aria-selected="true"], [aria-checked="true"]')?.textContent).toBe('MB/s');
  const bits = [...choice.querySelectorAll('button')].find((b) => b.textContent === 'Mbit/s')!;
  act(() => bits.click());
  expect(patch).toHaveBeenCalledWith({ speedUnit: 'bits' });
});

it('names the country dates follow, the browser\'s until one is picked', () => {
  renderLook();
  expect(host.querySelector('[data-glim="RegionPicker"]')!.textContent).toContain('Automatic (United States)');
  act(() => root.unmount());

  localStorage.setItem('kl-region', 'DE');
  root = createRoot(host);
  renderLook();
  expect(host.querySelector('[data-glim="RegionPicker"]')!.textContent).toContain('Germany');
});

const showHidden = () =>
  [...host.querySelectorAll('button')].find((b) => b.textContent === 'Show hidden notices again');

it('offers to show hidden notices again while one is hidden, and brings them back', () => {
  renderLook({}, 'general');
  expect(showHidden()).toBeUndefined();

  act(() => setNoticeDismissed('pairing-no-password', true));
  act(() => showHidden()!.click());
  expect(dismissedNoticeCount()).toBe(0);
  expect(showHidden()).toBeUndefined();
});

it('sets the labels of the buttons, the sidebar and the tabs, and leaves the bottom bar to its glyphs', () => {
  renderLook();
  const card = host.querySelector('[data-new="button-labels"]')!;
  const rows = [...card.querySelectorAll('[role="tablist"], [role="group"]')].map((s) => s.getAttribute('aria-label'));
  expect(rows).toEqual(['Buttons', 'Sidebar', 'Tabs']);
});
