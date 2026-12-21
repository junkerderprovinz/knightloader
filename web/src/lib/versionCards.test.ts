import { describe, expect, it } from 'vitest';
import {
  autoSwitch,
  checkButton,
  componentRows,
  designRow,
  numberLink,
  timeAgo,
  updateAction,
  updateLine,
  whatsNewLabel,
  type ComponentRow,
  type ComponentsCardText,
  type VersionCardText,
} from './versionCards';

const T = {
  whatsNew: "What's new",
  count: (n: number) => String(n),
  current: 'Up to date',
  checked: () => 'Last checked now',
  checking: 'Checking …',
  unchecked: 'Not checked yet',
  anyStore: 'Updates come through the store you got the app from.',
  direct: 'New versions come as a download on the release page.',
  available: (v: string) => `Update to ${v} available`,
  failed: 'Check failed',
  downloading: (p: number) => `Downloading … ${p}%`,
  ready: (v: string) => `${v} is ready`,
  update: 'Update now',
  restart: (v: string) => `Restart for ${v}`,
  guide: 'How to update',
  store: (s: string) => `Updates come through ${s}.`,
  auto: 'Update automatically',
  autoHint: 'Once a day {app} looks for a new version.',
} as unknown as VersionCardText;

describe('the Version card logic', () => {
  it('offers the one action only once a new version is there, following the route', () => {
    expect(updateAction('install', { kind: 'current' }, T)).toBeNull();
    expect(updateAction('install', { kind: 'available', version: '2.0.0' }, T)?.label).toBe('Update now');
    expect(updateAction('guide', { kind: 'available', version: '2.0.0' }, T)?.label).toBe('How to update');
    expect(updateAction('store', { kind: 'available', version: '2.0.0' }, T)).toBeNull();
    expect(updateAction('install', { kind: 'ready', version: '2.0.0' }, T)?.label).toBe('Restart for 2.0.0');
    expect(updateAction('guide', { kind: 'ready', version: '2.0.0' }, T)).toBeNull();
  });

  it('drops the check once there is nothing left to look for', () => {
    expect(checkButton('install', { kind: 'unchecked' })).toEqual({ busy: false });
    expect(checkButton('guide', { kind: 'checking' })).toEqual({ busy: true });
    expect(checkButton('install', { kind: 'available', version: '2.0.0' })).toBeNull();
    expect(checkButton('store', { kind: 'current' })).toBeNull();
  });

  it('keeps one switch for updates, refused with its reason where the app cannot replace itself', () => {
    expect(autoSwitch('install', T)).toEqual({ label: 'Update automatically', hint: 'Once a day {app} looks for a new version.' });
    expect(autoSwitch('guide', T)).toBeNull();
    expect(autoSwitch('guide', T, 'A container cannot replace itself.')).toEqual({
      label: 'Update automatically',
      hint: 'Once a day {app} looks for a new version.',
      refused: 'A container cannot replace itself.',
    });
  });

  it('says it has not looked yet until a check found something', () => {
    expect(updateLine({ kind: 'unchecked' }, T).line).toBe('Not checked yet');
    expect(updateLine({ kind: 'current' }, T)).toEqual({ line: 'Not checked yet', tone: 'neutral' });
    expect(updateLine({ kind: 'failed', reason: 'offline' }, T)).toEqual({ line: 'Check failed', tone: 'fail', note: 'offline' });
  });

  it('names the store an app came from, any store, or the release page', () => {
    expect(updateLine({ kind: 'store', store: 'F-Droid' }, T).line).toBe('Updates come through F-Droid.');
    expect(updateLine({ kind: 'store' }, T).line).toBe('Updates come through the store you got the app from.');
    expect(updateLine({ kind: 'direct' }, T).line).toBe('New versions come as a download on the release page.');
  });

  it('counts the unseen changes after the word', () => {
    expect(whatsNewLabel(T, 0)).toBe("What's new");
    expect(whatsNewLabel(T, 3)).toBe("What's new · 3");
  });

  it('says a time before now in the language', () => {
    const now = new Date('2026-11-21T12:00:00Z');
    expect(timeAgo(new Date('2026-11-21T11:57:00Z'), 'en', now)).toBe('3 minutes ago');
    expect(timeAgo(new Date('2026-11-21T11:59:50Z'), 'de', now)).toBe('jetzt');
  });

  it('gives the time of day, or the date before today, where the engine has no RelativeTimeFormat', () => {
    const intl = Intl as unknown as Record<string, unknown>;
    const relative = intl.RelativeTimeFormat;
    delete intl.RelativeTimeFormat;
    try {
      const now = new Date(2026, 10, 22, 14, 30);
      expect(timeAgo(new Date(2026, 10, 22, 14, 5), 'en', now)).toMatch(/^2:05\sPM$/);
      expect(timeAgo(new Date(2026, 10, 21, 9, 0), 'en', now)).toBe('Nov 21');
    } finally {
      intl.RelativeTimeFormat = relative;
    }
  });
});

