// The remote window's page has an origin of its own: it reads nothing this
// browser keeps and keeps nothing itself, and its frame or web view may call a
// dark device light. So whoever opens it names the look in its address.

export const THEME_KEY = 'kl-theme';
export const OLED_KEY = 'kl-oled';
export const LANG_KEY = 'kl-lang';
export const REGION_KEY = 'kl-region';

export interface WindowLook {
  dark: boolean;
  oled: boolean;
  lang: string;
  /** The picked country code, or empty to follow the browser. */
  region?: string;
}

/** lookFragment is the end of a window's address that names the look it opens in. */
export function lookFragment({ dark, oled, lang, region }: WindowLook): string {
  const given = new URLSearchParams({ theme: dark ? 'dark' : 'light', lang });
  if (oled) given.set('oled', '1');
  if (region) given.set('region', region);
  return `#${given}`;
}

/** handedLook is the look a window's address names, under the keys the page keeps its choices by. */
export function handedLook(hash: string): [string, string][] {
  const given = new URLSearchParams(hash.slice(1));
  const names = { theme: THEME_KEY, oled: OLED_KEY, lang: LANG_KEY, region: REGION_KEY };
  return Object.entries(names).flatMap(([name, key]): [string, string][] => {
    const value = given.get(name);
    return value ? [[key, value]] : [];
  });
}
