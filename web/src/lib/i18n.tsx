import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { regionLocale } from '@glimstone/core';
import { en, type Dict, type TranslationKey } from './locales/en';
import { AVAILABLE, load, loaded } from './locales';
import { interpolate } from './interpolate';
import { saveRegion, storedRegion } from './region';

export type { TranslationKey, Dict };

interface LanguageDef {
  code: string;
  label: string;
  /** The flag GlimStone draws beside the name, a country code or a subdivision such as `es-ct`. */
  flag: string;
  rtl?: boolean;
}

// The catalogue mirrors BombVault's. Only languages with a shipped dictionary
// are offered, so choosing one always gives a translated app.
const CATALOGUE: LanguageDef[] = [
  { code: 'en', label: 'English', flag: 'gb' },
  { code: 'de', label: 'Deutsch', flag: 'de' },
  { code: 'fr', label: 'Français', flag: 'fr' },
  { code: 'es', label: 'Español', flag: 'es' },
  { code: 'it', label: 'Italiano', flag: 'it' },
  { code: 'pt', label: 'Português', flag: 'pt' },
  { code: 'nl', label: 'Nederlands', flag: 'nl' },
  { code: 'pl', label: 'Polski', flag: 'pl' },
  { code: 'ru', label: 'Русский', flag: 'ru' },
  { code: 'uk', label: 'Українська', flag: 'ua' },
  { code: 'cs', label: 'Čeština', flag: 'cz' },
  { code: 'sv', label: 'Svenska', flag: 'se' },
  { code: 'da', label: 'Dansk', flag: 'dk' },
  { code: 'fi', label: 'Suomi', flag: 'fi' },
  { code: 'no', label: 'Norsk', flag: 'no' },
  { code: 'tr', label: 'Türkçe', flag: 'tr' },
  { code: 'el', label: 'Ελληνικά', flag: 'gr' },
  { code: 'hu', label: 'Magyar', flag: 'hu' },
  { code: 'ro', label: 'Română', flag: 'ro' },
  { code: 'ja', label: '日本語', flag: 'jp' },
  { code: 'ko', label: '한국어', flag: 'kr' },
  { code: 'zh', label: '中文', flag: 'cn' },
  { code: 'ar', label: 'العربية', flag: 'sa', rtl: true },
  { code: 'he', label: 'עברית', flag: 'il', rtl: true },
  { code: 'th', label: 'ไทย', flag: 'th' },
  { code: 'vi', label: 'Tiếng Việt', flag: 'vn' },
  { code: 'bg', label: 'Български', flag: 'bg' },
  { code: 'sk', label: 'Slovenčina', flag: 'sk' },
  { code: 'sl', label: 'Slovenščina', flag: 'si' },
  { code: 'hr', label: 'Hrvatski', flag: 'hr' },
  { code: 'sr', label: 'Српски', flag: 'rs' },
  { code: 'lt', label: 'Lietuvių', flag: 'lt' },
  { code: 'lv', label: 'Latviešu', flag: 'lv' },
  { code: 'et', label: 'Eesti', flag: 'ee' },
  { code: 'is', label: 'Íslenska', flag: 'is' },
  // Regional flags, so the three languages of Spain are told apart at a glance.
  { code: 'ca', label: 'Català', flag: 'es-ct' },
  { code: 'gl', label: 'Galego', flag: 'es-ga' },
  { code: 'eu', label: 'Euskara', flag: 'es-pv' },
  { code: 'id', label: 'Bahasa Indonesia', flag: 'id' },
  { code: 'ms', label: 'Bahasa Melayu', flag: 'my' },
  { code: 'hi', label: 'हिन्दी', flag: 'in' },
  { code: 'fa', label: 'فارسی', flag: 'ir', rtl: true },
];

export const LANGUAGES: LanguageDef[] = CATALOGUE.filter((l) => AVAILABLE.includes(l.code));

export type Lang = string;

const STORAGE_KEY = 'kl-lang';

function detect(): Lang {
  const stored = localStorage.getItem(STORAGE_KEY);
  if (stored && AVAILABLE.includes(stored)) return stored;
  // The desktop app opens with the language its installer was set to
  // (desktop/language.go). Kept as a choice, it outlasts the first start.
  const installed = new URLSearchParams(location.search).get('lang');
  if (installed && AVAILABLE.includes(installed)) {
    localStorage.setItem(STORAGE_KEY, installed);
    return installed;
  }
  const nav = navigator.language?.toLowerCase() ?? 'en';
  const exact = LANGUAGES.find((l) => nav === l.code || nav.startsWith(l.code + '-'));
  return exact?.code ?? 'en';
}

function applyDocumentLanguage(code: Lang): void {
  const def = CATALOGUE.find((l) => l.code === code);
  document.documentElement.setAttribute('lang', code);
  document.documentElement.setAttribute('dir', def?.rtl ? 'rtl' : 'ltr');
}

/** Applied at boot so <html lang>/<html dir> are right before first paint. */
export function applyStoredLanguage(): void {
  applyDocumentLanguage(detect());
}

interface I18nAPI {
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string;
  lang: Lang;
  setLang: (l: Lang) => void;
  languages: LanguageDef[];
  /** The locale dates, times and numbers are written in: `lang` moved to the region (lib/region.ts). */
  locale: string;
  /** The picked country code, or empty to follow the browser. */
  region: string;
  setRegion: (region: string) => void;
}

const Ctx = createContext<I18nAPI>({
  t: (k) => en[k],
  lang: 'en',
  setLang: () => {},
  languages: LANGUAGES,
  locale: 'en',
  region: '',
  setRegion: () => {},
});

export const useT = () => useContext(Ctx);

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(detect);
  // The chosen language arrives asynchronously (its chunk has to be fetched);
  // until it does, English stands in rather than the UI showing raw keys.
  const [dict, setDict] = useState<Dict>(() => loaded(detect()) ?? en);

  useEffect(() => {
    applyDocumentLanguage(lang);
    let current = true;
    load(lang).then((d) => {
      if (current) setDict(d);
    });
    return () => {
      current = false;
    };
  }, [lang]);

  const setLang = useCallback((l: Lang) => {
    localStorage.setItem(STORAGE_KEY, l);
    setLangState(l);
  }, []);

  const [region, setRegionState] = useState(storedRegion);
  const setRegion = useCallback((r: string) => {
    saveRegion(r);
    setRegionState(r);
  }, []);
  const locale = useMemo(() => regionLocale(lang, region), [lang, region]);

  const t = useCallback(
    (key: TranslationKey, vars?: Record<string, string | number>) => interpolate(dict[key] ?? en[key], vars),
    [dict],
  );

  return <Ctx.Provider value={{ t, lang, setLang, languages: LANGUAGES, locale, region, setRegion }}>{children}</Ctx.Provider>;
}
