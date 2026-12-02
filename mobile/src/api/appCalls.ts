// What every call of this app says about the app, for the instance to keep per
// phone (internal/api's noteAppCall). The relay carries no headers, so it goes
// on the query.
//
// It imports nothing at run time, so check-app-calls.mjs can load it in node.

/** withAppVersion is path with this app's version and its Turnstile on it. */
export function withAppVersion(path: string, version: string): string {
  const sep = path.includes('?') ? '&' : '?';
  return `${path}${sep}appVersion=${encodeURIComponent(version)}&appCan=turnstile`;
}
