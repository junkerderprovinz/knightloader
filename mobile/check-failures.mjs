// A failed row says in the reader's language what went wrong and what to do,
// from the code the instance sends (internal/core/errorcode.go), and keeps the
// instance's own sentence for a report.
//
// src/api/taskError.ts imports nothing at run time, so node strips its types
// and these checks call the real function with the English catalogue. Every
// code the instance can send is read from the Go source, so a code added there
// without words here fails the check instead of reading untranslated.
//
// Run by hand and by CI, from mobile/: `node check-failures.mjs`
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { explainFailure } = await import(pathToFileURL(join(here, 'src', 'api', 'taskError.ts')).href);
const { en } = await import(pathToFileURL(join(here, 'src', 'i18n', 'en.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const t = (key, vars = {}) => Object.entries(vars).reduce((s, [k, v]) => s.replaceAll(`{${k}}`, String(v)), en[key]);

const damaged = explainFailure(t, {
  error: 'extract: Vier.minus.drei.part1.rar: rardecode: bad block header',
  errorCode: 'archiveDamaged',
  errorParams: { part: 'Vier.minus.drei.part1.rar' },
});
expect('a damaged part is named', damaged?.line, 'Vier.minus.drei.part1.rar is damaged.');
expect('and says what to do', damaged?.next, 'Download Vier.minus.drei.part1.rar again, or get it from another mirror.');
expect('and keeps the sentence', damaged?.raw, 'extract: Vier.minus.drei.part1.rar: rardecode: bad block header');

expect(
  'a set the built-in reader could not unpack goes to UnRAR first',
  explainFailure(t, {
    error: 'x',
    errorCode: 'archiveDamaged',
    errorParams: { part: 'Vier.part2.rar', unrar: 'none' },
  })?.next,
  en['failure.noUnrar.next'],
);

expect(
  'a value the instance left out comes from the row',
  explainFailure(t, { error: 'x', errorCode: 'archiveDamaged' }, { part: 'film.part1.rar' })?.line,
  'film.part1.rar is damaged.',
);
expect(
  'nothing recognised reads in the instance\'s own words',
  explainFailure(t, { error: 'rapidgator: error code 7731' })?.line,
  'rapidgator: error code 7731',
);
expect(
  'yt-dlp\'s own prefixes stay off the line',
  explainFailure(t, { error: 'yt-dlp: ERROR: [generic] Got HTTP Error 403 caused by Cloudflare anti-bot challenge' })?.line,
  'Got HTTP Error 403 caused by Cloudflare anti-bot challenge',
);
expect(
  'a row stored before codes existed reads by its reason',
  explainFailure(t, { error: 'http request fail, code:404', reason: 'gone' })?.line,
  en['failure.gone.line'],
);
expect(
  'a code from a newer instance reads in its own words',
  explainFailure(t, { error: 'x', errorCode: 'somethingNew', reason: 'gone' })?.line,
  'x',
);
expect(
  'a code from a newer instance without words reads as the general sentence',
  explainFailure(t, { errorCode: 'somethingNew' })?.line,
  en['failure.unknown.line'],
);
expect('a row that has not failed says nothing', explainFailure(t, {}), null);

const rejected = explainFailure(t, {
  error: 'rejected by link filter rule "no samples"',
  rejectCode: 'filterRule',
  rejectParams: { rule: 'no samples' },
});
expect('a link the filter rejected names the rule', rejected?.line, 'rejected by link filter rule "no samples"');
expect('and says how to let it through', rejected?.next, en['failure.filterRule.next']);
expect(
  'a torrent the tracker ban rejected names the tracker',
  explainFailure(t, { error: 'x', rejectCode: 'bannedTracker', rejectParams: { host: 'tracker.example' } })?.line,
  'announces tracker.example, which is on the banned trackers list',
);
expect(
  'a file the system refused is named',
  explainFailure(t, { error: 'x', errorCode: 'noPermission', errorParams: { path: '/config/cookies.txt' } })?.line,
  'KnightLoader is not allowed to access /config/cookies.txt.',
);

const inData = explainFailure(t, {
  error: "not downloaded: /data/tools is inside KnightLoader's data folder; choose a folder outside it",
  errorCode: 'dataFolder',
  errorParams: { path: '/data/tools' },
});
expect(
  'a data folder refusal is worded with the folder it names',
  inData?.line,
  "/data/tools is in KnightLoader's data folder, and downloads may not go there.",
);
expect('and says where to choose another', inData?.next, en['failure.dataFolder.next']);
const { de } = await import(pathToFileURL(join(here, 'src', 'i18n', 'de.ts')).href);
const tDe = (key, vars = {}) => Object.entries(vars).reduce((s, [k, v]) => s.replaceAll(`{${k}}`, String(v)), de[key]);
expect(
  'and in German',
  explainFailure(tDe, { error: 'x', errorCode: 'dataFolder', errorParams: { path: '/data/tools' } })?.line,
  '/data/tools liegt im Datenordner von KnightLoader, und dort dürfen keine Downloads hin.',
);

// A download stopped because a volume ran out names the volume, and the row's
// own backend is never taken for the service.
const quota = { error: 'rapidgator: the daily volume is used up', errorCode: 'quotaUsed', reason: 'limit' };
expect(
  'a spent debrid volume names the service and the hoster',
  explainFailure(t, { ...quota, errorParams: { host: 'rapidgator.net', service: 'Debrid-Link' } }, { service: 'Rapidgator' })
    ?.line,
  'The Debrid-Link download volume for rapidgator.net is used up.',
);
expect(
  'a spent hoster login names the login',
  explainFailure(t, { ...quota, errorParams: { host: 'rapidgator.net' } }, { service: 'Rapidgator' })?.line,
  'The download volume of your rapidgator.net account is used up.',
);
expect(
  'and in German',
  explainFailure(tDe, { ...quota, errorParams: { host: 'rapidgator.net', service: 'Debrid-Link' } })?.line,
  'Das Download-Volumen bei Debrid-Link für rapidgator.net ist aufgebraucht.',
);

// Midday UTC, so the day is the same in every time zone the check runs in.
const resets = explainFailure(t, { ...quota, errorParams: { host: 'rapidgator.net', resetsAt: '2026-11-17T12:00:00Z' } })?.next ?? '';
if (!/\b2026\b/.test(resets)) problems.push(`a reset time carries the year in full: got ${JSON.stringify(resets)}`);

const go = readFileSync(join(here, '..', 'internal', 'core', 'errorcode.go'), 'utf8');
const codes = [...go.matchAll(/ErrorCode = "(\w+)"/g)].map((m) => m[1]);
if (codes.length < 20) problems.push(`found only ${codes.length} codes in internal/core/errorcode.go`);
for (const code of codes) {
  const got = explainFailure(t, { error: 'x', errorCode: code });
  if (!got || got.line === en['failure.unknown.line']) problems.push(`the instance's code ${code} has no words in the app`);
}

// A row stored before codes existed reads by its reason, as the code the
// instance gives that reason (core.Reason.Code), so both are read from Go.
const task = readFileSync(join(here, '..', 'internal', 'core', 'task.go'), 'utf8');
const reasonValues = new Map([...task.matchAll(/(Reason\w+) +Reason = "(\w+)"/g)].map((m) => [m[1], m[2]]));
const codeValues = new Map([...go.matchAll(/(Code\w+) +ErrorCode = "(\w+)"/g)].map((m) => [m[1], m[2]]));
const pairs = [...go.matchAll(/case (Reason\w+):\s+return (Code\w+)/g)];
if (pairs.length < 10) problems.push(`found only ${pairs.length} reasons with a code in internal/core/errorcode.go`);
for (const [, reason, code] of pairs) {
  expect(
    `${reason} reads as ${code}`,
    explainFailure(t, { error: 'x', reason: reasonValues.get(reason) })?.line,
    explainFailure(t, { error: 'x', errorCode: codeValues.get(code) })?.line,
  );
}

if (problems.length > 0) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`failure wording holds (${codes.length} codes)`);
