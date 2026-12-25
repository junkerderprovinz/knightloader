// The country dates, times and numbers follow, picked on the Look page and kept
// in this browser like the language.

import { regionLocale } from '@glimstone/core';
import { REGION_KEY } from './windowLook';

let cached = { key: '', locale: '' };

/** storedRegion is the picked country code, or empty to follow the browser. */
export function storedRegion(): string {
  return localStorage.getItem(REGION_KEY) ?? '';
}

export function saveRegion(region: string): void {
  if (region) localStorage.setItem(REGION_KEY, region);
  else localStorage.removeItem(REGION_KEY);
}

/**
 * pageLocale is the locale to format with: the page's language moved to the
 * picked country, or with none picked to the first browser language in it that
 * names one. It serves code outside the i18n provider, and is empty while the
 * page has no language, which leaves the runtime's default in charge.
 */
export function pageLocale(): string {
  const lang = document.documentElement.lang;
  if (!lang) return '';
  // Cached because a long list formats a date per row on every repaint.
  const region = storedRegion();
  const key = `${lang}|${region}`;
  if (cached.key !== key) cached = { key, locale: regionLocale(lang, region) };
  return cached.locale;
}
