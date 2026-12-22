// Every call this app makes tells the instance which version it runs, on which
// Android, and that it shows a Cloudflare Turnstile. The instance keeps them per
// phone, shows them on the phone's card, names an app older than it needs on its
// web interface, and lets its captcha window say whether a phone that can show a
// Turnstile is about.
//
// src/api/appCalls.ts imports nothing at run time, so node strips its types
// and this calls the real function.
//
// Run by hand and by CI, from mobile/: `node check-app-calls.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { withAppFacts } = await import(pathToFileURL(join(here, 'src', 'api', 'appCalls.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  if (got !== want) problems.push(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};

expect('a path without a query', withAppFacts('/api/tasks', '3.0.0', 'Android 16'), '/api/tasks?appVersion=3.0.0&appSystem=Android%2016&appCan=turnstile');
expect(
  'a path with a query keeps it',
  withAppFacts('/api/captcha?watch=image,widget', '3.0.0', 'Android 16'),
  '/api/captcha?watch=image,widget&appVersion=3.0.0&appSystem=Android%2016&appCan=turnstile',
);
expect('a version that needs escaping', withAppFacts('/api/tasks', '3.0.0+test 1', 'Android 16'), '/api/tasks?appVersion=3.0.0%2Btest%201&appSystem=Android%2016&appCan=turnstile');

if (problems.length > 0) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('every call names the app');
