// The Click'n'Load protocol on the phone, as internal/cnl speaks it on the
// instance: one request per connection, read whole, and the answer to it.
// Kept free of the socket so check-cnl.mjs runs it.
import { cbc } from '@noble/ciphers/aes.js';
import { base64Decode, bytesToUtf8, utf8ToBytes } from '../api/base64';

export interface CnlRequest {
  method: string;
  path: string;
  query: string;
  body: string;
}

/** The links a page handed over, waiting for a tap to go to an instance. */
export interface CnlSubmission {
  links: string[];
  package: string;
  passwords: string[];
}

export interface CnlAnswer {
  /** The whole HTTP answer, head and body. */
  reply: string;
  submission?: CnlSubmission;
}

const MAX_HEAD = 16 << 10;
// A list of a few thousand links, encrypted and base64'd, fits easily.
const MAX_BODY = 1 << 20;

const REASON: Record<number, string> = {
  200: 'OK',
  204: 'No Content',
  400: 'Bad Request',
  404: 'Not Found',
  405: 'Method Not Allowed',
  413: 'Content Too Large',
  501: 'Not Implemented',
};

/**
 * cnlRequestOf reads a request from the text received so far: null while its
 * head or body is still on the way, a status to refuse it with when it can
 * never be read.
 */
export function cnlRequestOf(text: string): CnlRequest | number | null {
  const end = text.indexOf('\r\n\r\n');
  if (end < 0) return text.length > MAX_HEAD ? 400 : null;
  const [line, ...headers] = text.slice(0, end).split('\r\n');
  const m = /^([A-Z]+) (\S+) HTTP\/1\.[01]$/.exec(line);
  if (!m) return 400;
  let length = 0;
  for (const h of headers) {
    const at = h.indexOf(':');
    if (at > 0 && h.slice(0, at).trim().toLowerCase() === 'content-length') length = Number(h.slice(at + 1).trim()) || 0;
  }
  if (length > MAX_BODY) return 413;
  const body = text.slice(end + 4);
  if (body.length < length) return null;
  const q = m[2].indexOf('?');
  return {
    method: m[1],
    path: q < 0 ? m[2] : m[2].slice(0, q),
    query: q < 0 ? '' : m[2].slice(q + 1),
    body: body.slice(0, length),
  };
}

// Click'n'Load exists so any page can hand links to a downloader on the same
// device, so every answer lets any origin read it, with whatever headers its
// button adds (hide.cx sends an X-Referer). The private network header is what
// Chrome wants before a public page may reach 127.0.0.1.
function reply(status: number, body = '', type = 'text/plain'): string {
  const head = [
    `HTTP/1.1 ${status} ${REASON[status]}`,
    'Access-Control-Allow-Origin: *',
    'Access-Control-Allow-Methods: POST, GET, OPTIONS',
    'Access-Control-Allow-Headers: *',
  ];
  if (status === 204) head.push('Access-Control-Allow-Private-Network: true', 'Access-Control-Max-Age: 86400');
  else head.push(`Content-Type: ${type}`, `Content-Length: ${utf8Length(body)}`);
  head.push('Connection: close');
  return head.join('\r\n') + '\r\n\r\n' + body;
}

function utf8Length(s: string): number {
  return utf8ToBytes(s).length;
}

const GREETING = new Set(['/', '/flash', '/flash/', '/flash/addcnl', '/alive']);

const CROSSDOMAIN =
  '<?xml version="1.0"?>\n' +
  '<!DOCTYPE cross-domain-policy SYSTEM "http://www.macromedia.com/xml/dtds/cross-domain-policy.dtd">\n' +
  '<cross-domain-policy>\n<allow-access-from domain="*" />\n</cross-domain-policy>\n';

/**
 * answerCnl answers one request, or refuses one cnlRequestOf could not read.
 * Submissions come by POST only: a GET is a request any image or frame on any
 * page can fire.
 */
