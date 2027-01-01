// The phone goes by the group's own list of approved instances. The twelve
// words alone put an instance on the relay, one that was removed or waits for
// approval included, and such an instance is not saved, cannot move the group
// to other keys and cannot end this phone's membership.
//
// src/api/groupSync.ts, groupApps.ts and client.ts run here with
// src/storage/connections.ts as they ship, on a keychain and a relay that only
// this check holds.
//
// Run by hand and by CI, from mobile/: `node check-approved.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...p) => join(here, 'src', ...p);
const load = (...p) => import(pathToFileURL(src(...p)).href);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

// What the phone heard is good for a while, so every round and call here comes
// ten minutes after the one before.
let clock = 1_800_000_000_000;
Date.now = () => clock;
const wait = () => void (clock += 10 * 60 * 1000);

const sha = await load('api', 'sha256.ts');
const base64 = await load('api', 'base64.ts');
const away = await load('api', 'away.ts');
const MOVED = '/kit/fortress/v1/moved';
const b64 = (hex) => Buffer.from(hex, 'hex').toString('base64');
const newKeys = { group: '9a'.repeat(32), frame: b64('9b'.repeat(32)), peerAuth: b64('9c'.repeat(32)) };
const conn = (instanceId, id = instanceId) => ({
  kind: 'relay', id, name: instanceId, relayUrl: 'wss://relay', relayKey: 'home', relayFrameKey: '00'.repeat(32), instanceId,
});

/**
 * A phone with `saved` in its keychain. `group` says what each instance on the
 * relay answers: the ids it lists as approved, 'pending' where it has not
 * approved this phone, 'removed' where it took it out.
 */
function phone(saved, star) {
  const keychain = new Map([['knightloader-connections', JSON.stringify(saved)]]);
  if (star) keychain.set('knightloader-default-connection', star);
  const state = { group: {}, moves: [], settled: true, calls: [], left: 0 };
  const proxy = async (target, _method, path) => {
    state.calls.push(`${target} ${path}`);
    const says = state.group[target];
    const answer = (status, body) => ({ status, body, bytes: Buffer.from(body) });
    if (says === undefined) throw new Error('nobody is connected as that instance');
    if (says === 'removed') return answer(410, 'removed');
    if (says === 'pending') return answer(403, '{"error":"waits","code":"memberPending"}');
    if (path === MOVED) return state.moves.includes(target) ? answer(200, JSON.stringify(newKeys)) : answer(404, '{"error":"not_moved"}');
    if (path.startsWith('/api/group/apps')) {
      const row = (id) => ({ id, name: id.toUpperCase(), deployment: 'server', lastSeen: 1 });
      const there = says.filter((id) => id in state.group);
      return answer(200, JSON.stringify({ apps: [], members: there.map(row), away: says.filter((id) => !there.includes(id)).map(row), behind: [] }));
    }
    return answer(200, '{}');
  };
  const relay = {
    proxy,
    siblings: () => Object.keys(state.group).map((instanceId) => ({ instanceId, name: instanceId.toUpperCase(), deployment: 'server', sealed: true })),
    settled: () => state.settled,
  };
  const moved = compile(src('api', 'moved.ts'), { './base64': base64 });
  const connections = compile(src('storage', 'connections.ts'), {
    'expo-secure-store': {
      getItemAsync: async (k) => keychain.get(k) ?? null,
      setItemAsync: async (k, v) => void keychain.set(k, v),
      deleteItemAsync: async (k) => void keychain.delete(k),
    },
    '../api/relayClient': { closeAllRelayClients: () => {}, closeRelayClient: () => {} },
    '../api/savedConnections': { splitSaved: (raw) => ({ kept: raw ?? [], dropped: [] }), offersPeerAuth: () => false },
    '../api/seedphrase': { DEFAULT_RELAY_URL: 'wss://project' },
    '../api/moved': moved,
    './relayIdentity': { forgetIdentity: async () => {} },
  });
  const refusal = compile(src('api', 'refusal.ts'), {});
  const client = compile(src('api', 'client.ts'), {
    './captcha': { WATCHED: [], widgetPagePath: () => '' },
    './relayClient': { closeRelayClient: () => {}, relayClientFor: () => relay },
    './moved': moved,
    './queueOrder': { inQueueOrder: (tasks) => tasks },
    './sha256': sha,
    '../storage/relayIdentity': { memberOptions: async () => ({}), leaveGroupIdentity: async () => {} },
    '../storage/connections': connections,
    './deviceName': { androidName: () => '', deviceName: () => '', loadDeviceName: async () => {} },
    './refusal': refusal,
    './appCalls': { withAppFacts: (p) => p },
    'expo-constants': { expoConfig: {} },
  });
  client.onRemovedFromGroup(() => state.left++);
  const { followGroups } = compile(src('api', 'groupSync.ts'), {
    './approved': compile(src('api', 'approved.ts'), {}),
    './client': client,
    './moved': moved,
    './away': away,
    './groupApps': compile(src('api', 'groupApps.ts'), { './client': client, './away': away }),
    '../storage/connections': connections,
  });
  const list = async () => (await connections.listConnections()).map((c) => c.instanceId).sort();
  return {
    state,
    connections,
    list,
    key: async () => (await connections.listConnections())[0]?.relayKey,
    /** One round of the overview while `group` is on the relay. */
    async round(group) {
      wait();
      state.group = group;
      const saved = await connections.listConnections();
      const view = await followGroups(saved, saved.filter((c) => Array.isArray(group[c.instanceId])));
      return { ...view, list: await list() };
    },
    async call(c) {
      wait();
      await client.request(c, '/api', '/queue').catch(() => {});
      await new Promise((r) => setTimeout(r, 10));
    },
  };
}

