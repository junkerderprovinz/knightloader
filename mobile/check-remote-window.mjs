// A window on another instance runs in a web view that asks the phone on
// 127.0.0.1, which answers the window's own path alone and carries each
// request on to the instance that opened the window. The instance answers
// with a frame of head and body, which goes on to the web view as HTTP.
//
// src/remote/windowHttp.ts imports nothing at run time, so node strips its
// types and these checks call the real functions.
//
// Run by hand and by CI, from mobile/: `node check-remote-window.mjs`
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { requestOf, unframe, answerHead, refusalAnswer, MAX_BODY } = await import(
  pathToFileURL(join(here, 'src', 'remote', 'windowHttp.ts')).href
);

const problems = [];
const expect = (what, got, want) => {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) problems.push(`${what}: got ${g}, want ${w}`);
};

const base = '/remote/abc/KEY/';
const req = (line, ...rest) => [line, 'Host: 127.0.0.1:41234', ...rest].join('\r\n');

expect('a head not yet complete', requestOf(req(`GET ${base} HTTP/1.1`), base), null);
expect(
  'the window page',
  requestOf(req(`GET ${base} HTTP/1.1`, 'accept: text/html', '', ''), base),
  { method: 'GET', target: '/', header: { Host: ['127.0.0.1:41234'], Accept: ['text/html'] }, body: [] },
);
expect(
  'a path below it keeps its query',
  requestOf(req(`GET ${base}api/tasks?x=1 HTTP/1.1`, '', ''), base)?.target,
  '/api/tasks?x=1',
);
expect('a path outside the window', requestOf(req('GET /remote/abc/OTHER/ HTTP/1.1', '', ''), base), 404);
expect('the bare root', requestOf(req('GET / HTTP/1.1', '', ''), base), 404);
expect('a line that is no request', requestOf('GARBAGE\r\n\r\n', base), 400);
expect('a body still on its way', requestOf(req(`POST ${base}api/links HTTP/1.1`, 'Content-Length: 5', '', 'ab'), base), null);
expect(
  'a body as its bytes',
  requestOf(req(`POST ${base}api/links HTTP/1.1`, 'Content-Length: 3', '', 'a\xffb'), base)?.body,
  [0x61, 0xff, 0x62],
);
expect('a body sent in chunks', requestOf(req(`POST ${base}x HTTP/1.1`, 'Transfer-Encoding: chunked', '', ''), base), 411);
expect('a body larger than a call carries', requestOf(req(`POST ${base}x HTTP/1.1`, `Content-Length: ${MAX_BODY + 1}`, '', ''), base), 413);
expect('a length that does not read', requestOf(req(`POST ${base}x HTTP/1.1`, 'Content-Length: -1', '', ''), base), 400);
expect('a head without end', requestOf(req(`GET ${base} HTTP/1.1`, 'X-A: ' + 'a'.repeat(40 << 10)), base), 431);

const frame = (head, body) => {
  const h = new TextEncoder().encode(JSON.stringify(head));
  const out = new Uint8Array(4 + h.length + body.length);
  new DataView(out.buffer).setUint32(0, h.length);
  out.set(h, 4);
  out.set(body, 4 + h.length);
  return out;
};
const answer = unframe(frame({ status: 200, header: { 'Content-Type': ['text/html'] } }, new Uint8Array([1, 2, 3])));
expect('a frame keeps its head', answer?.head, { status: 200, header: { 'Content-Type': ['text/html'] } });
expect('a frame keeps its body', Array.from(answer?.body ?? []), [1, 2, 3]);
expect('a frame without its length', unframe(new Uint8Array([0, 0, 1])), null);
expect('a frame shorter than it says', unframe(new Uint8Array([0, 0, 1, 0, 123])), null);
expect('a frame whose head is no JSON', unframe(frame({ status: 200 }, new Uint8Array()).map((b, i) => (i === 4 ? 0x20 : b))), null);

