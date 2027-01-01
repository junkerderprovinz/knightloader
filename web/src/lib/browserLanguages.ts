function readable(tag: string): boolean {
  try {
    new Intl.Locale(tag);
    return true;
  } catch {
    return false;
  }
}

/**
 * keepReadableLanguages takes the tags out of navigator.languages that Intl
 * refuses. WebKitGTK reports a desktop with LANG=C as the language "C", and
 * the first region lookup would throw on it before anything is drawn.
 */
export function keepReadableLanguages(): void {
  const tags = navigator.languages.filter(readable);
  if (tags.length === navigator.languages.length) return;
  Object.defineProperty(navigator, 'languages', { configurable: true, value: tags });
}
