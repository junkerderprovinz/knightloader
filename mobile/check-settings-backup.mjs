// The settings backup: the file the phone writes, how it reads one back, and
// the age lock over the keys of its connections.
//
// testdata/age-passphrase.age was locked by filippo.io/age in Go with the
// password below, so the port has to open what age itself writes, and age has
// to open what the port writes (the same file format, byte for byte).
//
// Run by hand and by CI, from mobile/: `node check-settings-backup.mjs`
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire, stripTypeScriptTypes } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);

// The sources run as they ship, side by side in one folder, with the noble
// libraries taken from node_modules.
const sources = { age: 'backup/age.ts', settingsFile: 'backup/settingsFile.ts', base64: 'api/base64.ts', seedphrase: 'api/seedphrase.ts', sha256: 'api/sha256.ts', wordlist: 'api/wordlist.ts' };
const dir = mkdtempSync(join(tmpdir(), 'settings-backup-'));
let age;
let file;
try {
  for (const [name, path] of Object.entries(sources)) {
    const code = stripTypeScriptTypes(readFileSync(join(here, 'src', path), 'utf8'))
      .replace(/'(@noble\/[^']+)'/g, (_, spec) => `'${pathToFileURL(require.resolve(spec)).href}'`)
      .replace(/'\.\.?\/(?:api\/|backup\/)?([A-Za-z0-9]+)'/g, "'./$1.mjs'");
    writeFileSync(join(dir, `${name}.mjs`), code);
  }
  age = await import(pathToFileURL(join(dir, 'age.mjs')).href);
  file = await import(pathToFileURL(join(dir, 'settingsFile.mjs')).href);
} finally {
  rmSync(dir, { recursive: true, force: true });
}

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};
const refusal = async (what, run, want) => {
  try {
    await run();
    problems.push(`${what}: went through, want ${want.name}`);
  } catch (e) {
    if (!(e instanceof want)) problems.push(`${what}: threw ${e?.constructor?.name} (${e?.message}), want ${want.name}`);
  }
};

const text = (bytes) => new TextDecoder().decode(bytes);
const bytes = (s) => new TextEncoder().encode(s);
let counter = 0;
const random = (n) => Uint8Array.from({ length: n }, () => (counter = (counter * 31 + 7) % 251));
// A cheap work factor where the cost is not what a case is about.
const QUICK = 10;

// age

const PASSWORD = 'tilting at windmills';
const fixture = new Uint8Array(readFileSync(join(here, 'testdata', 'age-passphrase.age')));
const fixturePlain = readFileSync(join(here, 'testdata', 'age-passphrase.txt'), 'utf8');

expect('a file locked by age in Go opens with its password', text(await age.openAge(fixture, PASSWORD)), fixturePlain);
await refusal('a wrong password is refused as one', () => age.openAge(fixture, 'tilting at giants'), age.WrongPassword);

const locked = await age.lockAge(bytes('the keys of the group'), 'swordfish', random);
expect('the app locks at work factor 16, as ArrowLoop and BombVault do', /^-> scrypt [A-Za-z0-9+/]{22} 16$/m.test(text(locked.slice(0, 80))), true);
expect('what the app locks opens again', text(await age.openAge(locked, 'swordfish')), 'the keys of the group');

