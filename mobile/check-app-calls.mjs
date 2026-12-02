// Every call this app makes tells the instance which version it runs and that
// it shows a Cloudflare Turnstile. The instance keeps both per phone, names
// an app older than it needs on its web interface, and lets its captcha window
// say whether a phone that can show a Turnstile is about.
//
// src/api/appCalls.ts imports nothing at run time, so node strips its types
// and this calls the real function.
//
// Run by hand and by CI, from mobile/: `node check-app-calls.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { withAppVersion } = await import(pathToFileURL(join(here, 'src', 'api', 'appCalls.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  if (got !== want) problems.push(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};

expect('a path without a query', withAppVersion('/api/tasks', '3.0.0'), '/api/tasks?appVersion=3.0.0&appCan=turnstile');
expect(
  'a path with a query keeps it',
  withAppVersion('/api/captcha?watch=image,widget', '3.0.0'),
  '/api/captcha?watch=image,widget&appVersion=3.0.0&appCan=turnstile',
);
expect('a version that needs escaping', withAppVersion('/api/tasks', '3.0.0+test 1'), '/api/tasks?appVersion=3.0.0%2Btest%201&appCan=turnstile');

if (problems.length > 0) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('every call names the app');
