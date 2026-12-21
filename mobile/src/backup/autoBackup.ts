// The plan behind the automatic settings backup. Pure, so the checks run it
// as it ships; autoRun.ts does the reading and writing.

export interface AutoPrefs {
  on: boolean;
  /** Days between two looks. */
  days: number;
  /** The hour of a look, "HH:MM" by the phone's clock. */
  at: string;
  /** How many copies stay in the folder. */
  keep: number;
  /** The folder's grant from Android's picker. */
  folder: string | null;
  /** Whether the keys go into a copy, locked with the backup password. */
  keys: boolean;
  /** When the switch went on, which the first look counts from. */
  since: number | null;
  /** The last look on plan, whether it made a copy or found nothing new. */
  checked: number | null;
  /** The newest copy. */
  made: number | null;
  /** The digest of what the newest copy holds, to skip one that would hold the same. */
  digest: string | null;
  /** How many copies the folder held after the last write or pick. */
  stored: number;
  failedAt: number | null;
  failed: string | null;
}

export const AUTO_DEFAULTS: AutoPrefs = {
  on: false,
  days: 1,
  at: '03:00',
  keep: 7,
  folder: null,
  keys: true,
  since: null,
  checked: null,
  made: null,
  digest: null,
  stored: 0,
  failedAt: null,
  failed: null,
};

/** The most days between looks, and the most copies kept. */
export const AUTO_MAX = 365;

const HOUR = 3_600_000;

/**
 * nextRun is when the next look is due, or null while there is none to make.
 * A look comes at the chosen hour, `days` after the last one; the first comes
 * at the first such hour after the switch went on. After a failure it waits
 * an hour, so a folder that went away is not asked for on every pass.
 */
export function nextRun(p: AutoPrefs): number | null {
  if (!p.on || !p.folder) return null;
  const [h, m] = p.at.split(':').map(Number);
  let due: number;
  if (p.checked !== null) {
    const d = new Date(p.checked);
    d.setHours(h, m, 0, 0);
    d.setDate(d.getDate() + p.days);
    due = d.getTime();
  } else if (p.since !== null) {
    const d = new Date(p.since);
    d.setHours(h, m, 0, 0);
    if (d.getTime() < p.since) d.setDate(d.getDate() + 1);
    due = d.getTime();
  } else {
    return null;
  }
  return p.failedAt !== null ? Math.max(due, p.failedAt + HOUR) : due;
}

const two = (n: number) => String(n).padStart(2, '0');

const COPY = /^knightloader-settings-\d{4}-\d{2}-\d{2}-\d{6}\.json$/;

/** copyName is the file name of a copy made at `when`, which sorts by time. */
export function copyName(when: Date): string {
  const day = `${when.getFullYear()}-${two(when.getMonth() + 1)}-${two(when.getDate())}`;
  return `knightloader-settings-${day}-${two(when.getHours())}${two(when.getMinutes())}${two(when.getSeconds())}.json`;
}

/** pruned is the copies among `names` past the newest `keep`. Any other file
 *  in the folder, a hand-made export included, stays. */
export function pruned(names: string[], keep: number): string[] {
  return names
    .filter((n) => COPY.test(n))
    .sort()
    .reverse()
    .slice(keep);
}

/** copiesIn counts the copies among `names`, leaving every other file out. */
export function copiesIn(names: string[]): number {
  return names.filter((n) => COPY.test(n)).length;
}

export type Slot = 'kept' | 'next' | 'free';

/** The longest the bar of copies grows before it fills in proportion instead. */
const MAX_SLOTS = 30;

/**
 * slots is the bar of copies kept, a pill each: filled for those there and
 * dashed for the next while the switch is on, as GlimStone's backupSlots.
 */
export function slots(stored: number, keep: number, on: boolean): Slot[] {
  const there = Math.min(stored, keep);
  const length = Math.min(keep, MAX_SLOTS);
  const filled = keep > MAX_SLOTS ? Math.round((there / keep) * length) : there;
  return Array.from({ length }, (_, i) => (i < filled ? 'kept' : i === filled && on ? 'next' : 'free'));
}

/** folderLabel reads a folder grant as the path a files app shows. */
export function folderLabel(uri: string): string {
  const doc = decodeURIComponent(uri.slice(uri.lastIndexOf('/tree/') + 6));
  const [volume, path] = [doc.slice(0, doc.indexOf(':')), doc.slice(doc.indexOf(':') + 1)];
  if (volume === 'primary') return path || '/';
  return path ? `${volume}/${path}` : volume;
}

/** countOf reads a days or keep field as it is typed: the number to save,
 *  null for text that may stand but saves nothing, such as empty or 0, or
 *  'refused' for text the field must not take. */
export function countOf(text: string): number | 'refused' | null {
  if (!/^\d*$/.test(text)) return 'refused';
  const n = Number(text);
  if (n > AUTO_MAX) return 'refused';
  return n >= 1 ? n : null;
}
