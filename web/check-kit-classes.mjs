// Holds index.css to the GlimStone components the interface draws.
//
// index.css carries its own copy of the kit's rules, so a component that gains
// a class with a new version arrives without a look: a clock face as a black
// disc, a meter with no fill. Every class such a component sets and the kit's
// tokens.css styles needs a rule here too.
//
// Run by CI and by hand, from web/: `node check-kit-classes.mjs`
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const kit = join('node_modules', '@glimstone');
const component = (name) => join(kit, 'react', 'dist', `${name}.js`);

// Classes of parts the interface never shows, and why.
const UNUSED = [
  ['glim-folder-', 'the app picks folders in a window of its own'],
  ['glim-meter-space', 'no meter of the kit counts disk space'],
];

const files = readdirSync('src', { recursive: true })
  .filter((f) => /\.tsx?$/.test(f) && !/\.test\.|locales/.test(f))
  .map((f) => readFileSync(join('src', f), 'utf8'));

const waiting = new Set();
for (const text of files) {
  for (const [, list, path] of text.matchAll(/import\s+(?!type\b)([^;]*?)\s+from\s+'@glimstone\/react(?:\/(\w+))?'/g)) {
    if (path) waiting.add(path);
    else for (const name of list.replace(/\btype\s+\w+/g, '').match(/\w+/g) ?? []) waiting.add(name);
  }
}
// A Set takes in what is added while it is walked, so this reaches the parts a component is made of.
const drawn = [];
for (const name of waiting) {
  if (!existsSync(component(name))) continue;
  const text = readFileSync(component(name), 'utf8');
  drawn.push([name, text]);
  for (const [, part] of text.matchAll(/from "\.\/(\w+)\.js"/g)) waiting.add(part);
}

const styled = (path) => new Set([...readFileSync(path, 'utf8').matchAll(/\.(glim-[a-z0-9-]+)/g)].map((m) => m[1]));
const kitRules = styled(join(kit, 'core', 'tokens.css'));
const ownRules = styled(join('src', 'index.css'));

const problems = [];
if (drawn.length === 0) problems.push('no component of the kit was found in src; the pattern in this check no longer matches the imports');
for (const [name, text] of drawn) {
  for (const cls of new Set(text.match(/glim-[a-z0-9-]+/g))) {
    if (!kitRules.has(cls) || ownRules.has(cls) || UNUSED.some(([prefix]) => cls.startsWith(prefix))) continue;
    problems.push(`${name} sets .${cls}, which index.css does not style`);
  }
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`ok: every class of the ${drawn.length} kit components in use has its rules`);
