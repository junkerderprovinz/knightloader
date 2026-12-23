import type { TranslationKey } from './i18n';

/** passwordPath names the settings page where the password is set. */
export function passwordPath(t: (key: TranslationKey) => string): string {
  return [t('settings.title'), t('settings.nav.access')].join(' > ');
}
