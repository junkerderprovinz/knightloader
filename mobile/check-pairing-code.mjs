// The app reads the QR code beside the phrase the way the server writes it.
//
// relay.PairingCode puts the instance's own relay on a second line, and
// src/api/pairingCode.ts reads it back. Every row of the Go test's table,
// TestPairingCode in internal/federation/wire_test.go, is scanned here: a code
// without a second line pairs on the project relay, a wss:// relay is taken
// over, and anything else is refused rather than dialled, since the app
// permits no cleartext traffic. The connect screen has no field for a relay:
// scanned or pasted words search the relay that came with them, other words the
// project relay. A second press on Add while the first one saves adds nothing.
//
// Run by hand and by CI, from mobile/: `node check-pairing-code.mjs`
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { compile, mount } from './stand-in-react.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const { readPairingCode } = await import(pathToFileURL(join(here, 'src', 'api', 'pairingCode.ts')).href);
const goTest = readFileSync(join(here, '..', 'internal', 'federation', 'wire_test.go'), 'utf8');

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const phrase = goTest.match(/^func TestPairingCode\(t \*testing\.T\) \{\n\tconst phrase = "([^"]+)"/m)?.[1];
const table = goTest.match(/^func TestPairingCode\([\s\S]*?^\}$/m);
if (!phrase || !table) {
  console.error('TestPairingCode was not found; the patterns in this check no longer match internal/federation/wire_test.go');
  process.exit(1);
}

const rows = [...table[0].matchAll(/\{"([^"]*)", [^,]+, phrase(?: \+ "\\n([^"]*)")?\}/g)];
if (rows.length === 0) problems.push('TestPairingCode has no rows this check can read');
for (const [, name, relay] of rows) {
  const code = relay === undefined ? phrase : `${phrase}\n${relay}`;
  const want =
    relay === undefined
      ? { words: phrase }
      : relay.startsWith('wss://')
        ? { words: phrase, relay }
        : { words: phrase, refused: relay };
  expect(name, readPairingCode(code), want);
}

const relay = 'wss://relay.example.com/relay/connect';
expect('words typed on several lines are still words', readPairingCode(phrase.replaceAll(' ', '\n')), {
  words: phrase.replaceAll(' ', '\n'),
});
expect('a relay on the same line', readPairingCode(`${phrase} ${relay}`), { words: phrase, relay });
expect('a trailing line break', readPairingCode(`${phrase}\n${relay}\n`), { words: phrase, relay });
expect('the scheme in capitals', readPairingCode(`${phrase}\nWSS://relay.example.com`), {
  words: phrase,
  relay: 'wss://relay.example.com',
});
for (const address of [
  'ws://relay.example.com/relay/connect',
  'http://relay.example.com',
  'https://relay.example.com',
  'wss://',
  'wss://user@relay.example.com',
  'ftp://relay.example.com',
]) {
  expect(`${address} is refused`, readPairingCode(`${phrase}\n${address}`), { words: phrase, refused: address });
}

const DEFAULT = 'wss://project.example/relay/connect';
const split = (p) => p.split(/[\s,]+/).filter(Boolean);
const connectScreen = ({ relayClientFor, clipboard = () => '', connections }) =>
  compile(join(here, 'src', 'screens', 'RelayConnectScreen.tsx'), {
    'react-native': { Animated: { View: 'Animated.View' }, StyleSheet: { create: (s) => s }, View: 'View' },
    'expo-clipboard': { getStringAsync: async () => clipboard() },
    '../components/QRScanner': { __esModule: true, default: 'QRScanner' },
    '../api/relayClient': { closeRelayClient() {}, relayClientFor },
    '../api/seedphrase': {
      DEFAULT_RELAY_URL: DEFAULT,
      PhraseError: class extends Error {},
      WORD_COUNT: 12,
      keyFromPhrase: () => 'key',
      frameKeyFromPhrase: () => new Uint8Array(32),
      peerAuthFromPhrase: () => new Uint8Array(32),
    },
    '../api/phraseWords': {
      splitPhrase: split,
      checkPhrase: (p) => ({ words: split(p), unknown: [], complete: split(p).length === 12 }),
    },
    '../api/pairingCode': { readPairingCode },
    '../api/savedConnections': { currentRelay: (url) => url },
    '../api/deviceName': { deviceName: () => 'Phone' },
    '../api/sha256': { toHex: () => 'ab' },
    '../storage/relayIdentity': { memberOptions: async () => ({ selfId: 'phone', memberSeed: null }) },
    '../storage/connections': {
      addConnection: connections?.add ?? (async () => {}),
      listConnections: connections?.list ?? (async () => []),
      newConnectionId: () => Math.random().toString(36).slice(2),
      setActiveConnectionId: async () => {},
    },
    '../theme/AppearanceContext': { useAppearance: () => ({ c: {}, card: {}, accent: '', corners: {} }) },
    '../theme/MotionContext': { useShake: () => ({ style: {}, shake() {} }) },
    '../theme/tokens': { NUM: {}, TYPE: {} },
    '../i18n/I18nContext': { useT: () => ({ t: (key) => key }) },
    '../components/ButtonRow': { ButtonRow: 'ButtonRow' },
    '../components/InfoTip': { InfoTip: 'InfoTip' },
    '../components/glim': { EmptyState: 'EmptyState', GlimButton: 'GlimButton' },
    '../components/IconBadge': {
      Connect: 'Connect',
      Paste: 'Paste',
      Scan: 'Scan',
      boxForInk: (n) => n,
    },
    '../components/Moving': { MovingScroll: 'MovingScroll' },
    '../components/shell': { SubHead: 'SubHead' },
    '../components/Text': { Text: 'Text', TextInput: 'TextInput' },
  }).default;

