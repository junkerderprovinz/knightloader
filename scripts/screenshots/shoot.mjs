// Draws the README pictures of the web UI, the browser extension and the phone
// app, each set into a tilted window or a row of phones by
// frame_screenshots.py, once for GitHub's dark page and once for its light
// one. The web UI is the build in web/dist, driven by Playwright, with every API
// answer and the live socket's frames read from fixtures/. The extension's popup
// comes from extension/src over the film page of its store pictures. The data
// is made up, so nothing of a real instance can end up in a picture, and the
// clock is fixed, so a second run draws the same pictures.
//
//   cd scripts/screenshots
//   npm install && npx playwright install chromium
//   node shoot.mjs                     every picture
//   node shoot.mjs downloads android   only these
//
// CHROME_PATH runs a Chromium of your own instead of Playwright's.
// The frame is rendered by Blender through uv, which fetches what it needs.
// The phone's screens are the captures in phone/, 390x858 at three times its
// size with square corners.

import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { demoPage } from '../../extension/store/demo-page.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const dist = join(root, 'web', 'dist');
const extension = join(root, 'extension');
const fixtures = join(here, 'fixtures');
const out = join(root, '.github', 'assets', 'screenshots');

// Every timestamp in the fixtures lies shortly before this moment.
const NOW = new Date('2026-09-24T14:30:00Z');

// The address the Instances page prints. Nothing listens there: every request
// is answered by this script. home.arpa is reserved for home networks.
const HOST = 'keep.home.arpa';
const PORT = 8749;
const BASE = `http://${HOST}:${PORT}`;

const MIME = {
  '.css': 'text/css',
  '.html': 'text/html',
  '.js': 'text/javascript',
  '.png': 'image/png',
  '.svg': 'image/svg+xml',
  '.woff2': 'font/woff2',
};

// A page in the window is three wide to two high. It is taken three times as
// wide as PAGE_WIDTH, which keeps the text sharp through the tilt. The pages
// with a table or several cards are laid out wider, so more of them fits.
const PAGE_WIDTH = 1080;
const WIDE = 1380;
const SHOT_WIDTH = 3 * PAGE_WIDTH;

/**
 * The pages of the web UI, one picture each. `ready` is a selector that is on
 * screen once the page has its data, and `act` sets the scene up after that.
 */
const SCENES = [
  {
    name: 'overview',
    path: '/',
    width: WIDE,
    ready: 'text=Elephants Dream',
  },
  {
    name: 'downloads',
    path: '/downloads',
    width: WIDE,
    ready: 'text=bbb_sunflower',
  },
  {
    name: 'quick-settings',
    path: '/downloads',
    width: WIDE,
    ready: 'text=bbb_sunflower',
    async act(page) {
      await page.getByRole('button', { name: 'Quick settings' }).click();
      // Enter opens the list with the current choice highlighted; a click does not.
      await page.getByRole('button', { name: /^End-of-queue action/ }).press('Enter');
    },
  },
  { name: 'collector', path: '/collector', width: WIDE, ready: 'text=Sprite Fright' },
  { name: 'appearance', path: '/settings/appearance', ready: 'text=Rainbow mode' },
  {
    name: 'accounts',
    path: '/accounts',
    width: WIDE,
    ready: 'text=Real-Debrid',
    act: (page) => page.getByText('Your accounts', { exact: true }).evaluate((el) => el.scrollIntoView({ block: 'start' })),
  },
  {
    name: 'rules',
    path: '/settings/rules',
    ready: 'text=Open movies',
    // The sample matches fixtures/rules/preview.json. The page then scrolls to
    // the rule list, so the test box fits below it.
    async act(page) {
      await page.getByLabel('Link URL', { exact: true }).fill('https://files.example/d/7f3k2/tears_of_steel_1080p.mkv');
      const name = page.getByLabel('File name', { exact: true });
      await name.fill('tears_of_steel_1080p.mkv');
      await name.blur();
      await page.getByText('Rules, in the order they run').evaluate((el) => el.scrollIntoView({ block: 'start' }));
    },
  },
  { name: 'app', path: '/settings/browsertools', ready: 'text=Firefox' },
  { name: 'instances', path: '/instances', width: WIDE, ready: 'text=Watchtower' },
];

// The phone app's screens, from left to right.
const PHONES = ['add', 'overview', 'downloads'];

