// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider, applyStoredLanguage } from '../lib/i18n';
import { load } from '../lib/locales';
import { type AccountTraffic, TrafficLine } from './AccountConnection';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 10, 15, 10, 0));
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  localStorage.clear();
  vi.useRealTimers();
});

/** The line's text with the app set to lang, applied as the boot does. */
async function line(traffic: AccountTraffic, lang = 'en'): Promise<string> {
  localStorage.setItem('kl-lang', lang);
  applyStoredLanguage();
  await load(lang);
  act(() =>
    root.render(
      <I18nProvider>
        <TrafficLine traffic={traffic} />
      </I18nProvider>,
    ),
  );
  return host.textContent ?? '';
}

it('words a remainder with no stated total in the units every size uses', async () => {
  expect(await line({ leftKnown: true, left: 84_256_000 })).toBe('84 MB left');
});

it('shows a spent remainder as zero rather than as missing', async () => {
  expect(await line({ leftKnown: true, left: 0 })).toBe('0 B left');
});

it('words a small allowance as what is left of its total', async () => {
  expect(await line({ limit: 98_828_288, used: 98_828_288 - 88_348_718 })).toBe('88 MB of 99 MB left');
});

it("names a reset later today as a time in the app's language", async () => {
  const at = new Date(2026, 10, 15, 18, 24);
  expect(await line({ leftKnown: true, left: 0, resetsAt: at.toISOString() }, 'en')).toMatch(/^0 B left6:24:00\sPM$/);
});

it("names a reset on another day with its date in the app's language", async () => {
  const at = new Date(2026, 10, 16, 18, 24);
  expect(await line({ leftKnown: true, left: 0, resetsAt: at.toISOString() }, 'de')).toBe('Noch 0 B16.11.2026, 18:24');
});