{
  const p = phone([conn('nas'), conn('desk')]);
  await p.round({ nas: ['desk'], desk: ['nas'] });
  expect('a group whose instances list each other goes on as it is', await p.list(), ['desk', 'nas']);
  const later = await p.round({ nas: ['desk', 'laptop', 'attic'], desk: ['nas', 'laptop', 'attic'], laptop: ['nas', 'desk', 'attic'] });
  expect('an instance that joined comes on its own, one that is away too', later.list, ['attic', 'desk', 'laptop', 'nas']);
  const gone = await p.round({ nas: ['desk', 'attic'], desk: ['nas', 'attic'], laptop: ['nas', 'desk'] });
  expect('one taken out of the group goes, though it is still on the relay', gone.list, ['attic', 'desk', 'nas']);
}
{
  const p = phone([conn('nas'), conn('desk')]);
  await p.round({ nas: ['desk'], desk: ['nas'] });
  for (const [says, lists] of [['nas', { nas: ['desk', 'laptop'], desk: ['nas'] }], ['desk', { nas: ['desk'], desk: ['nas', 'laptop'] }]]) {
    const { list } = await p.round({ ...lists, laptop: ['nas', 'desk'] });
    expect(`one that only ${says} lists is not saved until every known one does`, list, ['desk', 'nas']);
  }
}
{
  const p = phone([conn('nas')]);
  await p.round({ nas: [] });
  const { list } = await p.round({ nas: [], stranger: ['nas'] });
  expect('an instance no known one lists is not saved', list, ['nas']);
  expect('and it is asked nothing', p.state.calls.filter((c) => c.startsWith('stranger')), []);
  expect('nor when it is alone', (await p.round({ stranger: ['nas'] })).list, ['nas']);
}
{
  const p = phone([conn('nas'), conn('stranger')]);
  const view = await p.round({ nas: [], stranger: ['nas'] });
  expect('saved instances that leave each other out both stay and are pointed out', [view.list, view.unsettled], [['nas', 'stranger'], ['nas', 'stranger']]);
  p.state.moves = ['stranger'];
  await p.call(conn('stranger'));
  expect('until then nobody moves the group', await p.key(), 'home');
  await p.connections.makeDefault(conn('nas'));
  expect('the star settles it', (await p.round({ nas: [], stranger: ['nas'] })).list, ['nas']);
}
{
  const p = phone([conn('stranger'), conn('nas')]);
  const { reach } = await p.round({ stranger: ['nas'], nas: [] });
  expect('while they do, neither opens the window of the other', Object.keys(reach), []);
  await p.connections.makeDefault(conn('nas'));
  await p.round({ stranger: ['nas'], nas: ['desk'], desk: ['nas'] });
  const later = await p.round({ stranger: ['nas'], nas: ['desk'], desk: ['nas'] });
  expect('an approved one does', Object.entries(later.reach).map(([id, r]) => [id, r.opener.instanceId]), [['desk', 'nas']]);
}
{
  const p = phone([conn('nas'), conn('stranger')], 'nas');
  expect('a star set before vouches for the group', (await p.round({ nas: ['desk'], desk: ['nas'], stranger: ['nas'] })).list, ['desk', 'nas']);
}
{
  const p = phone([conn('nas'), conn('stranger')]);
  const view = await p.round({ nas: 'pending', stranger: ['nas'] });
  expect('while the phone waits for approval nothing is settled', [view.list, view.unsettled], [['nas', 'stranger'], []]);
  expect('once the real group is there alone, it is', (await p.round({ nas: ['desk'], desk: ['nas'] })).list, ['desk', 'nas']);
}
{
  const p = phone([conn('nas')]);
  await p.connections.vouchFor(conn('nas'), 'nas');
  expect('an instance whose code was scanned vouches for the group', (await p.round({ nas: ['desk'], desk: ['nas'], stranger: ['nas'] })).list, ['desk', 'nas']);
  await p.connections.vouchFor(conn('nas'), 'attic');
  expect('beside those known already', (await p.connections.knownInstances(conn('nas'))).sort(), ['attic', 'desk', 'nas']);
}
{
  const p = phone([conn('nas')]);
  expect('one that is there alone does not settle a group it was never saved in', (await p.round({ stranger: [] })).list, ['nas']);
  expect('nor does it count as known', await p.connections.knownInstances(conn('nas')), null);
  expect('the saved one does once it is back', (await p.round({ nas: ['desk'], desk: ['nas'] })).list, ['desk', 'nas']);
}
{
  const p = phone([conn('nas')]);
  p.state.settled = false;
  await p.round({ nas: [] });
  expect('before the relay named everyone nothing is settled', await p.connections.knownInstances(conn('nas')), null);
}
{
  const p = phone([conn('nas'), conn('desk')]);
  await p.round({ nas: ['desk'], desk: ['nas'] });
  await p.connections.addConnection(conn('stranger'));
  p.state.group = { stranger: [], nas: ['desk'], desk: ['nas'] };
  p.state.moves = ['stranger', 'desk'];
  await p.call(conn('stranger'));
  expect('new keys from an instance that is not approved are not taken', await p.key(), 'home');
  await p.call(conn('desk'));
  expect('those of an approved one are', await p.key(), newKeys.group);
  expect('and the group stays known on them', await p.connections.knownInstances({ ...conn('nas'), relayKey: newKeys.group }), ['desk', 'nas']);
}
{
  const p = phone([conn('nas')]);
  await p.round({ nas: [] });
  await p.connections.addConnection(conn('stranger'));
  p.state.group = { nas: [], stranger: 'removed' };
  await p.call(conn('stranger'));
  expect('a "removed" of an instance that is not approved ends nothing', [await p.list(), p.state.left], [['nas', 'stranger'], 0]);
  p.state.group = { nas: 'removed' };
  await p.call(conn('nas'));
  expect('one of an approved instance ends the membership', [await p.list(), p.state.left], [[], 1]);
  expect('and what the phone knew of the group', await p.connections.knownInstances(conn('nas')), null);
}
{
  const p = phone([conn('nas'), conn('desk')]);
  await p.round({ nas: 'removed', desk: 'pending' });
  expect('one "removed" before the group is settled ends nothing', p.state.left, 0);
  await p.round({ nas: 'removed', desk: 'removed' });
  expect('a phone every instance turns away is out', [await p.list(), p.state.left], [[], 1]);
}

if (problems.length) {
  console.error('Approved instances:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log("ok: only instances the group approved are saved, move the phone or end its membership, and the star settles a group whose instances leave each other out");
