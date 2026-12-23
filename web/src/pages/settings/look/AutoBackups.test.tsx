// @vitest-environment jsdom
import { componentText } from '@glimstone/core/componentTexts';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { AutoBackupState, Settings } from '../../../lib/api';
import { fmtBytes } from '../../../lib/format';
import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { SettingsProvider, type SettingsDraft } from '../context';
import { AutoBackupsCard } from './AutoBackups';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock('../../../lib/toast', () => ({ useToast: () => ({ toast: () => {} }) }));

let root: Root;
let host: HTMLDivElement;
let state: AutoBackupState;
let failing: boolean;
let calls: { path: string; init?: RequestInit }[];
let patch: ReturnType<typeof vi.fn>;

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

const file = (name: string, createdAt: string) => ({ name, bytes: 2048, createdAt });

beforeEach(() => {
  calls = [];
  failing = false;
  state = {
    dir: '/data/backups',
    defaultDir: '/data/backups',
    files: [file('knightloader-auto-20261001-030000-locked.age', '2026-10-01T03:00:00Z')],
    running: false,
    nextRunAt: null,
    last: null,
    locked: false,
  };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      calls.push({ path, init });
      if (path === '/api/system/backups' && failing) return Promise.resolve(new Response('down', { status: 500 }));
      if (path === '/api/system/backup') {
        return Promise.resolve(
          new Response('archive', { headers: { 'Content-Disposition': 'attachment; filename="knightloader-backup-locked.age"' } }),
        );
      }
      return Promise.resolve(json(state));
    }),
  );
  URL.createObjectURL = () => 'blob:backup';
  URL.revokeObjectURL = () => {};
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function open(cfg: Partial<Settings>, saved: Partial<Settings> = cfg) {
  patch = vi.fn();
  const draft = {
    cfg,
    saved,
    patch,
    dirty: false,
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <I18nProvider>
        <SettingsProvider draft={draft} features={features}>
          <AutoBackupsCard hue={0} onShutdown={() => {}} />
        </SettingsProvider>
      </I18nProvider>,
    ),
  );
}

const card = () => host.querySelector<HTMLElement>('[data-glim="AutoBackupCard"]');
const tile = (label: string) =>
  [...host.querySelectorAll<HTMLElement>('.glim-backup-tile')].find((el) => el.querySelector('.glim-backup-tile-label')!.textContent === label);
const field = (label: string) => host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
const button = (label: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === label);
const band = () => host.querySelector<HTMLElement>('.glim-backup-guard')!;
const copies = () => [...host.querySelectorAll<HTMLAnchorElement>('a[download]')];

