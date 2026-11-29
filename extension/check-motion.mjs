// The motion engine's promises, read from the stylesheet itself.
//
//   dials     Every level declares every dial: off and storm, and the bare
//             :root, which is subtle, GlimStone's default and the level these
//             pages run at. A level that misses one quietly runs subtle's
//             number, and nothing on screen says so until somebody compares
//             two levels side by side.
//   wild      Nothing names the lively level. The extension has no motion
//             setting, so a rule for wild could never apply, and one that
//             leaves out storm would want less motion where storm wants more.
//   ease      Every transition in the stylesheet and the pages' own <style>
//             reads its time and its curve from the motion tokens, so off and
//             reduced motion reach it.
//
// A dial is any --motion-* property one of the levels sets, so a dial added to
// one level and forgotten in another is caught the day it lands.
//
// Run by CI and by hand: `node extension/check-motion.mjs`.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const read = (...p) => readFileSync(join(here, ...p), 'utf8');
const problems = [];
const fail = (why) => problems.push(why);

const strip = (text) => text.replace(/\/\*[\s\S]*?\*\//g, '');
const css = strip(read('src', 'glimstone.css'));
const pages = ['options.html', 'popup.html'];
const styles = (html) => strip([...html.matchAll(/<style>([\s\S]*?)<\/style>/g)].map((m) => m[1]).join('\n'));

const LEVELS = ['off', 'storm'];
const DIAL = /(--motion-[a-z-]+)\s*:/g;

/** The dials declared in every innermost rule whose selector is exactly `selector`. */
function declared(selector) {
  const names = new Set();
  for (const rule of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (rule[1].trim().replace(/"/g, "'") !== selector) continue;
    for (const dial of rule[2].matchAll(DIAL)) names.add(dial[1]);
  }
  return names;
}

// dials
const byLevel = Object.fromEntries(LEVELS.map((l) => [l, declared(`:root[data-motion='${l}']`)]));
const root = declared(':root');
const dials = new Set([...root, ...LEVELS.flatMap((l) => [...byLevel[l]])]);
if (dials.size < 15) {
  fail(`src/glimstone.css: only ${dials.size} motion dials found across the levels - the level blocks are missing or were renamed`);
}
for (const level of LEVELS) {
  const missing = [...dials].filter((d) => !byLevel[level].has(d));
  if (missing.length) fail(`src/glimstone.css: ${level} does not declare ${missing.join(', ')}, so it borrows subtle's number`);
}
{
  const missing = [...dials].filter((d) => !root.has(d));
  if (missing.length) fail(`src/glimstone.css: the bare :root, subtle, does not declare ${missing.join(', ')}`);
}

// wild
for (const [name, text] of [['src/glimstone.css', css], ...pages.map((p) => [`src/${p}`, read('src', p)])]) {
  if (/data-motion\s*=\s*['"]?wild\b/.test(text)) {
    fail(`${name}: a rule names the lively level, which the extension never offers`);
  }
}

// ease
let transitions = 0;
for (const [name, text] of [['src/glimstone.css', css], ...pages.map((p) => [`src/${p}`, styles(read('src', p))])]) {
  for (const m of text.matchAll(/(?<![\w-])transition\s*:\s*([^;}]+)/g)) {
    transitions++;
    const value = m[1].trim();
    if (value === 'none') continue;
    for (const part of value.split(/,(?![^(]*\))/)) {
      if (/\d(ms|s)\b/.test(part.replace(/var\([^)]*\)/g, '')) || !/var\(--motion-/.test(part)) {
        fail(`${name}: "transition: ${part.trim()}" has a time or a curve of its own, not the motion tokens'`);
      }
    }
  }
}
if (transitions < 10) fail(`only ${transitions} transitions found, has a stylesheet moved?`);

if (problems.length) {
  for (const p of problems) console.error(`✗ ${p}`);
  process.exit(1);
}
console.log(
  `ok: subtle, off and storm each declare all ${dials.size} motion dials, nothing names the lively level, ` +
    `and all ${transitions} transitions read the motion tokens`,
);
