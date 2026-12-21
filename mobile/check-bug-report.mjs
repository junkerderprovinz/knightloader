// The phone's bug report: phone.txt goes into the instance's ZIP and leaves
// every file of the instance as it was, and without the instance's part the
// report is phone.txt alone with the reason under it.
//
// testdata/diagnostics-bundle.zip was written by Go's archive/zip, deflated
// and with data descriptors, as the instance writes its bundle. The ZIPs are
// read back here by hand and checked with node's own CRC and inflate.
//
// Run by hand and by CI, from mobile/: `node check-bug-report.mjs`
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { crc32, inflateRawSync } from 'node:zlib';

const here = dirname(fileURLToPath(import.meta.url));
const api = join(here, 'src', 'api');
const dir = mkdtempSync(join(tmpdir(), 'bug-report-'));
let report;
try {
  writeFileSync(join(dir, 'sha256.mjs'), stripTypeScriptTypes(readFileSync(join(api, 'sha256.ts'), 'utf8')));
  writeFileSync(
    join(dir, 'bugReport.mjs'),
    stripTypeScriptTypes(readFileSync(join(api, 'bugReport.ts'), 'utf8')).replace(`'./sha256'`, `'./sha256.mjs'`),
  );
  report = await import(pathToFileURL(join(dir, 'bugReport.mjs')).href);
} finally {
  rmSync(dir, { recursive: true, force: true });
}

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const x = JSON.stringify(want);
  if (g !== x) problems.push(`${what}: got ${g}, want ${x}`);
};

/** The files of a ZIP by name, each read through its local header. */
function unzip(zip) {
  const v = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  let end = zip.length - 22;
  while (end >= 0 && v.getUint32(end, true) !== 0x06054b50) end--;
  if (end < 0) throw new Error('no end record');
  const count = v.getUint16(end + 10, true);
  let at = v.getUint32(end + 16, true);
  const files = {};
  for (let i = 0; i < count; i++) {
    if (v.getUint32(at, true) !== 0x02014b50) throw new Error(`entry ${i} of the central directory has no signature`);
    const method = v.getUint16(at + 10, true);
    const crc = v.getUint32(at + 16, true);
    const packed = v.getUint32(at + 20, true);
    const nameLen = v.getUint16(at + 28, true);
    const skip = nameLen + v.getUint16(at + 30, true) + v.getUint16(at + 32, true);
    const local = v.getUint32(at + 42, true);
    const name = Buffer.from(zip.subarray(at + 46, at + 46 + nameLen)).toString('utf8');
    if (v.getUint32(local, true) !== 0x04034b50) throw new Error(`${name} has no local header where the directory says`);
    const data = local + 30 + v.getUint16(local + 26, true) + v.getUint16(local + 28, true);
    const raw = zip.subarray(data, data + packed);
    const bytes = method === 8 ? new Uint8Array(inflateRawSync(raw)) : raw;
    if (crc32(bytes) !== crc) throw new Error(`${name} does not match its CRC`);
    files[name] = Buffer.from(bytes).toString('utf8');
    at += 46 + skip;
  }
  return files;
}

const read = (what, zip) => {
  try {
    return unzip(zip);
  } catch (e) {
    problems.push(`${what}: ${e.message}`);
    return {};
  }
};

const now = new Date(Date.UTC(2026, 11, 21, 9, 30, 15));
const phone = 'app:      1.0.0 (versionCode 1)\nplatform: android 35\nlanguage: de\nlook:     theme=dark';
const bundle = new Uint8Array(readFileSync(join(here, 'testdata', 'diagnostics-bundle.zip')));
const own = unzip(bundle);

expect('the checksum of the standard check string', report.crc32(new TextEncoder().encode('123456789')), 0xcbf43926);
expect('the name the instance gives its ZIP', report.reportName(now), 'knightloader-diagnostics-20261221T093015Z.zip');

{
  const zip = await report.reportZip(phone, async () => bundle, now);
  const files = read('the instance ZIP with phone.txt', zip);
  expect('the instance files and phone.txt behind them', Object.keys(files), [...Object.keys(own), 'phone.txt']);
  for (const name of Object.keys(own)) expect(`${name} as the instance wrote it`, files[name], own[name]);
  expect('phone.txt holds the phone lines and nothing more', files['phone.txt'], phone);
  const v = new DataView(bundle.buffer);
  let end = bundle.length - 22;
  while (v.getUint32(end, true) !== 0x06054b50) end--;
  const head = v.getUint32(end + 16, true);
  expect('the instance files stay byte for byte', Buffer.compare(zip.subarray(0, head), bundle.subarray(0, head)), 0);
}

const missing = async (what, instance, line) => {
  const files = read(what, await report.reportZip(phone, instance, now));
  expect(`${what}: phone.txt alone`, Object.keys(files), ['phone.txt']);
  expect(`${what}: the reason under the phone lines`, files['phone.txt'], `${phone}\ninstance: not included, ${line}`);
};
const refused = (status, code, message) => async () => {
  throw Object.assign(new Error(message), { status, code });
};
await missing('without an instance', null, 'no instance is connected');
await missing(
  'a paired phone',
  refused(403, 'ownLoginNeeded', 'sign in on the instance itself'),
  'the instance gives its bug report to its own web interface only',
);
await missing('without a session', refused(401, undefined, 'unauthorized'), 'the instance asked for a sign-in');
await missing('an instance out of reach', refused(undefined, undefined, 'relay: the instance did not answer in time'), 'relay: the instance did not answer in time');
await missing('an answer that is no ZIP', async () => new TextEncoder().encode('<html>proxy error</html>'), 'the instance answered with something that is no ZIP');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('bug report: ok');
