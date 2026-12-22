// The outline of the (i) follows the shape setting: a circle, a rounded square,
// a square or a leaf.
//
// src/components/infoOutline.ts imports nothing at run time, so node strips its
// types and these checks call the real function.
//
// Run by hand and by CI, from mobile/: `node check-info-mark.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { infoOutline } = await import(pathToFileURL(join(here, 'src', 'components', 'infoOutline.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  if (got !== want) problems.push(`${what}: got ${got}, want ${want}`);
};

const circle = 'M8 0H8A8 8 0 0 1 16 8V8A8 8 0 0 1 8 16H8A8 8 0 0 1 0 8V8A8 8 0 0 1 8 0Z';
expect('a corner of half the box', infoOutline(8), circle);
expect('a corner past half the box', infoOutline(8.5), circle);
expect('a small corner', infoOutline(3), 'M3 0H13A3 3 0 0 1 16 3V13A3 3 0 0 1 13 16H3A3 3 0 0 1 0 13V3A3 3 0 0 1 3 0Z');
expect('no corner', infoOutline(0), 'M0 0H16V16H0Z');
expect('the leaf', infoOutline(6, { leaf: true }), 'M6 0H16V10A6 6 0 0 1 10 16H0V6A6 6 0 0 1 6 0Z');
expect('a ring, its corner concentric', infoOutline(3, { inset: 1 }), 'M3 1H13A2 2 0 0 1 15 3V13A2 2 0 0 1 13 15H3A2 2 0 0 1 1 13V3A2 2 0 0 1 3 1Z');
expect('a square ring', infoOutline(0, { inset: 1 }), 'M1 1H15V15H1Z');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: the (i) is a circle, a rounded square, a square or a leaf, filled and as a ring');
