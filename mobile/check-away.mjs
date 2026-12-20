// A saved instance that is closed, such as a desktop app, reads Not reachable
// with when it was last seen as long as the group lists it as away, and only
// then. The words are the web interface's, which are GlimStone's.
// The saved list follows the group: an instance that joined later or was away
// at the join is added, and one taken out of the group goes. One left behind
// on the old phrase after a move into a fortress is neither added nor dropped,
// so its card can say it did not come along.
//
// src/api/away.ts imports nothing at run time, so node strips its types and
// these checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-away.mjs`
import { readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { awayFor, awayList, behindList, followGroup, memberList, routesOf } = await import(pathToFileURL(join(here, 'src', 'api', 'away.ts')).href);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const desktop = { id: 'a1b2', name: 'Zathallia', deployment: 'desktop', lastSeen: 1790000000 };
const relayConn = (instanceId) => ({ kind: 'relay', id: 'c1', name: 'Zathallia', relayUrl: 'wss://r', relayKey: 'k', instanceId });

expect('a closed desktop app the group lists as away', awayFor(relayConn('a1b2'), [desktop]), desktop);
expect('an instance the group does not list as away', awayFor(relayConn('ffff'), [desktop]), undefined);
expect('an instance from before the away list', awayList(undefined), null);
expect('entries without an id or a time are dropped', awayList([desktop, { name: 'x' }, null, { id: 'b', lastSeen: '1' }]), [desktop]);
expect('an instance from before the members list', memberList(undefined), null);
expect(
  'a member the answering instance sees is read as a sibling',
  memberList([{ id: 'lan', name: 'Keller', deployment: 'server', direct: true }, { name: 'x' }]),
  [{ instanceId: 'lan', name: 'Keller', deployment: 'server' }],
);
expect(
  'the way the answering instance reaches each member',
  routesOf([
    { id: 'lan', direct: true, relay: true, linked: true },
    { id: 'far', direct: false, relay: true, linked: true },
    { id: 'relayed', relay: true },
    { name: 'no id' },
  ]),
  { lan: 'direct', far: 'yggdrasil', relayed: 'relay' },
);
expect('an instance that sends no members names no way', routesOf(undefined), {});

expect('an instance from before the fortress sends no behind list', behindList(undefined), []);
expect(
  'devices left behind keep their name and kind, entries without an id or kind are dropped',
  behindList([
    { id: 'old', name: 'Keller', kind: 'instance', deployment: 'container' },
    { id: 'tab', kind: 'extension' },
    { id: 'x', kind: 'printer' },
    { name: 'y', kind: 'mobile' },
    null,
  ]),
  [
    { id: 'old', name: 'Keller', kind: 'instance', deployment: 'container' },
    { id: 'tab', name: '', kind: 'extension', deployment: '' },
  ],
);

const saved = [{ ...relayConn('nas'), name: 'Unraid' }, { ...relayConn('a1b2'), id: 'c3' }];
const nas = { instanceId: 'nas', name: 'Unraid', deployment: 'container' };
const laptop = { instanceId: 'lap', name: '', deployment: 'desktop' };
const round = (more) =>
  followGroup({ saved, live: [nas], away: [desktop], behind: [], answered: ['nas'], settled: true, dismissed: [], ...more });

expect('a group that matches the saved list changes nothing', round({}), { add: [], drop: [], rename: [] });
expect('an instance that joined later is added', round({ live: [nas, laptop] }).add, [{ instanceId: 'lap', name: 'lap' }]);
expect(
  'an instance away at the join is added once',
  round({ saved: [relayConn('nas')], live: [nas, { instanceId: 'a1b2', name: 'Zathallia', deployment: 'desktop' }] }).add,
  [{ instanceId: 'a1b2', name: 'Zathallia' }],
);
expect('an instance removed on this phone stays off', round({ live: [nas, laptop], dismissed: ['lap'] }).add, []);
expect('a renamed instance takes the name it announces', round({ live: [{ ...nas, name: 'Keller' }] }).rename, [
  { id: 'c1', name: 'Keller' },
]);
expect(
  'a renamed instance that is away takes the name it was last seen with',
  round({ away: [{ ...desktop, name: 'Werkstatt' }] }).rename,
  [{ id: 'c3', name: 'Werkstatt' }],
);
expect('an instance that announces no name keeps its own', round({ live: [{ ...nas, name: '' }] }).rename, []);
expect('an instance taken out of the group goes', round({ away: [] }).drop, ['c3']);
expect('nothing goes before the relay announced everybody', round({ away: [], settled: false }).drop, []);
expect('nothing goes when no instance sent the away list', round({ away: null }).drop, []);
expect('an instance left behind on the old phrase stays saved', round({ away: [], behind: ['a1b2'] }).drop, []);
expect('an instance left behind is not added', round({ live: [nas, laptop], behind: ['lap'] }).add, []);
expect('an instance that answered stays though the relay has not announced it', round({ live: [], away: [] }).drop, ['c3']);

const langs = readdirSync(join(here, 'src', 'i18n')).filter((f) => /^[a-z]{2}\.ts$/.test(f));
for (const f of langs) {
  const lang = f.slice(0, 2);
  const [phone] = Object.values(await import(pathToFileURL(join(here, 'src', 'i18n', f)).href));
  const [web] = Object.values(await import(pathToFileURL(join(here, '..', 'web', 'src', 'lib', 'locales', f)).href));
  expect(`${lang}: an instance that is away`, phone['instance.notReachable'], web['instances.notReachable']);
  expect(`${lang}: the word for it before`, phone['instance.inactive'], undefined);
  expect(`${lang}: the word for one that does not answer`, phone['instance.notConnected'], undefined);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('away: ok');