// Logos of the services the pictures show, keyed by host: from Dashboard Icons
// where it has one, else the site's own icon. A made-up host such as
// files.example has none and keeps its monogram.
const icons = join(fixtures, 'icons');

/**
 * fixture reads the answer to one request: fixtures/<path>.json for
 * /api/<path>. A query can pick a narrower file, so ?host=youtube.com on
 * ytdlp/formats reads ytdlp/formats/youtube.com.json when that exists.
 */
function fixture(url) {
  const path = url.pathname.replace(/^\/api\//, '');
  const narrow = [...url.searchParams.values()][0];
  for (const name of narrow ? [join(path, narrow), path] : [path]) {
    const file = join(fixtures, `${name}.json`);
    if (existsSync(file)) return readFileSync(file, 'utf8');
  }
  return null;
}

function json(name) {
  return JSON.parse(readFileSync(join(fixtures, `${name}.json`), 'utf8'));
}

/** iconFile finds the logo of the host or of a domain above it. */
function iconFile(host) {
  for (let h = host; h.includes('.'); h = h.slice(h.indexOf('.') + 1)) {
    for (const ext of ['.svg', '.png']) {
      const file = join(icons, h + ext);
      if (existsSync(file)) return file;
    }
  }
  return null;
}

function hosterIcon(route, host) {
  const file = iconFile(host);
  if (!file) return route.fulfill({ status: 204 });
  return route.fulfill({ contentType: MIME[extname(file)], body: readFileSync(file) });
}

function hosterIcons(route, hosts) {
  const answer = { icons: {}, large: [], none: [], pending: [], retryAfter: 0 };
  for (const host of hosts) {
    const file = iconFile(host);
    if (file) answer.icons[host] = `data:${MIME[extname(file)]};base64,${readFileSync(file, 'base64')}`;
    else answer.none.push(host);
  }
  return route.fulfill({ json: answer });
}

async function answer(route, missing) {
  const request = route.request();
  const url = new URL(request.url());
  if (url.pathname === '/api/hosters/icon') return hosterIcon(route, url.searchParams.get('host') ?? '');
  if (url.pathname === '/api/hosters/icons') return hosterIcons(route, url.searchParams.getAll('host'));
  const body = fixture(url);
  if (body !== null) return route.fulfill({ contentType: 'application/json', body });
  // A save the page makes on its own succeeds without changing anything.
  if (request.method() !== 'GET') return route.fulfill({ status: 204 });
  missing.add(url.pathname);
  return route.fulfill({ status: 404 });
}

// The socket opens with the task list and the idle activity counters, as the
// server's does; everything it would send later is left out.
function socket(ws) {
  ws.send(JSON.stringify({ type: 'snapshot', data: json('tasks') }));
  for (const frame of json('ws')) ws.send(JSON.stringify(frame));
}

/** Serves a file of the built web UI, or its index for a page's address. */
function built(route) {
  const file = normalize(join(dist, decodeURIComponent(new URL(route.request().url()).pathname)));
  if (file.startsWith(dist) && extname(file) && existsSync(file)) {
    return route.fulfill({ contentType: MIME[extname(file)] ?? 'application/octet-stream', body: readFileSync(file) });
  }
  const index = readFileSync(join(dist, 'index.html'), 'utf8').replace('<head>', '<head><base href="/">');
  return route.fulfill({ contentType: 'text/html', body: index });
}

/** A page of the web UI in the dark theme. */
async function webPage(browser, scene, missing) {
  const width = scene.width ?? PAGE_WIDTH;
  const context = await browser.newContext({
    viewport: { width, height: (width * 2) / 3 },
    deviceScaleFactor: SHOT_WIDTH / width,
    locale: 'en-US',
    timezoneId: 'UTC',
    colorScheme: 'dark',
    // The pictures show where each page settles, not a transition halfway.
    reducedMotion: 'reduce',
  });
  await context.clock.setFixedTime(NOW);
  await context.addInitScript(() => {
    localStorage.setItem('kl-theme', 'dark');
    localStorage.setItem('kl-lang', 'en');
  });
  await context.route(`${BASE}/**`, built);
  await context.route('**/api/**', (route) => answer(route, missing));
  await context.routeWebSocket('**/api/ws', socket);

  const page = await context.newPage();
  await page.goto(BASE + scene.path);
  await page.locator(scene.ready).first().waitFor();
  if (scene.act) await scene.act(page);
  await page.evaluate(() => document.fonts.ready);
  // Two ticks of the speed curve, so the live end has joined the history.
  await page.waitForTimeout(2500);
  const png = await page.screenshot();
  await context.close();
  return png;
}

// The extension's pages run in a plain tab rather than as an installed
// extension: the chrome.* calls are answered by a stub, and group.js's
// withGroup is swapped for one that returns two instances without the relay.

const SIBLINGS = [
  { instanceId: 'a1', name: 'Keep', deployment: 'container' },
  { instanceId: 'b2', name: 'Gatehouse', deployment: 'desktop' },
];
const GB = 1e9;
const MB = 1e6;
const SIBLING_API = {
  a1: {
    '/api/queue': { halted: false, running: 2 },
    '/api/queue/counters': { files: 3, running: 2, remaining: 2.4 * GB, speed: 38 * MB },
    '/api/remote-access': { addresses: [{ url: BASE }] },
  },
  b2: {
    '/api/queue': { halted: true, running: 0 },
    '/api/queue/counters': { files: 1, running: 0 },
    '/api/remote-access': { addresses: [{ url: `http://gatehouse.home.arpa:${PORT}` }] },
  },
};
// BIP39's all-zero test vector: a valid phrase that opens no real group.
const PHRASE = `${'abandon '.repeat(11)}about`;
const FILM = { id: 1, title: 'Big Buck Bunny · Open Movies', url: 'https://openmovies.example/films/big-buck-bunny' };

function stubChrome({ local, manifest, tab }) {
  const area = (mem) => ({
    async get(keys) {
      if (keys == null) return { ...mem };
      const list = typeof keys === 'string' ? [keys] : Array.isArray(keys) ? keys : Object.keys(keys);
      const got = typeof keys === 'object' && !Array.isArray(keys) ? { ...keys } : {};
      for (const k of list) if (k in mem) got[k] = mem[k];
      return got;
    },
    async set(items) {
      Object.assign(mem, items);
    },
    async remove(keys) {
      for (const k of [].concat(keys)) delete mem[k];
    },
    onChanged: { addListener() {}, removeListener() {} },
  });
  const event = { addListener() {}, removeListener() {}, hasListener: () => false };
  const noop = () => {};
  window.chrome = {
    storage: { local: area(local), session: area({}), onChanged: event },
    runtime: { id: 'knightloader', getManifest: () => manifest, getURL: (p) => p, sendMessage: async () => ({}), openOptionsPage: noop, onMessage: event },
    tabs: { query: async () => [tab], create: noop },
    permissions: { contains: async () => true, request: async () => true, remove: async () => true, onAdded: event, onRemoved: event },
    action: { setBadgeText: noop, setTitle: noop },
    scripting: { getRegisteredContentScripts: async () => [] },
    declarativeNetRequest: { getEnabledRulesets: async () => [] },
  };
}

const fakeGroup = `
withGroup = async (work) => work({
  siblings: ${JSON.stringify(SIBLINGS)},
  call: async (id, method, path) => ({ status: 200, body: JSON.stringify((${JSON.stringify(SIBLING_API)})[id][path]) }),
});`;

async function cached(file, url) {
  const path = join(tmpdir(), `KnightLoader-${file}`);
  if (!existsSync(path)) {
    const res = await fetch(url, { headers: { 'user-agent': 'knightloader-readme-pictures' } });
    if (!res.ok) throw new Error(`${file}: fetch ${res.status}`);
    writeFileSync(path, Buffer.from(await res.arrayBuffer()));
  }
  return readFileSync(path);
}

// The extension's files and the film page are served by request interception
// under a made-up origin, so no port is opened for them.
const EXT_BASE = 'https://readme.knightloader.invalid';

async function serveExtension(context, images) {
  await context.route(`${EXT_BASE}/**`, (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === '/film') return route.fulfill({ contentType: 'text/html', body: demoPage({ poster: '/poster.jpg', still: '/still.jpg' }) });
    if (path in images) return route.fulfill({ contentType: 'image/jpeg', body: images[path] });
    const file = normalize(join(extension, decodeURIComponent(path)));
    if (!file.startsWith(extension) || !existsSync(file)) return route.fulfill({ status: 404 });
    let body = readFileSync(file);
    if (file === join(extension, 'src', 'group.js')) body = body.toString() + fakeGroup;
    return route.fulfill({ contentType: MIME[extname(file)] ?? 'application/octet-stream', body });
  });
}

