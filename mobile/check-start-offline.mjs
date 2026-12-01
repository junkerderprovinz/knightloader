// What starting a package does when a check has found some of its links
// offline: the same question the web interface's Start buttons ask, with the
// answer sent back on the same start call, and a line when nothing started
// because the offline links stayed behind.
//
// src/api/startOffline.ts imports nothing at run time, so node strips its types
// and these checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-start-offline.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { startWithQuestion, offlineLine } = await import(pathToFileURL(join(here, 'src', 'api', 'startOffline.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const result = (fields) => ({ started: 0, skipped: 0, released: false, blocked: false, ...fields });

// A start whose instance answers from a script of results, recording what it was sent.
function instance(...answers) {
  const sent = [];
  return { sent, start: async (choice) => (sent.push(choice), answers.shift() ?? result({})) };
}

{
  const inst = instance(result({ ask: 2, others: 3 }), result({ started: 5 }));
  const asked = [];
  const r = await startWithQuestion(inst.start, async (n, others) => {
    asked.push([n, others]);
    return { offline: 'include', remember: false };
  });
  expect('the question gets the counts', asked, [[2, 3]]);
  expect('the answer goes back on the start', inst.sent, [{ offline: 'ask' }, { offline: 'include', remember: false }]);
  expect('the second answer is the result', r?.started, 5);
}

{
  const inst = instance(result({ ask: 1, others: 0 }));
  const r = await startWithQuestion(inst.start, async () => null);
  expect('a cancelled question starts nothing', inst.sent, [{ offline: 'ask' }]);
  expect('a cancelled question has no result', r, null);
}

{
  const inst = instance(result({ started: 4 }));
  let asked = false;
  await startWithQuestion(inst.start, async () => ((asked = true), null));
  expect('a start without offline links asks nothing', asked, false);
  expect('a start without offline links is one call', inst.sent.length, 1);
}

{
  const inst = instance(result({ ask: 1, others: 1 }), result({ started: 1, offlineLeft: 1 }));
  await startWithQuestion(inst.start, async () => ({ offline: 'exclude', remember: true }));
  expect('a kept answer says so', inst.sent[1], { offline: 'exclude', remember: true });
}

expect('nothing started, offline links left', offlineLine(result({ offlineLeft: 2 })), 'downloads.startOfflineLeft');
expect('nothing started, offline links thrown away', offlineLine(result({ offlineRemoved: 2 })), 'downloads.startOfflineRemoved');
expect('something started', offlineLine(result({ started: 1, offlineLeft: 2 })), null);
expect('an older instance', offlineLine(result({})), null);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('starting with offline links: ok');
