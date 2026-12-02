// What starting a package does when a check has found some of its links
// offline or some are already in the list: the same questions the web
// interface's Start buttons ask, with the answers sent back on the same start
// call, and a line when nothing started because those links stayed behind.
//
// src/api/startQuestion.ts imports nothing at run time, so node strips its types
// and these checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-start-question.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { startWithQuestion, keptLine } = await import(pathToFileURL(join(here, 'src', 'api', 'startQuestion.ts')).href);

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
  const inst = instance(result({ askOffline: 2, askDupes: 1, others: 3 }), result({ started: 5 }));
  const asked = [];
  const r = await startWithQuestion(inst.start, async (counts) => {
    asked.push(counts);
    return { offline: 'include', dupes: 'exclude', remember: false };
  });
  expect('the question gets the counts', asked, [{ offline: 2, dupes: 1, others: 3 }]);
  expect('the answers go back on the start', inst.sent, [
    { offline: 'ask', dupes: 'ask' },
    { offline: 'include', dupes: 'exclude', remember: false },
  ]);
  expect('the second answer is the result', r?.started, 5);
}

{
  const inst = instance(result({ askDupes: 1 }));
  const r = await startWithQuestion(inst.start, async () => null);
  expect('a cancelled question starts nothing', inst.sent, [{ offline: 'ask', dupes: 'ask' }]);
  expect('a cancelled question has no result', r, null);
}

{
  const inst = instance(result({ started: 4 }));
  let asked = false;
  await startWithQuestion(inst.start, async () => ((asked = true), null));
  expect('a start without such links asks nothing', asked, false);
  expect('a start without such links is one call', inst.sent.length, 1);
}

expect('nothing started, links kept', keptLine(result({ offlineLeft: 1, dupesLeft: 1 })), 'downloads.startLeft');
expect('nothing started, links thrown away', keptLine(result({ dupesRemoved: 2 })), 'downloads.startRemoved');
expect('something started', keptLine(result({ started: 1, offlineLeft: 2 })), null);
expect('an older instance', keptLine(result({})), null);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('starting with offline links and duplicates: ok');
