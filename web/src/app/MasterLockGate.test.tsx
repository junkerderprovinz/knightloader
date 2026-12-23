// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError, refusal } from '../lib/api';
import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { MasterLockGate } from './MasterLockGate';

const shell = vi.hoisted(() => ({ desktop: true }));
vi.mock('../lib/desktop', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/desktop')>()),
  isDesktop: () => shell.desktop,
  onMasterLock: () => () => {},
}));

const master = vi.hoisted(() => ({
  locked: true,
  unlock: vi.fn<(password: string) => Promise<void>>(),
}));
vi.mock('../lib/masterPassword', () => ({
  fetchMasterStatus: () =>
    Promise.resolve({ available: true, set: true, locked: master.locked, lockAfterMinutes: 15, restart: false, minPassword: 8 }),
  noteActivity: () => Promise.resolve(),
  unlock: (password: string) => master.unlock(password),
}));

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  shell.desktop = true;
  master.locked = true;
  master.unlock.mockReset();
});

async function draw() {
  await act(async () => {
    root.render(
      <I18nProvider>
        <MasterLockGate>
          <p>the app</p>
        </MasterLockGate>
      </I18nProvider>,
    );
  });
}

describe('MasterLockGate', () => {
  it('shows a browser tab the app at once', async () => {
    shell.desktop = false;
    await draw();
    expect(host.textContent).toContain('the app');
  });

  it('shows an unlocked desktop the app', async () => {
    master.locked = false;
    await draw();
    expect(host.textContent).toContain('the app');
  });

  it('keeps a locked desktop behind the unlock screen', async () => {
    await draw();
    expect(host.textContent).not.toContain('the app');
    expect(host.textContent).toContain(en['unlock.title']);
  });

  it('locks once a refused call finds the window locked', async () => {
    master.locked = false;
    await draw();
    master.locked = true;
    await act(async () => void (await refusal(new Response('', { status: 423 }))));
    expect(host.textContent).not.toContain('the app');
  });

  it('stays open when the refusal was not about the window', async () => {
    master.locked = false;
    await draw();
    await act(async () => void (await refusal(new Response('', { status: 423 }))));
    expect(host.textContent).toContain('the app');
  });

  it('says so when the password is wrong', async () => {
    master.unlock.mockRejectedValue(new ApiError('wrong', 'masterWrong', undefined, 403));
    await draw();
    const input = host.querySelector<HTMLInputElement>('#kl-master-password')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(input, 'not it at all');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => {
      host.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    });
    expect(master.unlock).toHaveBeenCalledWith('not it at all');
    expect(host.textContent).toContain(en['signin.errors.wrongPassword']);
    expect(host.textContent).not.toContain('the app');
  });
});