const quick = await age.lockAge(bytes('a short text'), 'swordfish', random, QUICK);
// The header is checked before scrypt runs. Run at these factors, scrypt would
// take seconds and gigabytes, or throw an error of its own.
const stanza = text(quick).match(/^-> scrypt (\S+) (\S+)$/m);
const restanza = (line) => bytes(text(quick).replace(stanza[0], line));
const started = Date.now();
for (const [what, line] of [
  ['a work factor of 19, more than the app spends', `-> scrypt ${stanza[1]} 19`],
  ['a work factor of 30', `-> scrypt ${stanza[1]} 30`],
  ['no work factor', `-> scrypt ${stanza[1]}`],
  ['a work factor that is no number', `-> scrypt ${stanza[1]} ten`],
  ['a work factor with a leading zero', `-> scrypt ${stanza[1]} 010`],
  ['a salt of 15 bytes', `-> scrypt ${'A'.repeat(20)} ${QUICK}`],
  ['a salt of 17 bytes', `-> scrypt ${'A'.repeat(23)} ${QUICK}`],
  ['no salt', `-> scrypt ${QUICK}`],
]) {
  await refusal(`a stanza with ${what} is refused as damage`, () => age.openAge(restanza(line), 'swordfish'), age.DamagedAge);
}
expect('the stanza is refused before scrypt runs', Date.now() - started < 1000, true);
expect('the app never opens more than it may spend', age.MAX_WORK_FACTOR, 18);
const flipped = quick.slice();
flipped[flipped.length - 3] ^= 1;
await refusal('a changed byte in the payload is damage, not a wrong password', () => age.openAge(flipped, 'swordfish'), age.DamagedAge);
const header = quick.slice();
header[text(quick).indexOf('--- ') + 6] ^= 1;
await refusal('a changed header mac is damage', () => age.openAge(header, 'swordfish'), age.DamagedAge);
await refusal('a file that is not age at all is damage', () => age.openAge(bytes('{"kind":"other"}'), 'swordfish'), age.DamagedAge);

for (const size of [0, 65536, 2 * 65536 + 5]) {
  const plain = Uint8Array.from({ length: size }, (_, i) => i % 256);
  const back = await age.openAge(await age.lockAge(plain, 'swordfish', random, QUICK), 'swordfish');
  expect(`${size} bytes come back whole`, back.length === size && back.every((b, i) => b === plain[i]), true);
}

// The file

const bottich = {
  kind: 'relay', id: 'c1', name: 'Bottich', relayUrl: 'wss://parleyport.halleluja.design/relay/connect',
  relayKey: 'k'.repeat(64), relayFrameKey: 'f'.repeat(64), peerAuthKey: 'a'.repeat(64), instanceId: 'i1',
};
const attic = { ...bottich, id: 'c2', name: 'Attic', instanceId: 'i2' };
const own = {
  kind: 'relay', id: 'c3', name: 'Office', relayUrl: 'wss://relay.example.org/relay/connect',
  relayKey: 'o'.repeat(64), relayFrameKey: 'e'.repeat(64), instanceId: 'i3',
};
const identity = { memberKey: '1'.repeat(64), groupKeys: { ['o'.repeat(64)]: '2'.repeat(64) } };
const { connections, secrets } = file.splitKeys([bottich, attic, own], identity);

expect('connections in one group share its number', connections.map((c) => c.group), [0, 0, 1]);
expect('a connection keeps its name, relay and instance', connections[2], {
  id: 'c3', name: 'Office', relayUrl: own.relayUrl, instanceId: 'i3', group: 1,
});
expect('the keys come back onto their connections', file.joinKeys(connections, secrets), [bottich, attic, own]);
expect('the member keys come back as they were', file.identityOf(secrets), identity);

// The relay is inside the lock too, since the keys are sent to it.
const moved = connections.map((c) => ({ ...c, relayUrl: 'wss://elsewhere.example/connect' }));
expect('a relay changed in the readable part is not taken', file.joinKeys(moved, secrets).map((c) => c.relayUrl), [bottich.relayUrl, attic.relayUrl, own.relayUrl]);
const older = { ...secrets, groups: secrets.groups.map(({ relayUrl: _, ...keys }) => keys) };
expect('a backup of an older version comes back whole', file.joinKeys(connections, older), [bottich, attic, own]);
expect('the question before the import names a relay that is not the project’s', file.foreignRelays(connections), [own.relayUrl]);

const settings = {
  language: 'de',
  appearance: { look: { accent: '#E0A100', shape: 'leaf' }, shelf: null, disco: true, oled: false, lockScene: 'glass', motion: 'wild' },
  notifications: { captcha: true, finished: false, failed: true, unpacked: false, unpackFailed: true, accountPaused: true, accountBack: false, stay: true, asked: true, batteryAsked: true },
  deviceName: 'Pixel',
  connections,
  defaultConnection: 'c2',
  dismissed: ['i9'],
};

