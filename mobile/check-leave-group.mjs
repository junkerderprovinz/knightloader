// A phone taken out of one group stays approved in every other.
//
// The groups share the device's member key, and the relay id is made from it.
// The group that took the phone out has revoked that key, so it needs a fresh
// one before the phrase is scanned again, and the others must keep theirs.
// src/api/client.ts runs here with src/storage/relayIdentity.ts as it ships, on
// a keychain, a saved list and a relay that only this check holds.
//
// Run by hand and by CI, from mobile/: `node check-leave-group.mjs`
import { randomBytes } from 'node:crypto';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...p) => join(here, 'src', ...p);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const keychain = new Map();
const SecureStore = {
  getItemAsync: async (k) => keychain.get(k) ?? null,
  setItemAsync: async (k, v) => void keychain.set(k, v),
  deleteItemAsync: async (k) => void keychain.delete(k),
};
const sha = await import(pathToFileURL(src('api', 'sha256.ts')).href);
const identity = compile(src('storage', 'relayIdentity.ts'), {
  'expo-secure-store': SecureStore,
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(randomBytes(n)) },
  '../api/sha256': sha,
  '../api/memberKey': {
    memberPublicKey: (seed) => seed,
    memberId: (_kind, pub) => `phone-${sha.toHex(pub)}`,
    fingerprint: (pub) => sha.toHex(pub).slice(0, 8),
  },
});

const home = { kind: 'relay', relayUrl: 'wss://relay', relayKey: 'home', relayFrameKey: '00'.repeat(32), instanceId: 'bottich' };
const friend = { ...home, relayKey: 'friend', instanceId: 'attic' };
let saved = [
  { ...home, id: 'h1' },
  { ...friend, id: 'f1' },
];
const dialled = [];
let removedHeard = 0;

const client = compile(src('api', 'client.ts'), {
  './captcha': { WATCHED: [], widgetPagePath: () => '' },
  './relayClient': {
    closeRelayClient: () => {},
    relayClientFor: (opts) => {
      dialled.push({ key: opts.key, selfId: opts.selfId });
      return {
        proxy: async () => {
          const body = opts.key === 'friend' ? 'removed' : '{}';
          const bytes = Buffer.from(body);
          return { status: opts.key === 'friend' ? 410 : 200, bytes, body };
        },
      };
    },
  },
  './moved': { MOVED_PATH: '/moved', askDue: () => false, currentConnection: (c) => c, parseMoved: () => null, rememberMove: () => {} },
  './queueOrder': { inQueueOrder: (tasks) => tasks },
  './sha256': sha,
  '../storage/relayIdentity': identity,
  '../storage/connections': {
    followConnections: async () => false,
    knownInstances: async (group) => saved.filter((c) => c.relayKey === group.relayKey).map((c) => c.instanceId),
    listConnections: async () => saved,
    removeGroupConnections: async (url, key) => {
      saved = saved.filter((c) => c.relayUrl !== url || c.relayKey !== key);
    },
  },
  './deviceName': { androidName: () => 'Android 16', deviceName: () => 'Phone', loadDeviceName: async () => {} },
  './refusal': {
    ApiError: Error,
    errorText: () => '',
    refusedCall: (status, text) => Object.assign(new Error(text), { status }),
  },
  './appCalls': { withAppFacts: (p) => p },
  'expo-constants': { expoConfig: { version: '1.0.0' } },
});
client.onRemovedFromGroup(() => removedHeard++);

const idOf = async (key) => (await identity.memberOptions(key)).selfId;
const homeBefore = await idOf('home');
const friendBefore = await idOf('friend');
expect('both groups start on the device key', homeBefore, friendBefore);

await client.request(saved[1], '/api', '/tasks').catch(() => {});
expect('the removal is heard', removedHeard, 1);
expect('the group that removed the phone is off the list', saved.map((c) => c.id), ['h1']);
expect('the other group keeps the id it approved', await idOf('home'), homeBefore);
const friendAfter = await idOf('friend');
expect('the group that removed the phone gets a new one', friendAfter !== friendBefore, true);

dialled.length = 0;
await client.request(saved[0], '/api', '/tasks');
expect('a call into the other group goes under the approved id', dialled.map((d) => d.selfId), [homeBefore]);

// A restart reads the keychain again.
const again = compile(src('storage', 'relayIdentity.ts'), {
  'expo-secure-store': SecureStore,
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(randomBytes(n)) },
  '../api/sha256': sha,
  '../api/memberKey': { memberPublicKey: (seed) => seed, memberId: (_kind, pub) => `phone-${sha.toHex(pub)}`, fingerprint: () => '' },
});
expect('after a restart the other group still has its id', (await again.memberOptions('home')).selfId, homeBefore);
expect('and the group that removed the phone its new one', (await again.memberOptions('friend')).selfId, friendAfter);

// Taken out of the last group, the phone starts over on a fresh device key.
saved = [{ ...home, id: 'h1' }];
const lastRemoves = compile(src('api', 'client.ts'), {
  './captcha': { WATCHED: [], widgetPagePath: () => '' },
  './relayClient': {
    closeRelayClient: () => {},
    relayClientFor: () => ({ proxy: async () => ({ status: 410, bytes: Buffer.from('removed'), body: 'removed' }) }),
  },
  './moved': { MOVED_PATH: '/moved', askDue: () => false, currentConnection: (c) => c, parseMoved: () => null, rememberMove: () => {} },
  './queueOrder': { inQueueOrder: (tasks) => tasks },
  './sha256': sha,
  '../storage/relayIdentity': again,
  '../storage/connections': {
    followConnections: async () => false,
    knownInstances: async (group) => saved.filter((c) => c.relayKey === group.relayKey).map((c) => c.instanceId),
    listConnections: async () => saved,
    removeGroupConnections: async () => {
      saved = [];
    },
  },
  './deviceName': { androidName: () => 'Android 16', deviceName: () => 'Phone', loadDeviceName: async () => {} },
  './refusal': { ApiError: Error, errorText: () => '', refusedCall: (status, text) => Object.assign(new Error(text), { status }) },
  './appCalls': { withAppFacts: (p) => p },
  'expo-constants': { expoConfig: { version: '1.0.0' } },
});
await lastRemoves.request({ ...home, id: 'h1' }, '/api', '/tasks').catch(() => {});
const fresh = (await again.memberOptions('home')).selfId;
expect('out of every group, the device key is new', fresh !== homeBefore, true);
expect('and every group starts on it', (await again.memberOptions('friend')).selfId, fresh);

// Starting over in the settings forgets the approved key as well, or whoever
// joins with the words on this phone next would come back as it.
await again.leaveGroupIdentity('friend', true);
const before = [(await again.memberOptions('home')).selfId, (await again.memberOptions('friend')).selfId];
const connections = compile(src('storage', 'connections.ts'), {
  'expo-secure-store': SecureStore,
  '../api/relayClient': { closeAllRelayClients: () => {}, closeRelayClient: () => {} },
  '../api/savedConnections': { splitSaved: () => ({ kept: [], dropped: [] }) },
  '../api/seedphrase': { DEFAULT_RELAY_URL: 'wss://project' },
  '../api/moved': {},
  './relayIdentity': again,
});
await connections.removeAllConnections();
const after = [(await again.memberOptions('home')).selfId, (await again.memberOptions('friend')).selfId];
expect('with every connection removed, the phone is new to each group', after.some((id) => before.includes(id)), false);

if (problems.length) {
  console.error('Leaving one group:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('ok: a phone taken out of one group keeps its id in the others and comes back to that group as a new device');
