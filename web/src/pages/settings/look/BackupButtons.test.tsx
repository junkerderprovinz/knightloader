// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { SettingsProvider, type SettingsDraft } from '../context';
import { BackupButtons } from './BackupButtons';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock('../../../lib/toast', () => ({ useToast: () => ({ toast: () => {} }) }));

let root: Root;
let host: HTMLDivElement;
let passwordSet: boolean;
let calls: { path: string; init?: RequestInit }[];

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  passwordSet = false;
  calls = [];
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:backup', revokeObjectURL: () => {} }));
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input);
      calls.push({ path, init });
      if (path === '/api/system/backup')
        return Promise.resolve(
          new Response('archive', {
            headers: { 'Content-Disposition': 'attachment; filename="knightloader-backup-20261001-030000-locked.age"' },
          }),
        );
      if (path === '/api/system/restore/check') return Promise.resolve(json({ paired: false, login: 'kept', withoutSecrets: true, reEnter: ['accounts', 'router'] }));
      if (path === '/api/signin/v1/options')
        return Promise.resolve(json({ open: !passwordSet, owner: true, minPassword: 12, signedIn: passwordSet, passkeys: false, services: [] }));
      return Promise.resolve(
        json({
          dir: '/data/backups',
          defaultDir: '/data/backups',
          files: [{ name: 'knightloader-auto-20261001-030000.zip', bytes: 2048, createdAt: '2026-10-01T03:00:00Z' }],
          running: false,
          nextRunAt: null,
          last: null,
        }),
      );
    }),
  );
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

async function open() {
  const draft = {
    cfg: { backupAuto: false },
    saved: { backupAuto: false },
    patch: () => {},
    dirty: false,
    fieldError: () => undefined,
    showRefusalsAt: () => () => {},
  } as unknown as SettingsDraft;
  const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
  await act(async () =>
    root.render(
      <I18nProvider>
        <SettingsProvider draft={draft} features={features}>
          <BackupButtons locked={false} onShutdown={() => {}} />
        </SettingsProvider>
      </I18nProvider>,
    ),
  );
}

const button = (label: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === label);
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
const passwordFields = () => [...dialog()!.querySelectorAll<HTMLInputElement>('input[type="password"]')];

async function type(input: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

async function press(label: string) {
  const b = [...document.querySelectorAll('button')].find((b) => b.textContent === label || b.getAttribute('aria-label') === label);
  await act(async () => b!.click());
}

async function pick(content: string, name: string) {
  const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
  const file = new File([content], name);
  Object.defineProperty(input, 'files', { value: [file], configurable: true });
  await act(async () => input.dispatchEvent(new Event('change', { bubbles: true })));
  await act(async () => {});
}

describe('backup and transfer', () => {
  it('downloads every backup without a password and says kindly what a password would add', async () => {
    await open();

    expect(button(en['settings.system.backupButton'])!.disabled).toBe(false);
    expect(host.textContent).toContain(en['settings.transfer.noPasswordNote'].split('{path}')[0]);
  });

  it('leaves the note out once a password is set', async () => {
    passwordSet = true;
    await open();

    expect(button(en['settings.system.backupButton'])!.disabled).toBe(false);
    expect(host.textContent).not.toContain(en['settings.transfer.noPasswordNote'].split('{path}')[0]);
  });

  it('asks for a password before a download without a backup password and says what it changes', async () => {
    await open();
    await press(en['settings.system.backupButton']);

    expect(dialog()).not.toBeNull();
    expect(dialog()!.textContent).toContain(en['settings.system.backupPasswordHint']);
    expect(passwordFields()).toHaveLength(2);
    expect(calls.some((c) => c.path === '/api/system/backup')).toBe(false);
  });

  it('refuses two passwords that differ', async () => {
    await open();
    await press(en['settings.system.backupButton']);
    const [first, again] = passwordFields();
    await type(first, 'one-password');
    await type(again, 'another-one');
    await press(en['settings.system.backupDownload']);

    expect(dialog()!.textContent).toContain(en['settings.system.backupPasswordMismatch']);
    expect(calls.some((c) => c.path === '/api/system/backup')).toBe(false);
  });

  it('sends the password in the body, never in the address', async () => {
    await open();
    await press(en['settings.system.backupButton']);
    const [first, again] = passwordFields();
    await type(first, 'one-password');
    await type(again, 'one-password');
    await press(en['settings.system.backupDownload']);

    const sent = calls.find((c) => c.path.startsWith('/api/system/backup'))!;
    expect(sent.path).toBe('/api/system/backup');
    expect(sent.init?.method).toBe('POST');
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: 'one-password' });
    expect(dialog()).toBeNull();
  });

  it('downloads without the stored passwords when no password is given', async () => {
    await open();
    await press(en['settings.system.backupButton']);
    await press(en['settings.system.backupDownload']);

    const sent = calls.find((c) => c.path === '/api/system/backup')!;
    expect(JSON.parse(String(sent.init?.body))).toEqual({ password: '' });
  });

  it('asks for the password of a locked backup', async () => {
    await open();
    await pick('age-encryption.org/v1\n-> scrypt', 'knightloader-backup-20261001-030000-locked.age');

    expect(dialog()!.textContent).toContain(en['settings.system.restorePasswordLabel']);
    await type(passwordFields()[0], 'one-password');
    await press(en['settings.system.confirmProceed']);
    await press('Really overwrite?');
    const sent = calls.filter((c) => c.path === '/api/system/restore').pop()!;
    expect((sent.init?.body as FormData).get('backupPassword')).toBe('one-password');
  });

  it('says what a backup without passwords leaves to enter again', async () => {
    await open();
    await pick('PK', 'knightloader-backup-20261001-030000-without-passwords.zip');

    expect(dialog()!.textContent).toContain(en['settings.system.restoreWithoutSecrets']);
    expect(dialog()!.textContent).toContain(en['settings.system.secretsAccounts']);
    expect(dialog()!.textContent).toContain(en['settings.system.secretsRouter']);
    expect(dialog()!.querySelector('input[type="password"]')).toBeNull();
  });
});