const plain = file.settingsFile(settings);
const written = JSON.parse(plain);
expect('the file names its kind and version', [written.kind, written.version], ['knightloader-settings', 1]);
const secretValues = ['k'.repeat(64), 'f'.repeat(64), 'a'.repeat(64), 'o'.repeat(64), 'e'.repeat(64), '1'.repeat(64), '2'.repeat(64)];
expect('no key goes into a file without a password', secretValues.filter((s) => plain.includes(s)), []);
expect('only the notification choices travel, not the questions already asked', Object.keys(written.notifications).sort(), [
  'accountBack', 'accountPaused', 'captcha', 'failed', 'finished', 'stay', 'unpackFailed', 'unpacked',
]);

const lockedFile = file.settingsFile(settings, await file.lockSecrets(secrets, 'swordfish', random, QUICK));
expect('no key is readable in a locked file either', secretValues.filter((s) => lockedFile.includes(s)), []);
const read = file.readSettingsFile(lockedFile);
expect('a locked file says so', file.hasLockedKeys(read.backup), true);
expect('the password opens the keys of a locked file', await file.openSecrets(read.backup, 'swordfish'), secrets);
await refusal('a wrong password does not open them', () => file.openSecrets(read.backup, 'sword'), age.WrongPassword);

const back = file.readSettingsFile(plain).backup;
expect('a file without a password reads without keys', file.hasLockedKeys(back), false);
expect('everything but the keys comes back', { ...back, kind: undefined, version: undefined }, {
  ...settings,
  notifications: { captcha: true, finished: false, failed: true, unpacked: false, unpackFailed: true, accountPaused: true, accountBack: false, stay: true },
  kind: undefined,
  version: undefined,
});
expect('the groups that need their words are named by their instances', file.groupsOf(back.connections), [
  { group: 0, relayUrl: bottich.relayUrl, names: ['Bottich', 'Attic'] },
  { group: 1, relayUrl: own.relayUrl, names: ['Office'] },
]);
const fromWords = { groups: [{ relayKey: 'w'.repeat(64), relayFrameKey: 'x'.repeat(64), peerAuthKey: 'y'.repeat(64) }] };
expect('a group nobody gave the words for stays out', file.joinKeys(back.connections, fromWords).map((c) => [c.id, c.relayKey]), [
  ['c1', 'w'.repeat(64)],
  ['c2', 'w'.repeat(64)],
]);

expect('a file of another kind is refused', file.readSettingsFile(JSON.stringify({ kind: 'arrowloop-settings', version: 1 })), { refused: 'kind' });
expect('a file that is no JSON is refused', file.readSettingsFile('***** luckyBackup *****'), { refused: 'kind' });
expect('a file of another version is refused', file.readSettingsFile(JSON.stringify({ ...written, version: 2 })), { refused: 'version' });
const heavy = Buffer.from(restanza(`-> scrypt ${stanza[1]} 30`)).toString('base64');
expect('a lock that asks for too much work is refused when the file is read, before any password', file.readSettingsFile(JSON.stringify({ ...written, secrets: { age: heavy } })), { refused: 'damaged' });
expect('a lock that is no age at all is refused when the file is read', file.readSettingsFile(JSON.stringify({ ...written, secrets: { age: 'bm90IGFnZQ==' } })), { refused: 'damaged' });
expect('a file from before the lock screen had pictures names none', file.readSettingsFile(JSON.stringify({ ...written, appearance: { ...written.appearance, lockScene: undefined } })).backup?.appearance.lockScene, '');
expect('a value of the wrong type is dropped, not trusted', file.readSettingsFile(JSON.stringify({ ...written, deviceName: 7, dismissed: [1, 'i4'] })).backup?.deviceName, '');

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('ok: the settings file carries no key in the clear, its keys open with the password, and age in Go and the app read each other');