expect(
  'the head the web view gets',
  answerHead({ status: 200, header: { 'Content-Type': ['text/html'], 'Content-Length': ['999'], Connection: ['keep-alive'] } }, 3),
  'HTTP/1.1 200 OK\r\nContent-Type: text/html\r\nContent-Length: 3\r\nConnection: close\r\n\r\n',
);
expect(
  'a header that would split the head',
  answerHead({ status: 302, header: { Location: ['/a\r\nSet-Cookie: x=y'] } }, 0),
  'HTTP/1.1 302 Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n',
);
expect(
  'a refusal',
  refusalAnswer(410, 'windowClosed', 'closed'),
  'HTTP/1.1 410 Gone\r\nContent-Type: application/json\r\nContent-Length: 40\r\nConnection: close\r\n\r\n{"code":"windowClosed","error":"closed"}',
);

// The page reads the look its address names with the web interface's own code.
const { lookFragment } = await import(pathToFileURL(join(here, 'src', 'remote', 'windowLook.ts')).href);
const { handedLook } = await import(pathToFileURL(join(here, '..', 'web', 'src', 'lib', 'windowLook.ts')).href);
expect('a dark window', Object.fromEntries(handedLook(lookFragment({ dark: true, oled: true, lang: 'de' }))), {
  'kl-theme': 'dark',
  'kl-oled': '1',
  'kl-lang': 'de',
});
expect('a light window', Object.fromEntries(handedLook(lookFragment({ dark: false, oled: false, lang: 'en' }))), {
  'kl-theme': 'light',
  'kl-lang': 'en',
});

// The window and the card say what the web interface says, in every language.
const SAME_AS_WEB = {
  'instance.open': 'instances.open',
  'instance.remoteTitle': 'instances.remoteTitle',
  'instance.remoteTooOld': 'instances.remoteTooOld',
  'instance.remoteFailed': 'instances.remoteFailed',
  'instance.routeDirect': 'pairing.direct',
  'instance.routeRelay': 'pairing.viaRelay',
  'instance.routeYggdrasil': 'pairing.viaYggdrasil',
  'instance.kindContainer': 'instances.kind.container',
  'instance.kindServer': 'instances.kind.server',
  'instance.kindDesktop': 'instances.kind.desktop',
};
for (const f of readdirSync(join(here, 'src', 'i18n')).filter((f) => /^[a-z]{2}\.ts$/.test(f))) {
  const [phone] = Object.values(await import(pathToFileURL(join(here, 'src', 'i18n', f)).href));
  const [web] = Object.values(await import(pathToFileURL(join(here, '..', 'web', 'src', 'lib', 'locales', f)).href));
  for (const [mine, theirs] of Object.entries(SAME_AS_WEB)) expect(`${f}: ${mine}`, phone[mine], web[theirs]);
}

// A member without a password opens in no window on a phone, and the card
// says why in the phone's own words.
const screen = readFileSync(join(here, 'src', 'screens', 'ConnectionsScreen.tsx'), 'utf8');
if (!/code === 'phoneNeedsPassword'\) return t\('instance\.remoteNeedsPassword'\)/.test(screen)) {
  problems.push('ConnectionsScreen: a member without a password does not get its own message');
}
const english = Object.values(await import(pathToFileURL(join(here, 'src', 'i18n', 'en.ts')).href))[0];
for (const f of readdirSync(join(here, 'src', 'i18n')).filter((f) => /^[a-z]{2}\.ts$/.test(f))) {
  const [phone] = Object.values(await import(pathToFileURL(join(here, 'src', 'i18n', f)).href));
  const said = phone['instance.remoteNeedsPassword'];
  if (!said) problems.push(`${f}: instance.remoteNeedsPassword is missing`);
  else if (f !== 'en.ts' && said === english['instance.remoteNeedsPassword']) problems.push(`${f}: instance.remoteNeedsPassword is still English`);
}

// Android refuses the web view plain HTTP, to the phone itself as well, unless
// the release build names the address.
const android = join(here, 'modules', 'remote-window', 'android', 'src');
const read = (...path) => (existsSync(join(android, ...path)) ? readFileSync(join(android, ...path), 'utf8') : '');
const config = /android:networkSecurityConfig="@xml\/(\w+)"/.exec(read('release', 'AndroidManifest.xml'))?.[1];
const plain = [...read('release', 'res', 'xml', `${config}.xml`).matchAll(/<domain includeSubdomains="false">([^<]+)</g)].map((m) => m[1]);
const [, host] = /url: `http:\/\/([^:]+):/.exec(readFileSync(join(here, 'src', 'remote', 'windowServer.ts'), 'utf8'));
expect('the only address open to plain HTTP', plain, [host]);

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('remote window: every check holds');
