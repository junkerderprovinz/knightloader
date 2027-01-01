// The phone joins its groups under the name chosen in Settings, and a new name
// reaches them without failing a call in flight.
//
// A watch pass that starts the app without a screen dials before anything has
// read the name, and a rename must not drop the relay calls in flight, a file
// being saved to the phone included. src/api/relayClient.ts runs here
// on a stand-in WebSocket and a clock this check moves by hand, and
// src/api/deviceName.ts and src/api/client.ts on stand-ins for what they call.
// The field it is typed into says what it is above it, since the placeholder
// that shows the phone's model is gone once a name is in.
//
// Run by hand and by CI, from mobile/: `node check-device-name.mjs`
import { randomBytes } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const src = (...p) => join(here, 'src', ...p);
const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};
const flush = () => new Promise((r) => setImmediate(r));

const sockets = [];
globalThis.WebSocket = class {
  constructor(url) {
    this.url = url;
    this.sent = [];
    this.closed = false;
    sockets.push(this);
  }
  send(data) {
    this.sent.push(JSON.parse(data));
  }
  close() {
    this.closed = true;
  }
};

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const introduced = [];
const relay = compile(src('api', 'relayClient.ts'), {
  './base64': {
    base64Decode: (s) => [...Buffer.from(s, 'base64')],
    base64Encode: b64,
    bytesToUtf8: (b) => Buffer.from(b).toString('utf8'),
    encodeBody: (s) => Buffer.from(s).toString('base64'),
  },
  'expo-crypto': { getRandomBytes: (n) => new Uint8Array(randomBytes(n)) },
  './memberKey': { memberPublicKey: () => new Uint8Array(32), proveId: () => new Uint8Array(64), verifyResult: () => true },
  './relayFrame': {
    sealCall: () => b64([1]),
    sealSignedCall: () => b64([1]),
    sealIdentity: (_key, _id, identity) => {
      introduced.push(identity.name);
      return b64([2]);
    },
    sealResult: () => b64([3]),
    openCall: () => null,
    openIdentity: () => null,
    openResult: (_key, _id, sealed) => JSON.parse(Buffer.from(sealed, 'base64').toString('utf8')),
  },
});

const joinRelay = async (socket) => {
  socket.onopen();
  socket.onmessage({ data: JSON.stringify({ type: 'challenge', data: { nonce: b64(new Uint8Array(32)) } }) });
  await flush();
};
const answer = (socket) => {
  const req = socket.sent.findLast((f) => f.type === 'proxy-request');
  const sealed = b64(Buffer.from(JSON.stringify({ status: 206, body: b64(Buffer.from('piece')) })));
  socket.onmessage({ data: JSON.stringify({ type: 'proxy-response', data: { requestId: req.data.requestId, sealed } }) });
};

let name = 'Pixel 8';
const client = relay.relayClientFor({
  url: 'wss://relay.example/relay/connect',
  key: 'k'.repeat(32),
  frameKey: new Uint8Array(32),
  selfId: 'phone-1',
  memberSeed: null,
  selfName: () => name,
});
await joinRelay(sockets[0]);
expect('the hello carries the name', introduced, ['Pixel 8']);

const reading = client.proxy('bottich', 'GET', '/api/tasks/1/file').then(
  (r) => r.status,
  (e) => e.message,
);
await flush();
name = "Anna's phone";
relay.reintroduceRelayClients();
await flush();
expect('a rename leaves the socket of a call in flight open', sockets[0].closed, false);
answer(sockets[0]);
expect('and the call is answered', await reading, 206);
await flush();
expect('then the socket goes', sockets[0].closed, true);
expect('and the phone dials again at once', sockets.length, 2);
if (sockets[1]) await joinRelay(sockets[1]);
expect('under its new name', introduced, ['Pixel 8', "Anna's phone"]);
relay.closeAllRelayClients();

const stored = new Map([['knightloader-device-name', "Anna's phone"]]);
let reintroduced = 0;
let closedAll = 0;
const names = compile(src('api', 'deviceName.ts'), {
  'react-native': { Platform: { constants: { Model: 'Pixel 8', Manufacturer: 'Google', Release: '16' } } },
  '@react-native-async-storage/async-storage': {
    __esModule: true,
    default: {
      getItem: async (k) => stored.get(k) ?? null,
      setItem: async (k, v) => void stored.set(k, v),
      removeItem: async (k) => void stored.delete(k),
    },
  },
  './relayClient': {
    reintroduceRelayClients: () => reintroduced++,
    closeAllRelayClients: () => closedAll++,
  },
});
expect('the phone names its Android', names.androidName(), 'Android 16');
await names.setDeviceName('Kitchen tablet');
expect('a rename introduces the phone again without closing its relays', [reintroduced, closedAll], [1, 0]);

