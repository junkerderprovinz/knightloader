// The HTTP a window's web view speaks to the phone on 127.0.0.1
// (windowServer.ts), and the frame the instance answers each request with.
// One request per connection, as the player's loopback has it. Kept free of
// imports so check-remote-window.mjs runs it.

/** One request of the window's page, below the window's path. */
export interface WindowRequest {
  method: string;
  /** The path below the window's own, with its leading slash and its query. */
  target: string;
  header: Record<string, string[]>;
  body: number[];
}

/** The status and headers the instance answered a request of the window with. */
export interface WindowHead {
  status: number;
  header: Record<string, string[]>;
}

// A page's request head fits in a few kilobytes, and what it sends with a
// change is a form or a list, well inside what one call of the group carries.
export const MAX_HEAD = 32 << 10;
export const MAX_BODY = 8 << 20;

/**
 * requestOf reads one request from raw, the bytes so far as latin1 text, for
 * a window served under base, such as "/remote/<id>/<key>/". It is null while
 * the request has not all arrived, and a number is the status to refuse it
 * with.
 */
export function requestOf(raw: string, base: string): WindowRequest | number | null {
  const end = raw.indexOf('\r\n\r\n');
  if (end < 0) return raw.length > MAX_HEAD ? 431 : null;
  const [line, ...lines] = raw.slice(0, end).split('\r\n');
  const parts = line.split(' ');
  if (parts.length !== 3 || !parts[2].startsWith('HTTP/')) return 400;
  const [method, path] = parts;
  if (!path.startsWith(base)) return 404;
  const header: Record<string, string[]> = {};
  for (const l of lines) {
    const colon = l.indexOf(':');
    if (colon <= 0) return 400;
    const name = canonical(l.slice(0, colon).trim());
    (header[name] ??= []).push(l.slice(colon + 1).trim());
  }
  // Chromium sends a length with every body a page can make.
  if (header['Transfer-Encoding']) return 411;
  const length = Number(header['Content-Length']?.[0] ?? '0');
  if (!Number.isInteger(length) || length < 0) return 400;
  if (length > MAX_BODY) return 413;
  const rest = raw.slice(end + 4);
  if (rest.length < length) return null;
  const body = new Array<number>(length);
  for (let i = 0; i < length; i++) body[i] = rest.charCodeAt(i) & 0xff;
  return { method, target: '/' + path.slice(base.length), header, body };
}

function canonical(name: string): string {
  return name
    .toLowerCase()
    .split('-')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join('-');
}

/**
 * unframe reads the instance's answer to a request of the window: the head's
 * length in four bytes, the head as JSON and then the body as it is. It is
 * null for anything that does not read.
 */
export function unframe(bytes: Uint8Array): { head: WindowHead; body: Uint8Array } | null {
  if (bytes.length < 4) return null;
  const n = ((bytes[0] << 24) | (bytes[1] << 16) | (bytes[2] << 8) | bytes[3]) >>> 0;
  if (n > bytes.length - 4) return null;
  let text = '';
  for (let i = 4; i < 4 + n; i++) text += String.fromCharCode(bytes[i]);
  let head: unknown;
  try {
    // Byte for byte, so a header value goes on to the web view as the bytes
    // it came in.
    head = JSON.parse(text);
  } catch {
    return null;
  }
  const h = head as Partial<WindowHead> | null;
  if (!h || typeof h.status !== 'number') return null;
  return { head: { status: h.status, header: h.header ?? {} }, body: bytes.subarray(4 + n) };
}

const REASONS: Record<number, string> = {
  200: 'OK',
  204: 'No Content',
  206: 'Partial Content',
  301: 'Moved Permanently',
  302: 'Found',
  303: 'See Other',
  304: 'Not Modified',
  307: 'Temporary Redirect',
  308: 'Permanent Redirect',
  400: 'Bad Request',
  403: 'Forbidden',
  404: 'Not Found',
  410: 'Gone',
  411: 'Length Required',
  413: 'Content Too Large',
  431: 'Request Header Fields Too Large',
  502: 'Bad Gateway',
};

// The loopback says how long the body is and that the connection ends, so a
// head of the instance's that says otherwise stays out.
const OWN = new Set(['Content-Length', 'Transfer-Encoding', 'Connection', 'Keep-Alive']);

/** answerHead is the head of an answer to the web view, for a body of length bytes. */
export function answerHead(head: WindowHead, length: number): string {
  let out = `HTTP/1.1 ${head.status} ${REASONS[head.status] ?? 'Status'}\r\n`;
  for (const [name, values] of Object.entries(head.header)) {
    if (OWN.has(name) || /[\r\n]/.test(name)) continue;
    for (const v of values) if (!/[\r\n]/.test(v)) out += `${name}: ${v}\r\n`;
  }
  return out + `Content-Length: ${length}\r\nConnection: close\r\n\r\n`;
}

/** refusalAnswer is a whole answer to the web view for a request that went nowhere. */
export function refusalAnswer(status: number, code: string, message: string): string {
  const body = JSON.stringify({ code, error: message }).replace(/[^\x20-\x7e]/g, (ch) => `\\u${ch.charCodeAt(0).toString(16).padStart(4, '0')}`);
  return answerHead({ status, header: { 'Content-Type': ['application/json'] } }, body.length) + body;
}
