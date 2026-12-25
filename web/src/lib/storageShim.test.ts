// @vitest-environment jsdom
import { describe, expect, it, vi } from 'vitest';
import { storedRegion } from './region';
import { standInForStorage } from './storageShim';
import { getTheme, storedOled } from './theme';
import { lookFragment } from './windowLook';

const throwing = () => {
  throw new DOMException('The document is sandboxed and lacks the allow-same-origin flag.', 'SecurityError');
};

function sandboxed(hash = ''): Window {
  const win = { location: { hash } } as Window;
  Object.defineProperty(win, 'localStorage', { get: throwing, configurable: true });
  Object.defineProperty(win, 'sessionStorage', { get: throwing, configurable: true });
  return win;
}

describe('standInForStorage', () => {
  it('leaves working storage alone', () => {
    const before = window.localStorage;
    standInForStorage();
    expect(window.localStorage).toBe(before);
  });

  it('keeps a sandboxed page working in memory', () => {
    const win = sandboxed();
    const doc = {} as Document;
    Object.defineProperty(doc, 'cookie', { get: throwing, set: throwing, configurable: true });

    standInForStorage(win, doc);

    win.localStorage.setItem('kl-theme', 'dark');
    expect(win.localStorage.getItem('kl-theme')).toBe('dark');
    expect(win.localStorage.length).toBe(1);
    expect(win.sessionStorage.getItem('kl-theme')).toBeNull();
    doc.cookie = 'a=1; Path=/';
    doc.cookie = 'b=2';
    doc.cookie = 'a=3';
    expect(doc.cookie).toBe('a=3; b=2');
  });

  it('starts a sandboxed page with the look its address names', () => {
    const win = sandboxed(lookFragment({ dark: false, oled: true, lang: 'de', region: 'AT' }));
    standInForStorage(win);
    vi.stubGlobal('localStorage', win.localStorage);
    expect(getTheme()).toBe('light');
    expect(storedOled()).toBe(true);
    expect(storedRegion()).toBe('AT');
    expect(localStorage.getItem('kl-lang')).toBe('de');
    vi.unstubAllGlobals();
  });

  it('starts empty where the address names no look', () => {
    const win = sandboxed('#pairing');
    standInForStorage(win);
    expect(win.localStorage.length).toBe(0);
  });
});
