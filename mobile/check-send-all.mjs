// What the phone serves on 127.0.0.1, to a window's web view or a player,
// reaches it whole. The socket below behaves as react-native-tcp-socket's
// does: a write goes out on the socket's own thread, an end without data on
// another one, so it can close the socket under writes still waiting, and an
// end with data closes only after its own write.
//
// src/net/sendAll.ts imports nothing at run time, so node strips its types
// and these checks call the real function.
//
// Run by hand and by CI, from mobile/: `node check-send-all.mjs`
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const { sendAll } = await import(pathToFileURL(join(here, 'src', 'net', 'sendAll.ts')).href);

const problems = [];
const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

function socket(highWater) {
  const got = [];
  const waiting = [];
  const listeners = {};
  let buffered = 0;
  let closed = false;
  const run = () => {
    const w = waiting.shift();
    if (!closed) got.push(...w.data);
    buffered -= w.data.length;
    w.done?.();
    if (buffered < highWater && listeners.drain) {
      const drain = listeners.drain;
      delete listeners.drain;
      drain();
    }
  };
  return {
    got,
    closed: () => closed,
    write(data, done) {
      waiting.push({ data: Uint8Array.from(data), done });
      buffered += data.length;
      setTimeout(run, 0);
      return buffered < highWater;
    },
    end(data) {
      if (data) this.write(data, () => (closed = true));
      else closed = true;
    },
    once(event, listener) {
      listeners[event] = listener;
    },
  };
}

const bytes = (n, from = 0) => Uint8Array.from({ length: n }, (_, i) => (from + i) % 251);

async function check(what, parts, piece, highWater) {
  const s = socket(highWater);
  await sendAll(s, parts, piece);
  for (let i = 0; i < 50; i++) await tick();
  const want = parts.flatMap((p) => [...p]);
  if (s.got.length !== want.length || s.got.some((b, i) => b !== want[i])) {
    problems.push(`${what}: ${s.got.length} of ${want.length} bytes arrived`);
  }
  if (!s.closed()) problems.push(`${what}: the socket was left open`);
}

await check('a small page reaches the web view whole', [bytes(40), bytes(600, 40)], 256 << 10, 1 << 20);
await check('a large file reaches the web view whole', [bytes(40), bytes(5000, 40)], 512, 1024);
await check('an answer without a body still goes out', [bytes(40), new Uint8Array(0)], 256 << 10, 1 << 20);

const piecewise = socket(1 << 20);
await sendAll(piecewise, [bytes(300)], 100, false);
await sendAll(piecewise, [bytes(300, 300)], 100, true);
for (let i = 0; i < 50; i++) await tick();
if (piecewise.got.length !== 600 || !piecewise.closed()) {
  problems.push(`an answer sent in two calls: ${piecewise.got.length} of 600 bytes, closed ${piecewise.closed()}`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log('send all: ok');