async function type(input: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

describe('the backup card', () => {
  it("is GlimStone's card, which keeps the status, the kept backups, the password band and the buttons while the switch is off", async () => {
    await open({ backupAuto: false, backupKeep: 7 });
    expect(card()).not.toBeNull();
    expect(host.querySelector('.glim-backup-state')!.textContent).toBe(en['settings.backupCard.off']);
    expect(host.querySelector('.glim-backup-kept')!.textContent).toBe('1 of 7 kept');
    expect(host.querySelectorAll('.glim-backup-slot[data-slot="kept"]')).toHaveLength(1);
    expect(host.querySelector('.glim-backup-tile')).toBeNull();
    expect(band().textContent).toContain(en['settings.backupCard.open']);
    expect(button(en['settings.system.backupButton'])).toBeDefined();
    expect(button(en['settings.system.restoreButton'])).toBeDefined();
  });

  it('asks for the days, the time, the count and the folder in tiles named in its short words', async () => {
    await open({ backupAuto: true, backupIntervalDays: 3, backupAt: '22:30', backupKeep: 5, backupDir: '' });
    expect(tile(componentText('en').autoBackupCard.everyDaysShort)).toBeDefined();
    expect(field(en['settings.autoBackup.interval'])!.value).toBe('3');
    const at = tile(en['settings.backupCard.at'])!.querySelectorAll('[role="spinbutton"]');
    expect([...at].map((seg) => seg.textContent)).toEqual(['22', '30']);
    expect(tile(en['settings.backupCard.keep'])).toBeDefined();
    expect(field(en['settings.autoBackup.keep'])!.value).toBe('5');
    expect(host.querySelector('.glim-backup-folder-label')!.textContent).toBe(en['settings.backupCard.folder']);
    expect(host.querySelector<HTMLInputElement>('.glim-backup-folder input')!.placeholder).toBe('/data/backups');
  });

  it('puts the download and upload buttons last, under the password band', async () => {
    await open({ backupAuto: true });
    const download = button(en['settings.system.backupButton'])!;
    expect(band().compareDocumentPosition(download) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(download.closest('.glim-backup-more')).not.toBeNull();
  });

  it('says when the next backup is due from the newest copy and the time set', async () => {
    const newest = new Date();
    newest.setHours(1, 0, 0, 0);
    state = { ...state, files: [file('knightloader-auto-x.age', newest.toISOString())] };
    await open({ backupAuto: true, backupIntervalDays: 1, backupAt: '21:15' });
    expect(host.querySelector('.glim-backup-line')!.textContent).toMatch(/^Last backup .* · next tomorrow at 21:15$/);
  });

  it("names the next backup only in the card's status line", async () => {
    state = { ...state, nextRunAt: '2026-10-02T03:00:00Z' };
    await open({ backupAuto: true });
    expect(host.textContent!.match(/next/gi) ?? []).toHaveLength(1);
  });

  it('says a backup is being written while one runs', async () => {
    state = { ...state, running: true };
    await open({ backupAuto: true });
    expect(host.textContent).toContain(en['settings.autoBackup.running']);
  });

  it('offers each kept backup for download, newest first', async () => {
    state = {
      ...state,
      files: [
        file('knightloader-auto-20261003-030000-locked.age', '2026-10-03T03:00:00Z'),
        file('knightloader-auto-20261002-030000-locked.age', '2026-10-02T03:00:00Z'),
      ],
    };
    await open({ backupAuto: true, backupKeep: 7 });
    expect(copies().map((a) => a.getAttribute('href'))).toEqual([
      '/api/system/backups/knightloader-auto-20261003-030000-locked.age',
      '/api/system/backups/knightloader-auto-20261002-030000-locked.age',
    ]);
    expect(copies()[0].closest('li')!.textContent).toContain(fmtBytes(2048));
  });

  it('has no password of its own and names the page where the one is set', async () => {
    await open({ backupAuto: true, backupCredentials: true });
    expect(band().querySelector('input[type="password"]')).toBeNull();
    expect(band().textContent).toContain(en['settings.backupCard.open']);
    expect(band().textContent).toContain(`${en['settings.title']} > ${en['settings.nav.access']}`);
    const carry = band().querySelector<HTMLElement>('[role="switch"]')!;
    expect(carry.getAttribute('aria-checked')).toBe('false');
    await act(async () => carry.click());
    expect(patch).not.toHaveBeenCalled();
  });

  it('stores the sign-ins switch and says the sign-ins stay out', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true, backupCredentials: false });
    const carry = band().querySelector<HTMLElement>('[role="switch"]')!;
    expect(carry.getAttribute('aria-checked')).toBe('false');
    expect(band().textContent).toContain(en['settings.backupCard.leftOut']);
    expect(band().querySelector('.glim-backup-carry')!.textContent).toContain(en['settings.backupCard.credentials']);
    await act(async () => carry.click());
    expect(patch).toHaveBeenLastCalledWith({ backupCredentials: true });
  });

  it('says the sign-ins go in while the switch is on and a password is set', async () => {
    state = { ...state, locked: true };
    await open({ backupAuto: true, backupCredentials: true });
    expect(band().querySelector('[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    expect(band().textContent).toContain(en['settings.backupCard.carried']);
  });

  it('says when a backup went without the stored passwords', async () => {
    state = { ...state, locked: true, last: { at: '2026-10-02T03:00:00Z', file: 'x', secretsLeftOut: 'it does not open' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('it does not open');
  });

  it('stores the switch and the days in the settings draft', async () => {
    await open({ backupAuto: true, backupIntervalDays: 1, backupKeep: 7, backupDir: '' });
    await type(field(en['settings.autoBackup.interval'])!, '4');
    expect(patch).toHaveBeenLastCalledWith({ backupIntervalDays: 4 });
    await act(async () => host.querySelector<HTMLElement>('[role="switch"]')!.click());
    expect(patch).toHaveBeenLastCalledWith({ backupAuto: false });
  });

  it('puts why the last run wrote nothing under the status', async () => {
    state = { ...state, last: { at: '2026-10-02T03:00:00Z', error: 'disk full' } };
    await open({ backupAuto: true });
    expect(host.querySelector('.glim-backup-said')!.textContent).toContain('disk full');
  });

  it('downloads right away, with a password or without one', async () => {
    await open({ backupAuto: true });
    await act(async () => button(en['settings.system.backupButton'])!.click());
    expect(calls.find((c) => c.path === '/api/system/backup')!.init?.method).toBe('POST');
    expect(host.ownerDocument.querySelector('[role="dialog"]')).toBeNull();
  });

  it('keeps the download and upload buttons when the schedule cannot be read', async () => {
    failing = true;
    await open({ backupAuto: true });
    expect(host.textContent).toContain(en['settings.autoBackup.loadFailed']);
    expect(button(en['settings.system.backupButton'])).toBeDefined();
    expect(button(en['settings.system.restoreButton'])).toBeDefined();
  });
});
