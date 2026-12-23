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
let calls: { path: string; init?: RequestInit }[];

const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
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
          <BackupButtons onShutdown={() => {}} />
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
  it('downloads without asking for a password', async () => {
    await open();
    await press(en['settings.system.backupButton']);

    expect(dialog()).toBeNull();
    const sent = calls.find((c) => c.path === '/api/system/backup')!;
    expect(sent.init?.method).toBe('POST');
    expect(JSON.parse(String(sent.init?.body))).toEqual({});
  });

  it('asks for the password of a locked backup', async () => {
    await open();
    await pick('age-encryption.org/v1\n-> scrypt', 'knightloader-backup-20261001-030000-locked.age');

    expect(passwordFields()).toHaveLength(1);
    await type(passwordFields()[0], 'one-password');
    await press(en['settings.system.confirmProceed']);
    await press('Really overwrite?');
    const sent = calls.filter((c) => c.path === '/api/system/restore').pop()!;
    expect((sent.init?.body as FormData).get('backupPassword')).toBe('one-password');
    expect(host.textContent).toContain(en['settings.system.restoreStaged']);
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