export function answerCnl(req: CnlRequest | number): CnlAnswer {
  if (typeof req === 'number') return { reply: reply(req) };
  if (req.method === 'OPTIONS') return { reply: reply(204) };
  const submits = req.path === '/flash/add' || req.path === '/flash/addcrypted2' || req.path === '/flash/addcrypted';
  if (submits && req.method !== 'POST') return { reply: reply(405) };
  if (!submits && req.method !== 'GET') return { reply: reply(405) };

  if (GREETING.has(req.path)) return { reply: reply(200, 'JDownloader\r\n') };
  switch (req.path) {
    case '/jdcheck.js':
      return { reply: reply(200, "jdownloader=true;\nvar version='90000';\n", 'text/javascript') };
    case '/flashgot':
    case '/favicon.ico':
      return { reply: reply(200) };
    case '/crossdomain.xml':
      return { reply: reply(200, CROSSDOMAIN, 'text/xml') };
    case '/flash/addcrypted':
      // The first version carries a DLC, which the phone cannot open.
      return { reply: reply(501, 'addcrypted (v1) is not available here; the site must use addcrypted2') };
  }
  if (!submits) return { reply: reply(404) };

  const fields = formOf(req.query, req.body);
  const links =
    req.path === '/flash/add'
      ? linksIn(fields.urls ?? '')
      : cnlLinks(fields.jk ?? '', (fields.crypted ?? '').trim().replace(/ /g, '+'));
  if (links.length === 0) return { reply: reply(400, 'no links') };
  return {
    reply: reply(200, 'success\r\n'),
    submission: { links, package: packageOf(fields), passwords: passwordsOf(fields) },
  };
}

// The query and the body together, as Go's ParseForm reads a POST: the body
// wins where both name a field.
function formOf(query: string, body: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const part of `${query}&${body}`.split('&')) {
    if (!part) continue;
    const at = part.indexOf('=');
    const key = decode(at < 0 ? part : part.slice(0, at));
    out[key] = decode(at < 0 ? '' : part.slice(at + 1));
  }
  return out;
}

function decode(s: string): string {
  const spaced = s.replace(/\+/g, ' ');
  try {
    return decodeURIComponent(spaced);
  } catch {
    return spaced;
  }
}

function packageOf(fields: Record<string, string>): string {
  for (const k of ['package', 'source']) {
    const v = (fields[k] ?? '').trim();
    if (v) return v;
  }
  return "Click'n'Load";
}

// One password per line, in "passwords" or the older "password". A password
// may hold a space, so only line breaks separate.
function passwordsOf(fields: Record<string, string>): string[] {
  const raw = (fields.passwords ?? '').trim() ? fields.passwords : (fields.password ?? '');
  return raw
    .split(/[\r\n]+/)
    .map((p) => p.trim())
    .filter(Boolean);
}

const SCHEME = /https?:\/\/|ftps?:\/\/|sftp:\/\/|webdavs?:\/\//i;

// A link starts at its scheme, so a site that sends its IV as the first block
// does not cost the first link. Magnets stay out: any page may post here, and
// a torrent would go on to share what it fetched.
function linksIn(text: string): string[] {
  const out: string[] = [];
  for (const word of text.split(/[\x00-\x20\x7f\s]+/)) {
    const at = word.search(SCHEME);
    if (at < 0) continue;
    const link = word.slice(at);
    if (/^[a-z]+:\/\/[^/\s?#]+/i.test(link)) out.push(link);
  }
  return out;
}

/**
 * cnlLinks opens an addcrypted2 payload: AES-128-CBC with the key as the IV,
 * the key in hex inside jk. jk is a line of JavaScript from an arbitrary page,
 * so the key is read out of it and the code never runs. No links means it did
 * not open.
 */
export function cnlLinks(jk: string, crypted: string): string[] {
  const hex = /["']([0-9a-fA-F]{32})["']/.exec(jk)?.[1] ?? (/^[0-9a-fA-F]{32}$/.test(jk.trim()) ? jk.trim() : '');
  if (!hex) return [];
  const key = new Uint8Array(16);
  for (let i = 0; i < 16; i++) key[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  const sealed = Uint8Array.from(base64Decode(crypted));
  if (sealed.length === 0 || sealed.length % 16 !== 0) return [];
  const plain = cbc(key, key, { disablePadding: true }).decrypt(sealed);
  // Split byte by byte first and decode each link on its own, so a stray
  // lead byte in front of a link cannot swallow its first letters.
  return linksIn(latin1(unpad(plain))).map((l) => bytesToUtf8(Array.from(l, (ch) => ch.charCodeAt(0))));
}

// Zero and PKCS#7 padding both occur in the wild.
function unpad(b: Uint8Array): Uint8Array {
  let end = b.length;
  while (end > 0 && b[end - 1] === 0) end--;
  const pad = end > 0 ? b[end - 1] : 0;
  if (pad > 0 && pad <= 16 && end >= pad && b.subarray(end - pad, end).every((x) => x === pad)) end -= pad;
  return b.subarray(0, end);
}

function latin1(b: Uint8Array): string {
  let s = '';
  for (const x of b) s += String.fromCharCode(x);
  return s;
}