// The connect screen keeps the relay that came with the words. When the instance
// has not answered by the time the spinner stops, Connect is what somebody
// presses next, and it has to search the same relay again rather than the
// project relay, where that instance never shows up.
{
  // The empty list says its piece once the screen stops searching.
  const { setTimeout: wait } = globalThis;
  globalThis.setTimeout = (fn) => wait(fn);
  const dialled = [];
  let clipboard = '';
  const RelayConnectScreen = connectScreen({
    clipboard: () => clipboard,
    relayClientFor: ({ url }) => {
      dialled.push(url);
      return { subscribe: () => () => {}, siblings: () => [] };
    },
  });

  const screen = mount(() => RelayConnectScreen({ onConnected() {}, onBack() {} }));
  const find = (shown, test) => shown.elements.find((e) => test(e.type, e.props))?.props;
  const scan = async (code) => {
    find(screen.shown(), (type) => type === 'QRScanner').onScanned(code);
    return screen.settle();
  };
  const press = async (label) => {
    find(screen.shown(), (type, props) => type === 'GlimButton' && props.label === label).onPress();
    return screen.settle();
  };
  const last = () => dialled.at(-1);
  const field = (placeholder) => find(screen.shown(), (type, props) => type === 'TextInput' && props.placeholder === placeholder);
  const type = async (placeholder, text) => {
    field(placeholder).onChangeText(text);
    return screen.settle();
  };

  await screen.settle();
  await scan(`${phrase}\n${relay}`);
  expect('a scanned code searches the relay it names', last(), relay);
  await press('relay.joinButton');
  expect('Connect after a scan searches the relay the code named', last(), relay);
  await scan(phrase);
  await press('relay.joinButton');
  expect('Connect after a code without a relay searches the project relay', last(), DEFAULT);
  const words = () => field('relay.phrasePlaceholder').value;
  const says = (key) => screen.shown().elements.some((e) => [e.props.children, e.props.text].flat().includes(key));

  expect('the words are all there is to enter', screen.shown().elements.filter((e) => e.type === 'TextInput').length, 1);
  expect('words that name no relay say how to reach a group on its own', says('relay.ownRelayHint'), true);
  clipboard = `${phrase}\n${relay}`;
  await press('relay.pasteButton');
  expect('a pasted address stays out of the word field', words(), phrase);
  await press('relay.joinButton');
  expect('pasted words search the relay copied with them', last(), relay);
  expect('words that name their relay need no hint', says('relay.ownRelayHint'), false);
  await type('relay.phrasePlaceholder', `${phrase} `);
  await press('relay.joinButton');
  expect('a space after the words changes nothing', last(), relay);

  const other = phrase.split(' ').reverse().join(' ');
  await type('relay.phrasePlaceholder', other);
  await press('relay.joinButton');
  expect('other words search the project relay', last(), DEFAULT);
  await type('relay.phrasePlaceholder', `${other}\n${relay}`);
  expect("the keyboard's own paste keeps the address out of the word field too", words(), other);
  await press('relay.joinButton');
  expect('and searches the relay in it', last(), relay);
  clipboard = other;
  await press('relay.pasteButton');
  await press('relay.joinButton');
  expect('the same words copied without an address search the project relay', last(), DEFAULT);

  const before = dialled.length;
  clipboard = `${phrase}\nws://relay.example.com/relay/connect`;
  await press('relay.pasteButton');
  await press('relay.joinButton');
  expect('a cleartext address searches nothing', dialled.length, before);
  expect('and says why', says('relay.errInsecureRelay'), true);
  screen.unmount();
  globalThis.setTimeout = wait;
}

