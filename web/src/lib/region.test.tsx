// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { fmtDate } from './format';
import { I18nProvider, applyStoredLanguage, useT } from './i18n';
import { pageLocale } from './region';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const AUTUMN = '2026-10-30T12:00:00Z';

let root: Root;
let host: HTMLDivElement;
let pick: (region: string) => void;

function Probe() {
  const { locale, setRegion } = useT();
  pick = setRegion;
  return <span data-locale={locale}>{fmtDate(AUTUMN)}</span>;
}

function draw() {
  applyStoredLanguage();
  act(() =>
    root.render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    ),
  );
}

const shown = () => host.querySelector('span')!;

beforeEach(() => {
  localStorage.clear();
  vi.spyOn(navigator, 'language', 'get').mockReturnValue('en-US');
  vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['en-US']);
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

describe('the region', () => {
  it('follows the browser while none is picked', () => {
    draw();
    expect(shown().dataset.locale).toBe('en-US');
    expect(shown().textContent).toContain('10/30/2026');
  });

  it('moves dates to the picked country and keeps it for the next visit', () => {
    draw();
    act(() => pick('GB'));
    expect(shown().dataset.locale).toBe('en-GB');
    expect(shown().textContent).toContain('30/10/2026');
    expect(localStorage.getItem('kl-region')).toBe('GB');

    act(() => root.unmount());
    root = createRoot(host);
    draw();
    expect(pageLocale()).toBe('en-GB');
  });

  it('keeps the language and changes only how it writes dates', () => {
    localStorage.setItem('kl-lang', 'de');
    localStorage.setItem('kl-region', 'CH');
    draw();
    expect(document.documentElement.lang).toBe('de');
    expect(shown().dataset.locale).toBe('de-CH');
  });

  it('goes back to the browser when Automatic is picked again', () => {
    localStorage.setItem('kl-region', 'GB');
    draw();
    act(() => pick(''));
    expect(localStorage.getItem('kl-region')).toBeNull();
    expect(shown().textContent).toContain('10/30/2026');
  });
});