/** The film page with the popup hanging from the top right corner. */
async function extensionPage(browser) {
  const images = {
    '/poster.jpg': await cached(
      'bbb-poster.jpg',
      'https://upload.wikimedia.org/wikipedia/commons/thumb/c/c5/Big_buck_bunny_poster_big.jpg/960px-Big_buck_bunny_poster_big.jpg',
    ),
    '/still.jpg': await cached('bbb-forest.jpg', 'https://upload.wikimedia.org/wikipedia/commons/6/69/Big_Buck_Bunny_-_forest.jpg'),
  };
  const manifest = JSON.parse(readFileSync(join(extension, 'src', 'manifest.json'), 'utf8'));

  const popupContext = await browser.newContext({ viewport: { width: 420, height: 800 }, deviceScaleFactor: 3, colorScheme: 'dark' });
  await popupContext.addInitScript(stubChrome, { local: { phrase: PHRASE, defaultInstance: 'a1', language: 'en' }, manifest, tab: FILM });
  await serveExtension(popupContext, images);
  const popupTab = await popupContext.newPage();
  await popupTab.goto(`${EXT_BASE}/src/popup.html`);
  await popupTab.evaluate(() => document.fonts.ready);
  await popupTab.locator('.glim-instance .glim-status').first().waitFor();
  // Past the cards' fade-in.
  await popupTab.waitForTimeout(900);
  const popup = await popupTab.locator('body').screenshot({ animations: 'disabled' });
  await popupContext.close();

  const pageContext = await browser.newContext({ viewport: { width: PAGE_WIDTH, height: (PAGE_WIDTH * 2) / 3 }, deviceScaleFactor: 3, colorScheme: 'dark' });
  await serveExtension(pageContext, images);
  const pageTab = await pageContext.newPage();
  await pageTab.goto(`${EXT_BASE}/film`);
  await pageTab.evaluate(() => document.fonts.ready);
  await pageTab.evaluate((src) => {
    const img = document.createElement('img');
    img.src = src;
    img.style.cssText =
      'position:fixed;top:4px;right:14px;width:420px;border-radius:10px;box-shadow:0 0 0 1px #474747,0 20px 40px rgba(0,0,0,.5)';
    document.body.append(img);
    return img.decode();
  }, `data:image/png;base64,${popup.toString('base64')}`);
  const page = await pageTab.screenshot();
  await pageContext.close();
  return page;
}