// A second press on Add while the first save still runs saves nothing more:
// both presses would read the list before either wrote to it, and the instance
// would be on the overview twice.
{
  const saved = [];
  let connected = 0;
  const RelayConnectScreen = connectScreen({
    relayClientFor: () => ({
      subscribe: () => () => {},
      siblings: () => [{ instanceId: 'instance-1', name: 'Bottich', deployment: 'container', sealed: true }],
    }),
    connections: {
      list: async () => [...saved],
      add: async (conn) => {
        await new Promise((r) => setTimeout(r, 5));
        saved.push(conn);
      },
    },
  });
  const screen = mount(() => RelayConnectScreen({ onConnected: () => connected++, onBack() {} }));
  const button = (label) => screen.shown().elements.find((e) => e.type === 'GlimButton' && e.props.label === label)?.props;
  await screen.settle();
  screen.shown().elements.find((e) => e.type === 'TextInput' && e.props.placeholder === 'relay.phrasePlaceholder').props.onChangeText(phrase);
  await screen.settle();
  button('relay.joinButton').onPress();
  await screen.settle();
  const add = button('relay.saveOneButton');
  add.onPress();
  add.onPress();
  await screen.settle();
  await new Promise((r) => setTimeout(r, 30));
  await screen.settle();
  expect('a double press on Add saves the instance once', saved.map((c) => c.instanceId), ['instance-1']);
  expect('and opens it once', connected, 1);
  screen.unmount();
}

// Saving after a scan: the instances whose announce opened under the group's
// key are saved, every saved connection of the group takes the key of the
// local network, the instance that opens carries it, and the words leave the
// screen.
{
  const group = { kind: 'relay', relayUrl: DEFAULT, relayKey: 'key', relayFrameKey: '' };
  let saved = [
    { ...group, id: 'old-1', name: 'Bottich', instanceId: 'instance-1' },
    { ...group, id: 'old-2', name: 'Desktop', instanceId: 'instance-2' },
    { ...group, relayKey: 'other', id: 'elsewhere', name: 'Elsewhere', instanceId: 'instance-9' },
  ];
  let opened = null;
  const RelayConnectScreen = connectScreen({
    relayClientFor: () => ({
      subscribe: () => () => {},
      siblings: () => [
        { instanceId: 'instance-1', name: 'Bottich', deployment: 'container', sealed: true },
        { instanceId: 'planted', name: '', deployment: '', sealed: false },
      ],
    }),
    connections: {
      list: async () => [...saved],
      add: async (conn) => {
        saved = [...saved.filter((c) => c.id !== conn.id), conn];
      },
    },
  });
  const screen = mount(() => RelayConnectScreen({ onConnected: (c) => (opened = c), onBack() {} }));
  const input = () => screen.shown().elements.find((e) => e.type === 'TextInput' && e.props.placeholder === 'relay.phrasePlaceholder').props;
  await screen.settle();
  input().onChangeText(phrase);
  await screen.settle();
  screen.shown().elements.find((e) => e.type === 'GlimButton' && e.props.label === 'relay.joinButton').props.onPress();
  await screen.settle();
  const add = screen.shown().elements.find((e) => e.type === 'GlimButton' && e.props.label === 'relay.saveOneButton');
  expect('only an instance whose announce opened is offered', !!add, true);
  add?.props.onPress();
  await screen.settle();
  await new Promise((r) => setTimeout(r, 10));
  await screen.settle();
  expect('an announce that did not open is not saved', saved.some((c) => c.instanceId === 'planted'), false);
  expect(
    'every saved connection of the group takes the key of the local network',
    saved.filter((c) => c.relayKey === 'key').map((c) => [c.id, typeof c.peerAuthKey]),
    [
      ['old-1', 'string'],
      ['old-2', 'string'],
    ],
  );
  expect('and no connection of another group', saved.find((c) => c.id === 'elsewhere').peerAuthKey, undefined);
  expect('the instance that opens carries the key', typeof opened?.peerAuthKey, 'string');
  expect('the words leave the screen', input().value, '');
  screen.unmount();
}

if (problems.length) {
  console.error('The app reads the pairing code differently from how the server writes it:\n' + problems.map((p) => '  ' + p).join('\n'));
  process.exit(1);
}
console.log(`Pairing codes: ${rows.length} server cases and the app's own read as written, the words search the relay that came with them, and Add saves once.`);
