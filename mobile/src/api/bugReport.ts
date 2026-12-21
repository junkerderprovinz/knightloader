// The phone's bug report: the instance's own ZIP with the phone's facts added
// as phone.txt, or phone.txt alone with the reason the instance's part is
// missing. It needs no zip library: a ZIP can take more files by moving its
// central directory behind them, and the files added are stored, not packed.
//
// It imports nothing but sha256.ts at run time, so check-bug-report.mjs runs
// it in node.

import { utf8 } from './sha256';

const PHONE_FILE = 'phone.txt';

/** The name offered in the "save as" window, the instance's own scheme for its ZIP. */
export function reportName(now: Date): string {
  const stamp = now.toISOString().replace(/[-:]/g, '').replace(/\.\d+/, '');
  return `knightloader-diagnostics-${stamp}.zip`;
}

/**
 * reportZip asks instance for its ZIP and adds phone into it. Without an
 * instance, or when it refuses or answers with no ZIP, the report holds
 * phone alone and one line under it that says why.
 */
export async function reportZip(
  phone: string,
  instance: (() => Promise<Uint8Array>) | null,
  now: Date,
): Promise<Uint8Array> {
  let why = 'no instance is connected';
  if (instance) {
    const got = await instance().then(
      (zip) => ({ zip }),
      (e: unknown) => ({ refused: e }),
    );
    if ('zip' in got) {
      const whole = addFiles(got.zip, [{ name: PHONE_FILE, bytes: utf8(phone) }], now);
      if (whole) return whole;
      why = 'the instance answered with something that is no ZIP';
    } else {
      why = refusalReason(got.refused);
    }
  }
  return storedZip([{ name: PHONE_FILE, bytes: utf8(`${phone}\ninstance: not included, ${why}`) }], now);
}

/** Why the instance's part is missing, as the line in phone.txt says it. */
function refusalReason(e: unknown): string {
  const { status, code, message } = (e ?? {}) as { status?: number; code?: string; message?: string };
  // The instance hands the bundle to its own sign-in only, never to a phone
  // of its group (internal/api/diagnostics_bundle_test.go).
  if (code === 'ownLoginNeeded') return 'the instance gives its bug report to its own web interface only';
  if (status === 401) return 'the instance asked for a sign-in';
  return message || String(e);
}

interface ZipFile {
  name: string;
  bytes: Uint8Array;
}

/** storedZip is a ZIP of files, stored as they are. */
function storedZip(files: ZipFile[], now: Date): Uint8Array {
  const none = new Uint8Array(0);
  return join(files, none, none, 0, now);
}

/**
 * addFiles is zip with files added behind its own, which stay byte for byte
 * as they were, or null when zip is no ZIP it can read. A ZIP64 archive is
 * one of those: the instance writes one only past 4 GiB or 65535 files.
 */
function addFiles(zip: Uint8Array, files: ZipFile[], now: Date): Uint8Array | null {
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  // The end record sits last, behind a comment of up to 65535 bytes.
  let end = -1;
  for (let at = zip.length - 22; at >= Math.max(0, zip.length - 22 - 0xffff); at--) {
    if (view.getUint32(at, true) === END_SIG) {
      end = at;
      break;
    }
  }
  if (end < 0) return null;
  const count = view.getUint16(end + 10, true);
  const size = view.getUint32(end + 12, true);
  const offset = view.getUint32(end + 16, true);
  if (count === 0xffff || offset === 0xffffffff || offset + size > end) return null;
  if (count > 0 && view.getUint32(offset, true) !== CENTRAL_SIG) return null;
  const head = zip.subarray(0, offset);
  const central = zip.subarray(offset, offset + size);
  return join(files, head, central, count, now);
}

const LOCAL_SIG = 0x04034b50;
const CENTRAL_SIG = 0x02014b50;
const END_SIG = 0x06054b50;
// Version 2.0, the first that knows folders and the stored method, and bit 11
// for names in UTF-8.
const VERSION = 20;
const UTF8_NAMES = 0x0800;

function join(files: ZipFile[], head: Uint8Array, central: Uint8Array, count: number, now: Date): Uint8Array {
  const date = ((now.getFullYear() - 1980) << 9) | ((now.getMonth() + 1) << 5) | now.getDate();
  const time = (now.getHours() << 11) | (now.getMinutes() << 5) | (now.getSeconds() >> 1);
  const named = files.map((f) => ({ ...f, name: utf8(f.name), crc: crc32(f.bytes) }));
  const localSize = named.reduce((n, f) => n + 30 + f.name.length + f.bytes.length, 0);
  const centralSize = named.reduce((n, f) => n + 46 + f.name.length, 0);
  const out = new Uint8Array(head.length + localSize + central.length + centralSize + 22);
  const view = new DataView(out.buffer);
  out.set(head, 0);
  let at = head.length;
  const offsets: number[] = [];
  for (const f of named) {
    offsets.push(at);
    view.setUint32(at, LOCAL_SIG, true);
    view.setUint16(at + 4, VERSION, true);
    view.setUint16(at + 6, UTF8_NAMES, true);
    view.setUint16(at + 8, 0, true);
    view.setUint16(at + 10, time, true);
    view.setUint16(at + 12, date, true);
    view.setUint32(at + 14, f.crc, true);
    view.setUint32(at + 18, f.bytes.length, true);
    view.setUint32(at + 22, f.bytes.length, true);
    view.setUint16(at + 26, f.name.length, true);
    view.setUint16(at + 28, 0, true);
    out.set(f.name, at + 30);
    out.set(f.bytes, at + 30 + f.name.length);
    at += 30 + f.name.length + f.bytes.length;
  }
  const centralAt = at;
  out.set(central, at);
  at += central.length;
  named.forEach((f, i) => {
    view.setUint32(at, CENTRAL_SIG, true);
    view.setUint16(at + 4, VERSION, true);
    view.setUint16(at + 6, VERSION, true);
    view.setUint16(at + 8, UTF8_NAMES, true);
    view.setUint16(at + 10, 0, true);
    view.setUint16(at + 12, time, true);
    view.setUint16(at + 14, date, true);
    view.setUint32(at + 16, f.crc, true);
    view.setUint32(at + 20, f.bytes.length, true);
    view.setUint32(at + 24, f.bytes.length, true);
    view.setUint16(at + 28, f.name.length, true);
    // Extra field, comment, disk and attributes stay zero.
    view.setUint32(at + 42, offsets[i], true);
    out.set(f.name, at + 46);
    at += 46 + f.name.length;
  });
  view.setUint32(at, END_SIG, true);
  view.setUint16(at + 8, count + named.length, true);
  view.setUint16(at + 10, count + named.length, true);
  view.setUint32(at + 12, at - centralAt, true);
  view.setUint32(at + 16, centralAt, true);
  return out;
}

let table: Uint32Array | null = null;

/** crc32 is the checksum a ZIP keeps for each file. */
export function crc32(bytes: Uint8Array): number {
  if (!table) {
    table = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
      table[n] = c >>> 0;
    }
  }
  let crc = 0xffffffff;
  for (const b of bytes) crc = table[(crc ^ b) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}