stored.set('knightloader-device-name', "Anna's phone");
let loaded = false;
const named = [];
const client2 = compile(src('api', 'client.ts'), {
  './captcha': { WATCHED: [], widgetPagePath: () => '' },
  './relayClient': {
    closeRelayClient: () => {},
    relayClientFor: (opts) => {
      named.push(typeof opts.selfName === 'function' ? opts.selfName() : opts.selfName);
      return { proxy: async () => ({ status: 200, bytes: Buffer.from('[]'), body: '[]' }) };
    },
  },
  './moved': { MOVED_PATH: '/moved', askDue: () => false, currentConnection: (c) => c, parseMoved: () => null, rememberMove: () => {} },
  './queueOrder': { inQueueOrder: (tasks) => tasks },
  './sha256': { toHex: (b) => Buffer.from(b).toString('hex'), fromHex: (h) => new Uint8Array(Buffer.from(h, 'hex')) },
  '../storage/relayIdentity': { memberOptions: async () => ({ selfId: 'phone-1', memberSeed: null }), leaveGroupIdentity: async () => {} },
  '../storage/connections': { followConnections: async () => false, listConnections: async () => [], removeGroupConnections: async () => {} },
  './deviceName': {
    androidName: () => 'Android 16',
    deviceName: () => (loaded ? "Anna's phone" : 'Google Pixel 8'),
    loadDeviceName: async () => {
      await flush();
      loaded = true;
    },
  },
  './refusal': { ApiError: Error, errorText: () => '', refusedCall: (status, text) => Object.assign(new Error(text), { status }) },
  './appCalls': { withAppFacts: (p) => p },
  'expo-constants': { expoConfig: { version: '1.0.0' } },
});
const conn = { kind: 'relay', relayUrl: 'wss://relay', relayKey: 'home', relayFrameKey: '00'.repeat(32), instanceId: 'bottich' };
await client2.request(conn, '/api', '/tasks');
expect('the first relay a pass without a screen dials knows the chosen name', named, ["Anna's phone"]);

// Whatever the settings screen reads beyond the field is a stand-in that
// answers every question with itself, so the screen renders without its theme,
// storage or native modules.
const anything = new Proxy(() => {}, {
  get: (_, k) =>
    k === Symbol.iterator ? function* () {} : k === Symbol.toPrimitive ? () => '' : k === 'then' ? undefined : anything,
  apply: () => anything,
});
const standIn = (own = {}) =>
  new Proxy(own, {
    get: (o, k) => (k in o ? o[k] : k === '__esModule' ? true : typeof k === 'string' && /^[A-Z][a-z]/.test(k) ? k : anything),
  });
const screenFile = src('screens', 'SettingsScreen.tsx');
const imports = [...readFileSync(screenFile, 'utf8').matchAll(/from '([^']+)'/g)].map((m) => m[1]);
const settings = compile(screenFile, {
  ...Object.fromEntries(imports.filter((name) => name !== 'react').map((name) => [name, standIn()])),
  'react-native': standIn({ Animated: anything, Linking: anything, Platform: anything, StyleSheet: anything }),
  '@react-navigation/native': standIn({ useFocusEffect: () => {} }),
  'expo-constants': standIn({ default: anything }),
  '../i18n/I18nContext': standIn({ useT: () => ({ t: (k) => k, lang: 'en' }) }),
  '../storage/languagePreference': standIn({ getLanguageOverride: async () => null }),
  '../storage/connections': standIn({ listConnections: async () => [] }),
  '../api/deviceName': standIn({ chosenDeviceName: () => 'Kitchen tablet', modelName: () => 'Google Pixel 8', setDeviceName: async () => {} }),
  '../storage/relayIdentity': standIn({ ownFingerprint: async () => null }),
  '../theme/AppearanceContext': standIn({ useAppearance: () => anything }),
  '../theme/MotionContext': standIn({ useMotion: () => ({ chosen: 'wild', reduced: false, setMotion: () => {} }) }),
  '../theme/motion': standIn({ MOTION_LEVELS: ['off', 'subtle', 'wild'] }),
  '../components/IconBadge': standIn({ default: 'IconBadge' }),
  '../../modules/app-lock': standIn({ KnightAppLock: anything }),
  '../components/ColorPicker': standIn({ default: 'ColorPicker' }),
});
const screen = mount(() => settings.default({ page: 'pairing' }));
const { elements } = await screen.settle();
const field = elements.findIndex((e) => e.type === 'TextInput' && e.props.value === 'Kitchen tablet');
const label = elements.findIndex((e) => e.type === 'Text' && e.props.children === 'settings.deviceName');
expect('the device name field is on the settings screen', field >= 0, true);
expect('a label naming it stands above the field', label >= 0 && label < field, true);

if (problems.length) {
  console.error('The name the phone goes by:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log('Device name: the first hello carries the chosen name, a rename waits for the calls in flight, and the field is labelled.');
