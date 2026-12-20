// The app's counterpart to web/src/lib/untranslatedKeys.test.ts. A key added in
// English and seeded into the other catalogues reads the same in all of them,
// and check-untranslated.mjs accepts that while the ledger lists it as owed.
// This check does not read the ledger, so a seeded key fails until somebody
// translates it. de.ts is written by hand and never seeded, so it is left out.
//
// Run: node mobile/check-untranslated-keys.mjs
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const dir = join(dirname(fileURLToPath(import.meta.url)), 'src/i18n');

/** Keys that read the same in every language: names, codes and strings without words. */
const SAME_EVERYWHERE = new Set([
  'addDownload.placeholder',
  'collector.filtered.origin.cnl',
  'instance.routeYggdrasil',
  'settings.aboutDiscord',
  'settings.aboutGithub',
  'settings.aboutPaypal',
  'settings.oled',
  'settings.picker.hex',
  'subs.kind.mediathek',
  'subs.mtQuality.hd',
  'subs.sponsorBlockCard',
]);

function entries(file) {
  const out = new Map();
  let key = null;
  let buf = [];
  const close = () => {
    if (key !== null) out.set(key, buf.join(' '));
    key = null;
    buf = [];
  };
  for (const line of readFileSync(join(dir, file), 'utf8').split('\n')) {
    const start = line.match(/^ {2}'([^']+)':\s*(.*)$/);
    if (start) {
      close();
      key = start[1];
      buf = start[2] ? [start[2]] : [];
      if (/,\s*$/.test(start[2])) close();
      continue;
    }
    if (key === null) continue;
    if (/^\s*(\/\/|\/\*|\}|$)/.test(line)) {
      close();
      continue;
    }
    buf.push(line.trim());
    if (/,\s*$/.test(line)) close();
  }
  close();
  return out;
}

const en = entries('en.ts');
const seeded = readdirSync(dir)
  .filter((f) => /^[a-z]{2}\.ts$/.test(f) && f !== 'en.ts' && f !== 'de.ts')
  .map(entries);

const english = [...en]
  .filter(([key, text]) => !SAME_EVERYWHERE.has(key) && seeded.every((d) => d.get(key) === text))
  .map(([key]) => key);

const stale = [...SAME_EVERYWHERE].filter((key) => !en.has(key));

if (english.length || stale.length) {
  for (const key of english) console.log(`${key}: still the English text in all ${seeded.length} seeded catalogues`);
  for (const key of stale) console.log(`${key}: listed as the same everywhere, but en.ts no longer has it`);
  process.exit(1);
}

console.log(`ok: no key is left in English across the ${seeded.length} seeded catalogues`);
