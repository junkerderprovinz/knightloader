// The marks on the phone's buttons are GlimStone's own drawings, the ones the
// web takes from web/scripts/glyphs.json, so one meaning looks the same in
// both.
//
// Run by hand and by CI, from mobile/: `node check-glyphs.mjs`
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const read = (...path) => readFileSync(join(here, ...path), 'utf8');
const list = JSON.parse(read('..', 'web', 'scripts', 'glyphs.json'));
const drawings = read('src', 'components', 'glyphs.tsx');
const badge = read('src', 'components', 'IconBadge.tsx');

// The component in IconBadge.tsx, its drawing in glyphs.tsx, GlimStone's name.
const MARKS = [
  ['Back', 'back', 'IconBack'],
  ['Plus', 'add', 'IconAdd'],
  ['Play', 'play', 'IconPlay'],
  ['Stop', 'stop', 'IconStop'],
  ['Paste', 'paste', 'IconPaste'],
  ['Trash', 'trash', 'IconTrash'],
  ['Power', 'power', 'IconPower'],
  ['Cross', 'close', 'IconClose'],
  ['Check', 'check', 'IconCheck'],
  ['Folder', 'folder', 'IconFolder'],
  ['More', 'more', 'IconMore'],
];

const problems = [];
for (const [component, name, original] of MARKS) {
  const body = badge.match(new RegExp(`export function ${component}\\([\\s\\S]*?\\n}\\n`))?.[0] ?? '';
  if (!body.includes(`<Filled name="${name}"`)) problems.push(`${component} does not draw "${name}"`);

  const filled = drawings.match(new RegExp(`\\n  ${name}: \\{[\\s\\S]*?filled: (\\[.*\\]),\\n`))?.[1] ?? '';
  const ours = [...filled.matchAll(/ d: '([^']+)'/g)].map((m) => m[1]);
  const theirs = [...list.find((g) => g.name === original).svg.matchAll(/ d="([^"]+)"/g)].map((m) => m[1]);
  if (JSON.stringify(ours) !== JSON.stringify(theirs)) problems.push(`"${name}" is not GlimStone's ${original}`);
}

if (problems.length) {
  console.error("The phone's button marks:\n" + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log(`glyphs ok: ${MARKS.length} marks drawn from GlimStone's list`);