describe('the Components card logic', () => {
  it('sorts parts first, then the programs by name, the installer and the design language', () => {
    const rows = componentRows([
      { name: 'PommelPorter', version: '1.2.5', kind: 'installer' },
      { name: 'yt-dlp', version: '1' },
      { name: 'GlimStone', version: '4.8.2', kind: 'design' },
      { name: 'Deno', version: '2' },
    ]);
    expect(rows.map((r) => r.name)).toEqual(['Deno', 'yt-dlp', 'PommelPorter', 'GlimStone']);
  });

  it('ends with ParleyPort and then GlimStone, the two the family shares', () => {
    const rows = componentRows([
      { name: 'GlimStone', version: '5.0.8', kind: 'design' },
      { name: 'ParleyPort', version: '1.5.0' },
      { name: 'PommelPorter', version: '1.2.5', kind: 'installer' },
      { name: 'age', version: '1.4.0' },
    ]);
    expect(rows.map((r) => r.name)).toEqual(['age', 'PommelPorter', 'ParleyPort', 'GlimStone']);
  });

  it('leads a release to the newest one and a stamp nowhere', () => {
    expect(numberLink({ version: 'v2.9.4', repoUrl: 'https://x/y' })).toEqual({ shown: '2.9.4', released: true, href: 'https://x/y/releases/latest' });
    expect(numberLink({ version: 'dev', repoUrl: 'https://x/y' })).toEqual({ shown: 'dev', released: false });
    expect(numberLink({ version: '7.1', releasePage: 'https://ffmpeg.org/download.html' }).href).toBe('https://ffmpeg.org/download.html');
  });
});

describe("GlimStone's row", () => {
  it('says what GlimStone is and names no licence', () => {
    const row = designRow({ design: 'The design system the screens are built from.' } as ComponentsCardText);
    expect(row.hint).toBe('The design system the screens are built from.');
    expect(Object.keys(row)).not.toContain('license');
  });
});

describe('the hints of the components card', () => {
  const hints = (rows: ComponentRow[]) => componentRows(rows).map((r) => r.hint);

  it('end as a sentence, with the full stop of their script', () => {
    expect(hints([{ name: 'age', version: '1.4.0', hint: 'Encrypts the backups' }])).toEqual(['Encrypts the backups.']);
    expect(hints([{ name: 'rclone', version: '1.75.2', hint: 'Talks to cloud storage.' }])).toEqual(['Talks to cloud storage.']);
    expect(hints([{ name: 'Relay', version: '0.5.15', hint: 'Used for your own relay?' }])).toEqual(['Used for your own relay?']);
    expect(hints([{ name: 'GlimStone', version: '5.0.4', kind: 'design', hint: 'デザインシステム' }])).toEqual(['デザインシステム。']);
    expect(hints([{ name: 'GlimStone', version: '5.0.4', kind: 'design', hint: 'डिज़ाइन सिस्टम' }])).toEqual(['डिज़ाइन सिस्टम।']);
    expect(hints([{ name: 'GlimStone', version: '5.0.4', kind: 'design', hint: 'ระบบการออกแบบ' }])).toEqual(['ระบบการออกแบบ']);
    expect(hints([{ name: 'Engine', version: '3.9.2' }])).toEqual([undefined]);
  });
});