function run(tool, args) {
  const r = spawnSync(tool, args, { stdio: 'inherit' });
  if (r.status !== 0) throw new Error(`${tool} ${args.join(' ')} exited with ${r.status}`);
}

function frame(kind, shots, name) {
  for (const [file, light] of [[`${name}.png`, []], [`${name}-light.png`, ['--light']]]) {
    run('uv', [
      ...'run --no-project --python 3.13 --with bpy --with pillow --extra-index-url https://download.blender.org/pypi/ python'.split(' '),
      join(root, 'scripts', 'frame_screenshots.py'),
      ...light,
      kind,
      ...shots,
      join(out, file),
    ]);
  }
}

const names = [...SCENES.map((s) => s.name), 'android', 'extension'];
const wanted = process.argv.slice(2);
const unknown = wanted.filter((w) => !names.includes(w));
if (unknown.length) {
  console.error(`no such picture: ${unknown.join(', ')}; there are ${names.join(', ')}`);
  process.exit(2);
}
const picked = (name) => wanted.length === 0 || wanted.includes(name);

const shots = mkdtempSync(join(tmpdir(), 'knightloader-shots-'));
const missing = new Set();
const pages = [];
const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || undefined });
try {
  const keep = (name, png) => {
    writeFileSync(join(shots, `${name}.png`), png);
    pages.push(name);
  };
  for (const scene of SCENES.filter((s) => picked(s.name))) keep(scene.name, await webPage(browser, scene, missing));
  if (picked('extension')) keep('extension', await extensionPage(browser));
} finally {
  await browser.close();
}
if (missing.size) console.warn(`answered 404, no fixture: ${[...missing].sort().join(', ')}`);

for (const name of pages) frame('window', [join(shots, `${name}.png`)], name);
if (picked('android')) frame('phones', PHONES.map((name) => join(here, 'phone', `${name}.png`)), 'android');
rmSync(shots, { recursive: true });
