// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';

import { takeOlderStyles } from './olderStyles';

function openPage(mixesColours: boolean) {
  vi.stubGlobal('CSS', { supports: () => mixesColours });
  document.head.innerHTML = '<link rel="icon" href="/favicon.svg"><link rel="stylesheet" href="/assets/index.css">';
  takeOlderStyles();
  return [...document.querySelectorAll('link')].map((l) => l.getAttribute('href'));
}

afterEach(() => vi.unstubAllGlobals());

it('swaps the stylesheet in a browser without color-mix', () => {
  expect(openPage(false)[1]).toMatch(/\/assets\/index\.older\.css$/);
});

it('leaves every other link and a current browser alone', () => {
  expect(openPage(false)[0]).toBe('/favicon.svg');
  expect(openPage(true)[1]).toBe('/assets/index.css');
});
