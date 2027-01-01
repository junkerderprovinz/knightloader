// The phone's download list stands in the order the instance starts its links
// in, the same order as web/src/lib/queueOrder.ts shows.
//
// src/api/queueOrder.ts imports nothing at run time, so node strips its types
// and this calls the real function.
//
// Run by hand and by CI, from mobile/: `node check-queue-order.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { inQueueOrder } = await import(pathToFileURL(join(here, 'src', 'api', 'queueOrder.ts')).href);

const link = (id, over = {}) => ({
  id,
  name: `${id}.mkv`,
  package: 'Sintel',
  position: 0,
  status: 'queued',
  createdAt: '2026-09-24T12:00:00Z',
  ...over,
});
const zebra = { package: 'Zebra', queuedAt: '2026-09-24T13:00:00Z' };
const apple = { package: 'Apple', queuedAt: '2026-09-24T14:00:00Z' };

const problems = [];
const order = (what, tasks, want) => {
  const got = inQueueOrder(tasks).map((t) => t.id).join(' ');
  if (got !== want) problems.push(`${what}: got ${got}, want ${want}`);
};

order('a moved link', [link('a', { position: 2 }), link('b', { position: -1 }), link('c')], 'b c a');
order('the package started first', [link('a', apple), link('z', zebra)], 'z a');
order(
  'a link that joined its package later',
  [link('z2', zebra), link('a', apple), link('z1', { ...zebra, queuedAt: '2026-09-24T15:00:00Z' })],
  'z1 z2 a',
);
order('names with numbers', [link('part10'), link('part2'), link('part1')], 'part1 part2 part10');
order(
  'an instance that sends no start time',
  [link('a', { package: 'Apple', createdAt: '2026-09-24T14:00:00Z' }), link('z', { package: 'Zebra' })],
  'z a',
);
order(
  'collected links, as they came in',
  [link('b', { status: 'collected' }), link('a', { status: 'collected' })],
  'b a',
);
order('a failed link', [link('a', { status: 'error' }), link('b')], 'b a');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('queue order: ok');
