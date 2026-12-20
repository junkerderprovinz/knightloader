// The hoster list as the README and the manual's hoster page show it:
// clients.json, which a test in internal/app writes from the running app's own
// clients and the accounts catalogue, with each entry's name, logo and tile
// colours from the web interface. A client the interface does not name yet
// keeps the name its code gives it. Nothing here writes a file, so
// check-docs-claims.mjs can hold the outputs to what it returns.

import { existsSync, readFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (...p) => readFileSync(join(ROOT, ...p), 'utf8');

export const OUT = {
  page: 'docs/hosters.md',
  logos: 'docs/assets/hosterlist/logos',
  readme: 'README.md',
  icons: '.github/assets/hosterlist/icons',
};

export const DOCS_URL = 'https://junkerderprovinz.github.io/knightloader/hosters/';

const README_START = '<!-- hoster-list: written by scripts/hosterlist/gen.mjs -->';
const README_END = '<!-- /hoster-list -->';

// The names the task list and the priority card give the backends.
function productNames() {
  const block = read('web', 'src', 'lib', 'resolverLabels.ts').match(/const PRODUCT_NAMES[^{]*\{([\s\S]*?)\r?\n\};/)[1];
  return new Map([...block.matchAll(/^\s*'?([\w-]+)'?: '([^']+)',\r?$/gm)].map((m) => [m[1], m[2]]));
}

// The vector marks of the login picker, by the catalog id they are filed
// under: a debrid service's id or a hoster's main domain.
function catalogMarks() {
  const marksTs = read('web', 'src', 'lib', 'catalogs', 'downloadMarks.ts');
  const marks = new Map();
  for (const m of marksTs.matchAll(/^const (\w+): TileMark = \{([\s\S]*?)\r?\n\};/gm)) {
    const field = (name) => m[2].match(new RegExp(`^\\s*${name}: '([^']+)',`, 'm'))?.[1];
    marks.set(m[1], {
      svg: field('svg'),
      hover: field('hover'),
      tile: field('tile'),
      ink: field('ink'),
      wordmark: /^\s*wordmark: true,/m.test(m[2]),
    });
  }
  const providers = read('web', 'src', 'lib', 'catalogs', 'downloadProviders.ts');
  const byId = new Map();
  for (const m of providers.matchAll(/\{ id: "([^"]+)",[^}]*\bmark: M\.(\w+) \}/g)) {
    if (marks.has(m[2])) byId.set(m[1], marks.get(m[2]));
  }
  return byId;
}

// The logos bundled with the page and how each stands on a brand tile
// (LogoTile): its tile colours, how it rests (in the text's colour, lifted on
// the dark theme or deepened on the light one) and whether its lit mask is a
// picture of its own.
function bundledLogos() {
  const ts = read('web', 'src', 'lib', 'hosterLogos.ts');
  const logos = new Map();
  for (const m of ts.matchAll(/\['([^']+)', \{([^}]*)\}\]/g)) {
    const field = (name) => m[2].match(new RegExp(`\\b${name}: '([^']+)'`))?.[1];
    logos.set(m[1], { tile: field('tile'), ink: field('ink'), rest: field('rest'), lit: /\blit: true\b/.test(m[2]), wordmark: /\bwordmark: true\b/.test(m[2]), overCatalog: /\boverCatalog: true\b/.test(m[2]) });
  }
  return logos;
}

const file = (rel) => (existsSync(join(ROOT, rel)) ? rel : null);

// The picture a picker's tile shows for an entry: the catalog's vector mark
// unless a bundled one stands in for it, then the logo bundled for one of its
// domains, then a hand-kept service mark, then the icon set built into the
// binary. null where there is none, and the tile shows a monogram.
function logoFor(id, domains, marks, bundled) {
  const own = domains.some((d) => bundled.get(d)?.overCatalog);
  for (const key of own ? [] : [id, ...domains]) {
    if (marks.has(key)) return { kind: 'svg', ...marks.get(key) };
  }
  for (const d of domains) {
    const rel = file(`web/public/hosters/${d}.png`);
    if (rel) {
      const info = bundled.get(d);
      return { kind: 'picture', path: rel, mask: info.lit ? rel.replace(/\.png$/, '.lit.png') : rel, ...info };
    }
  }
  const sources = [`web/src/assets/marks/${id}.svg`, `web/src/assets/marks/${id}.png`];
  for (const d of domains) {
    for (const dir of ['overrides', 'set']) sources.push(`assets/hoster-icons/${dir}/${d}.svg`, `assets/hoster-icons/${dir}/${d}.png`);
  }
  for (const rel of sources) {
    if (file(rel)) return { kind: 'picture', path: rel, mask: rel };
  }
  return null;
}

// monogramHue picks a brand's colour by its name, as HosterIcon does.
function monogramHue(name) {
  let sum = 0;
  for (const c of name) sum = (sum * 31 + c.charCodeAt(0)) >>> 0;
  return sum % 360;
}

const byName = (a, b) => a.name.localeCompare(b.name, 'en', { sensitivity: 'base' });

// The colours a tile lights up in: the mark's, else a monogram's (monogramPaint).
function paint(e) {
  if (e.logo?.tile && e.logo?.ink) return { tile: e.logo.tile, ink: e.logo.ink };
  return { tile: `hsl(${monogramHue(e.name)} 55% 38%)`, ink: '#ffffff' };
}

/** load reads clients.json and gives every entry its name, site, logo and tile colours. */
export function load() {
  const clients = JSON.parse(read('scripts', 'hosterlist', 'clients.json'));
  const names = productNames();
  const marks = catalogMarks();
  const bundled = bundledLogos();
  const missing = [];
  const hosters = clients.hosters.map((h) => {
    const name = names.get(h.id) ?? h.name;
    if (!name) missing.push(`hoster client "${h.id}" has no name, neither in the code nor in PRODUCT_NAMES of web/src/lib/resolverLabels.ts`);
    // The domains of the KVS client are sites of their own, not one hoster's
    // aliases, so none of them stands for the client: the script's demo site does.
    const site = h.package === 'kvs' ? 'kvs-demo.com' : h.domains.find((d) => !d.includes('*'));
    const logoDomains = h.package === 'kvs' ? [site] : h.domains;
    return { ...h, name: name ?? h.id, site, url: `https://${site}/`, logo: logoFor(h.id, logoDomains, marks, bundled) };
  });
  const debrid = clients.debrid.map((d) => ({ ...d, logo: logoFor(d.id, [d.site], marks, bundled) }));
  for (const e of [...hosters, ...debrid]) e.paint = paint(e);
  return { hosters: hosters.sort(byName), debrid: debrid.sort(byName), missing, clients };
}

/** logoCopies is every picture the manual's page shows, with where it comes from. */
export function logoCopies(list) {
  const copies = new Map();
  for (const e of [...list.hosters, ...list.debrid]) {
    if (e.logo?.kind !== 'picture') continue;
    for (const from of new Set([e.logo.path, e.logo.mask])) copies.set(`${OUT.logos}/${basename(from)}`, from);
  }
  return [...copies].map(([to, from]) => ({ from, to })).sort((a, b) => a.to.localeCompare(b.to));
}

const html = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

// Each mark keeps its ids apart from the others on the page.
function scopeIds(svg, n) {
  const ids = [...svg.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]);
  for (const id of ids) {
    svg = svg
      .replaceAll(`id="${id}"`, `id="kl${n}-${id}"`)
      .replaceAll(`url(#${id})`, `url(#kl${n}-${id})`)
      .replaceAll(`href="#${id}"`, `href="#kl${n}-${id}"`);
  }
  return svg;
}

const withClass = (svg, cls) => svg.replace('<svg ', `<svg class="${cls}" `);

// The page is served at hosters/, a folder below the manual's root, and
// MkDocs leaves the addresses in raw HTML as they are.
const logoURL = (rel) => `../assets/hosterlist/logos/${basename(rel)}`;

// mark is what stands at the button's start: the vector mark, which the lit
// tile turns to its ink through --mark-ink, or with a drawing of its own for
// the lit tile; a picture, lit as its mask in the ink; or the first letter on
// a tint of the brand's colour.
function mark(e, n) {
  const l = e.logo;
  if (!l) return `<span class="kl-mono" style="--mono: hsl(${monogramHue(e.name)} 60% 50%)">${html(e.name[0].toUpperCase())}</span>`;
  if (l.kind === 'svg') {
    const rest = scopeIds(l.svg, n);
    return l.hover ? withClass(rest, 'kl-rest') + withClass(scopeIds(l.hover, `${n}h`), 'kl-lit') : rest;
  }
  // Set on the element, so the address is read against the page and not the stylesheet.
  const ink = (cls) => `<span class="${cls} kl-ink" style="-webkit-mask-image: url(${logoURL(l.mask)}); mask-image: url(${logoURL(l.mask)})"></span>`;
  const atRest = l.rest === 'ink' ? ink('kl-rest') : `<img class="kl-rest" src="${logoURL(l.path)}" alt="" loading="lazy">`;
  return atRest + ink('kl-lit');
}

function button(e, n) {
  const box = ['kl-brand-mark'];
  if (e.logo?.wordmark) box.push('kl-brand-mark--word');
  if (e.logo?.rest === 'lift' || e.logo?.rest === 'deepen') box.push(`kl-${e.logo.rest}`);
  return (
    `<a class="kl-brand" href="${html(e.url)}" aria-label="${html(e.name)}" style="--tile: ${e.paint.tile}; --tile-ink: ${e.paint.ink}">` +
    `<span class="${box.join(' ')}" aria-hidden="true">${mark(e, n)}</span>` +
    `<span class="kl-brand-text"><span class="kl-brand-name">${html(e.name)}</span><span class="kl-brand-sub">${html(e.site)}</span></span></a>`
  );
}

function buttons(entries, first) {
  return ['<div class="kl-brands">', ...entries.map((e, i) => button(e, first + i)), '</div>'];
}

const yes = (b) => (b ? 'Yes' : 'No');
const md = (s) => s.replace(/([*_|])/g, '\\$1');

const SIGN_IN = {
  apiKey: 'API key',
  apiUser: 'API user',
  customerId: 'customer ID',
  email: 'email',
};

function signIn(d) {
  if (d.kind === 'apiKey') return 'API key';
  const user = SIGN_IN[d.userAs] ?? 'username';
  const pass = SIGN_IN[d.passAs] ?? 'password';
  return `${user[0].toUpperCase()}${user.slice(1)} and ${pass}`;
}

/** page is the manual's hoster page. */
export function page(list) {
  const lines = [
    '# Supported hosters and debrid services',
    '',
    '<!-- Written by scripts/hosterlist/gen.mjs from scripts/hosterlist/clients.json. Run it instead of editing this page. -->',
    '',
    `KnightLoader downloads from these ${list.hosters.length} hosters with clients of its own and unlocks links through these ${list.debrid.length} debrid services. A link to any other hoster goes to a debrid service that carries it, or to the headless JDownloader.`,
    '',
    '## Hosters',
    '',
    ...buttons(list.hosters, 0),
    '',
    '**Your login** says whether KnightLoader signs in to the hoster with the account you store for it. Where it does not, its own client downloads without an account.',
    '**Captchas** says whether the hoster can ask for a captcha that KnightLoader then hands to you or to your captcha service.',
    '',
    '| Hoster | Domains | Your login | Captchas |',
    '| --- | --- | --- | --- |',
    ...list.hosters.map((h) => `| ${md(h.name)} | ${h.domains.map((d) => `\`${d}\``).join(', ')} | ${yes(h.login)} | ${yes(h.captcha)} |`),
    '',
    '## Debrid services',
    '',
    ...buttons(list.debrid, list.hosters.length),
    '',
    'A debrid service unlocks links of many hosters with one account. Store its key or login under **Accounts**.',
    '',
    '| Service | Website | Signs in with |',
    '| --- | --- | --- |',
    ...list.debrid.map((d) => `| ${md(d.name)} | [${d.site}](${d.url}) | ${signIn(d)} |`),
    '',
  ];
  return lines.join('\n');
}

// GitHub's text colours, for a logo that rests in the text's colour.
const README_TEXT = { light: '#1f2328', dark: '#f0f6fc' };

// A mark's colours stand behind CSS variables, var(--mark-ink, light-dark(a, b)),
// which an SVG shown as a picture does not resolve.
function resolveColours(svg, theme) {
  return svg
    .replace(/var\(--[\w-]+,\s*(light-dark\([^()]*\)|[^()]*)\)/g, '$1')
    .replace(/light-dark\(\s*([^,()]+?)\s*,\s*([^()]+?)\s*\)/g, (_, l, d) => (theme === 'light' ? l : d));
}

const slope = (s) =>
  `<feComponentTransfer><feFuncR type="linear" slope="${s}"/><feFuncG type="linear" slope="${s}"/><feFuncB type="linear" slope="${s}"/></feComponentTransfer>`;

// The filter that rests a bundled logo on a theme as the program does.
function restFilter(rest, theme) {
  if (rest === 'ink') return `<feFlood flood-color="${README_TEXT[theme]}"/><feComposite in2="SourceAlpha" operator="in"/>`;
  if (rest === 'lift' && theme === 'dark') return slope(1.55);
  if (rest === 'deepen' && theme === 'light') return slope(0.7);
  return '';
}

// Helvetica's advance widths in thousandths of an em, which Arial shares.
// A name's text is stretched to the width they give, so it fits its picture
// in whichever sans-serif the reader's browser has.
const WIDTHS = {
  ' ': 278, '.': 278, '-': 333, 0: 556, 1: 556, 2: 556, 3: 556, 4: 556, 5: 556, 6: 556, 7: 556, 8: 556, 9: 556,
  a: 556, b: 556, c: 500, d: 556, e: 556, f: 278, g: 556, h: 556, i: 222, j: 222, k: 500, l: 222, m: 833,
  n: 556, o: 556, p: 556, q: 556, r: 333, s: 500, t: 278, u: 556, v: 500, w: 722, x: 500, y: 500, z: 500,
  A: 667, B: 667, C: 722, D: 722, E: 667, F: 611, G: 778, H: 722, I: 278, J: 500, K: 667, L: 556, M: 833,
  N: 722, O: 778, P: 667, Q: 778, R: 722, S: 667, T: 611, U: 722, V: 667, W: 944, X: 667, Y: 667, Z: 611,
};
// A wordmark stands lower than a symbol, so its letters come out near the name's size.
const ITEM_H = 20, ITEM_W = 200, LOGO_W = 24, LOGO_H = 18, WORD_H = 14, NAME = 15, GAP = 5;
const round = (n) => +n.toFixed(2);

// logo is an entry's logo for one theme, as an SVG document of its own.
function logo(e, theme) {
  const l = e.logo;
  if (!l) {
    return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20" rx="4" fill="hsl(${monogramHue(e.name)} 60% 50%)" fill-opacity="0.22"/><text x="10" y="14.5" text-anchor="middle" font-family="Helvetica, Arial, sans-serif" font-size="12" font-weight="600" fill="${README_TEXT[theme]}">${html(e.name[0].toUpperCase())}</text></svg>`;
  }
  if (l.kind === 'svg') return resolveColours(l.svg, theme);
  const bytes = readFileSync(join(ROOT, l.path));
  if (l.path.endsWith('.svg')) return bytes.toString('utf8').replace(/\r\n/g, '\n');
  const [w, h] = [bytes.readUInt32BE(16), bytes.readUInt32BE(20)];
  const filter = restFilter(l.rest, theme);
  const defs = filter ? `<defs><filter id="rest" color-interpolation-filters="sRGB">${filter}</filter></defs>` : '';
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}">${defs}<image width="${w}" height="${h}"${filter ? ' filter="url(#rest)"' : ''} href="data:image/png;base64,${bytes.toString('base64')}"/></svg>`;
}

// item is one entry of the README's list as a single picture: its logo and,
// unless the logo writes the name out, the name beside it. As one picture the
// two stay on one line, and as every picture is equally wide the entries of a
// paragraph stand in columns.
function item(e, theme) {
  const svg = logo(e, theme).replace(/^[\s\S]*?(?=<svg\b)/, '');
  const open = svg.match(/<svg\b[^>]*>/)[0];
  const [, , vw, vh] = open.match(/viewBox="([^"]+)"/)[1].trim().split(/[\s,]+/).map(Number);
  // A symbol sits in a box of its own, so the names of a column line up.
  const lh = e.logo?.wordmark ? WORD_H : LOGO_H;
  const lw = e.logo?.wordmark ? round((lh * vw) / vh) : LOGO_W;
  const box = `x="0" y="${(ITEM_H - lh) / 2}" width="${lw}" height="${lh}" preserveAspectRatio="xMidYMid meet"`;
  const inner = svg.replace(open, open.replace(/\s(?:x|y|width|height|preserveAspectRatio|xmlns(?::\w+)?)="[^"]*"/g, '').replace('<svg', `<svg ${box}`));
  let name = '';
  if (!e.logo?.wordmark) {
    const room = ITEM_W - lw - GAP - 12;
    const tw = Math.min(room, round(([...e.name].reduce((sum, c) => sum + (WIDTHS[c] ?? 556), 0) * NAME) / 1000));
    name = `<text x="${round(lw + GAP)}" y="15" textLength="${tw}" lengthAdjust="spacingAndGlyphs" font-family="-apple-system, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif" font-size="${NAME}" fill="${README_TEXT[theme]}">${html(e.name)}</text>`;
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${ITEM_W}" height="${ITEM_H}" viewBox="0 0 ${ITEM_W} ${ITEM_H}">${inner}${name}</svg>\n`;
}

/** readmeIcons is every picture the README's list shows, in a light and a dark one. */
export function readmeIcons(list) {
  const files = [];
  for (const e of [...list.hosters, ...list.debrid]) {
    e.icon = `${OUT.icons}/${e.id}.svg`;
    e.iconDark = `${OUT.icons}/${e.id}-dark.svg`;
    files.push({ rel: e.icon, content: item(e, 'light') }, { rel: e.iconDark, content: item(e, 'dark') });
  }
  return files;
}

/** readmeList is the README's list of both, each entry a small picture of its logo and name, between its markers. */
export function readmeList(list) {
  readmeIcons(list);
  const pic = (e) =>
    `<picture><source media="(prefers-color-scheme: dark)" srcset="${e.iconDark}"><img src="${e.icon}" height="${ITEM_H}" alt="${html(e.name)}"></picture>`;
  const names = (entries) => entries.map(pic).join('');
  return [README_START, '**Hosters**', '', names(list.hosters), '', '**Debrid services**', '', names(list.debrid), README_END].join('\n');
}

/** readmeBlock is the list as README.md has it, or null without its markers. */
export function readmeBlock(readme) {
  const start = readme.indexOf(README_START);
  const end = readme.indexOf(README_END);
  return start < 0 || end < start ? null : readme.slice(start, end + README_END.length);
}
