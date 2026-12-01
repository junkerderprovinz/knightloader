import { expect, it } from 'vitest';

import { SPONSORBLOCK_CATEGORIES } from './api';
import { AVAILABLE } from './locales';

// The phone app names subscriptions and the SponsorBlock categories too, so a
// person who sets them up in both reads the same words.

/** The one call of node:fs used here; the web build carries no Node types. */
interface NodeFs {
  readFileSync(path: string, encoding: 'utf8'): string;
}

// Read off the disk from web/, where the tests run: as a module the app's
// catalogue would be compiled against the app's own tsconfig.
const fs = (globalThis as unknown as { process: { getBuiltinModule(id: 'node:fs'): NodeFs } }).process.getBuiltinModule('node:fs');

/** The raw literals a catalogue gives its keys, as written in its source. */
function literals(file: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const line of fs.readFileSync(file, 'utf8').split('\n')) {
    const m = /^  '([^']+)': (.*)$/.exec(line);
    if (m) out.set(m[1]!, m[2]!.slice(0, -1));
  }
  return out;
}

/** Every key where `lang`'s web catalogue reads differently from its app one. */
function differences(lang: string, pairs: [web: string, app: string][]): string[] {
  const ours = literals(`src/lib/locales/${lang}.ts`);
  const theirs = literals(`../mobile/src/i18n/${lang}.ts`);
  return pairs
    .filter(([webKey, appKey]) => ours.get(webKey) === undefined || ours.get(webKey) !== theirs.get(appKey))
    .map(([webKey, appKey]) => `${webKey}: web ${ours.get(webKey)}, app ${theirs.get(appKey)}`);
}

const camel = (cat: string) => cat.replace(/_(\w)/g, (_, c: string) => c.toUpperCase());

// One test per language, each reading its two catalogues once: every language
// in one test outlasts the time limit on a busy machine.
it.each(AVAILABLE)('names every SponsorBlock category as the phone app does in %s', (lang) => {
  const pairs = SPONSORBLOCK_CATEGORIES.map((cat): [string, string] => [
    `settings.resolvers.sponsorBlock.${camel(cat)}`,
    `subs.sb.${cat}`,
  ]);
  expect(differences(lang, pairs)).toEqual([]);
});

it.each(AVAILABLE)('names subscriptions as the phone app does in %s', (lang) => {
  expect(
    differences(lang, [
      ['settings.module.feeds', 'subs.title'],
      ['health.part.feeds', 'subs.title'],
      ['settings.feeds.notFound', 'subs.notFound'],
    ]),
  ).toEqual([]);
});
