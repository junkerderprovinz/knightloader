// The phone's settings follow the web's (web/src/pages/settings/groups.ts):
// the same groups in the same order, each page under the web's own id and
// name, so a setting is found in the same place on both. A page the phone has
// nothing for is left out.
//
// Run by hand and by CI, from mobile/: `node check-settings-pages.mjs`
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const load = (...path) => import(pathToFileURL(join(here, ...path)).href);
const { SETTINGS_GROUPS: web } = await load('..', 'web', 'src', 'pages', 'settings', 'groups.ts');
const { SETTINGS_GROUPS: phone = [] } = await load('src', 'routes.ts');

const problems = [];
const same = (what, got, want) => {
  if (JSON.stringify(got) !== JSON.stringify(want)) problems.push(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};

same("the groups in the web's order", phone.map((g) => g.id), web.map((g) => g.id));
for (const g of phone) {
  const pages = web.find((w) => w.id === g.id)?.pages ?? [];
  same(`the pages of ${g.id}`, g.pages, pages.filter((p) => g.pages.includes(p)));
}

/** The one-line strings of a catalogue. */
function strings(...path) {
  const out = new Map();
  for (const [, key, value] of readFileSync(join(here, ...path), 'utf8').matchAll(/^ {2}'([^']+)':\s*(['"].*['"]),/gm)) {
    out.set(key, new Function(`return ${value}`)());
  }
  return out;
}

const named = [
  ...phone.map((g) => `settings.group.${g.id}`),
  ...phone.flatMap((g) => g.pages.map((p) => `settings.nav.${p}`)),
];
const locales = ['..', 'web', 'src', 'lib', 'locales'];
for (const file of readdirSync(join(here, ...locales)).filter((f) => /^[a-z]{2}\.ts$/.test(f))) {
  const there = strings(...locales, file);
  const ours = strings('src', 'i18n', file);
  for (const key of named) if (ours.get(key) !== there.get(key)) problems.push(`${file} ${key}: ${ours.get(key)}, on the web ${there.get(key)}`);
}

if (problems.length) {
  console.error("The phone's settings pages:\n" + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log(`settings pages ok: ${phone.reduce((n, g) => n + g.pages.length, 0)} pages in the web's ${phone.length} groups`);
