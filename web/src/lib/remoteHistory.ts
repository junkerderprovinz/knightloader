import { inRemoteWindow } from './basePath';

/**
 * keepPageInHistory lets the router change the page where the browser refuses
 * a new address. The remote window has no origin of its own, and in such a
 * document WebKit and Chromium before 123 throw on one. The page goes into the
 * history entry's `masked` field there, which the router reads ahead of the
 * address.
 */
export function keepPageInHistory(): void {
  if (!inRemoteWindow()) return;
  for (const change of ['pushState', 'replaceState'] as const) {
    const native = history[change].bind(history);
    history[change] = (state, unused, url) => {
      try {
        native(state, unused, url);
      } catch (err) {
        if (url == null || (err as DOMException).name !== 'SecurityError') throw err;
        const { pathname, search, hash } = new URL(url, location.href);
        native({ ...state, masked: { pathname, search, hash } }, unused);
      }
    };
  }
}
