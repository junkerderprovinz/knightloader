// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Access } from './Access';
import { en } from '../../lib/locales/en';
import { SettingsProvider, type SettingsDraft } from './context';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// jsdom has no ResizeObserver, which GlimStone's selectors measure with.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

let root: Root;
let host: HTMLDivElement;

/** What the kit says about this browser: an open instance without a password. */
const ME = { role: 'admin', via: 'open', owner: true, password: false, twoFactor: false, recoveryLeft: 0, fresh: true, askPassword: true };

const KEY = { sealed: false, readable: true, codes: 0, ownPassword: false, password: false };

let me: object;
let key: object;
let services: object[];
let calls: { path: string; init?: RequestInit }[];
/** What the server says to a request for new codes. */
let codes: () => Response;

function serve(access: object) {
  const answers: Record<string, () => object> = {
    '/api/system/access': () => access,
    '/api/key': () => key,
    '/api/masterpassword': () => ({ set: true, locked: false, lockAfterMinutes: 15 }),
    '/api/signin/v1/me': () => me,
    '/api/signin/v1/options': () => ({ open: true, owner: true, minPassword: 12, signedIn: false, passkeys: false, services: [] }),
    '/api/signin/v1/settings': () => ({ askPassword: true, signIn: true }),
    '/api/signin/v1/methods/oidc': () => ({ services }),
    '/api/signin/v1/roles': () => ({ roles: ['admin'], serviceRole: 'admin' }),
  };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const path = new URL(String(input), location.href).pathname;
      calls.push({ path, init });
      if (path === '/api/key/codes') return Promise.resolve(codes());
      const body = answers[path]?.() ?? [];
      return Promise.resolve(new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } }));
    }),
  );
}

beforeEach(() => {
  me = ME;
  key = KEY;
  services = [];
  calls = [];
  codes = () => Response.json({ codes: ['one-code', 'two-code'] });
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
});

describe('Access', () => {
  async function render(access: object, trustedProxies: string[] = []) {
    serve(access);
    const features = { features: { modules: [], pages: [] }, toggle: async () => {} };
    const draft = {
      cfg: { trustedProxies },
      patch: () => {},
      fieldError: () => undefined,
      showRefusalsAt: () => () => {},
    } as unknown as SettingsDraft;
    await act(async () =>
      root.render(
        <MemoryRouter>
          <SettingsProvider draft={draft} features={features}>
            <Access />
          </SettingsProvider>
        </MemoryRouter>,
      ),
    );
  }

  it('shows the sign-in tile from the kit', async () => {
    await render({ behindProxy: false });
    expect(cards()[0]).toBe('signIn');
    expect(host.querySelector('[data-signin-card="signIn"] .glim-empty-art')).not.toBeNull();
    expect(rows()).toEqual([]);
  });

  const cards = () => [...host.querySelectorAll<HTMLElement>('[data-signin-card]')].map((c) => c.dataset.signinCard);
  const rows = () => [...host.querySelectorAll<HTMLElement>('[data-signin-row]')].map((r) => r.dataset.signinRow);
  const footButtons = () => [...host.querySelectorAll('[data-signin-card="signIn"] .glim-signin-tile-foot button')].map((b) => b.textContent);
  const encryption = () => host.querySelector<HTMLElement>('[data-signin-card="encryption"]')!;
  const press = (label: string) =>
    act(async () => [...document.querySelectorAll('button')].find((b) => b.textContent === label)!.click());

  it('says that nothing is encrypted without a password and offers no switch for the sign-in', async () => {
    await render({ behindProxy: false });
    expect(encryption().textContent).toContain('Not encrypted');
    expect(rows()).not.toContain('signIn');
  });

  it('puts the encryption right under the sign-in card, before the lists', async () => {
    me = { ...ME, via: 'password', password: true };
    key = { ...KEY, sealed: true, readable: false, codes: 5, password: true };
    await render({ behindProxy: false });
    expect(cards().slice(0, 3)).toEqual(['signIn', 'encryption', 'sessions']);
    expect(rows()).toContain('password');
    expect(footButtons()).toContain(en['signin.tile.passkeys.add']);
    expect(cards()).not.toContain('accounts');
    expect(encryption().textContent).toContain('Everything is encrypted');
  });

  it('leaves the sign-in services out while none is set up', async () => {
    me = { ...ME, via: 'password', password: true };
    await render({ behindProxy: false });
    expect(cards()).toContain('tokens');
    expect(cards()).not.toContain('services');
  });

  it('shows a sign-in service that is set up, so it can be turned off or removed', async () => {
    me = { ...ME, via: 'password', password: true };
    services = [{ id: 's1', provider: 'pocketid', name: 'Pocket ID', issuer: 'https://id.example', on: true, tested: true, role: 'admin' }];
    await render({ behindProxy: false });
    expect(host.querySelector('[data-signin-card="services"]')?.textContent).toContain('Pocket ID');
  });

  it('keeps the password beside the switch and the encryption while the sign-in is off', async () => {
    me = { ...ME, via: 'noSignIn', password: true };
    key = { ...KEY, sealed: true, readable: false, codes: 5, password: true };
    await render({ behindProxy: false });
    expect(cards()).toEqual(['signIn', 'encryption']);
    expect(rows()).toEqual(['password', 'signIn']);
    expect(host.querySelector('[data-connection="edit-password"]')).not.toBeNull();
  });

  const typePassword = async (value: string) => {
    const input = encryption().querySelector<HTMLInputElement>('input')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
  };
  const sentForCodes = () => calls.filter((c) => c.path === '/api/key/codes').map((c) => JSON.parse(String(c.init?.body)));

  describe('with the sign-in off', () => {
    beforeEach(async () => {
      me = { ...ME, via: 'noSignIn', password: true };
      key = { ...KEY, sealed: true, readable: false, password: true };
      await render({ behindProxy: false });
      await press('Create codes');
    });

    it('makes new recovery codes for the current password', async () => {
      expect(sentForCodes()).toEqual([]);
      await typePassword('correct horse');
      await press('Create codes');
      expect(sentForCodes()).toEqual([{ password: 'correct horse' }]);
      expect(document.body.textContent).toContain('two-code');
    });

    it.each([
      [403, 'passwordWrong', "The current password isn't right"],
      [429, 'throttled', 'Too many tries. Wait a minute, then try again.'],
    ])('says at the field why a password did not do (%i)', async (status, code, sentence) => {
      codes = () => Response.json({ error: 'refused', code }, { status });
      await typePassword('wrong');
      await press('Create codes');
      expect(encryption().textContent).toContain(sentence);
      expect(document.body.textContent).not.toContain('two-code');
    });
  });

  it('shows new recovery codes once', async () => {
    me = { ...ME, via: 'password', password: true };
    key = { ...KEY, sealed: true, readable: false, password: true };
    await render({ behindProxy: false });
    await press('Create codes');
    expect(document.body.textContent).toContain('two-code');
    await press("I've saved them");
    expect(document.body.textContent).not.toContain('two-code');
    expect(encryption().textContent).toContain('Unused: 2');
  });

  it('gives the desktop app a password of its own in place of the sign-in', async () => {
    key = { ...KEY, ownPassword: true };
    await render({ behindProxy: false });
    expect(cards()).toEqual(['password', 'encryption']);
    expect(host.textContent).not.toContain('Lock now');
  });

  it('locks the desktop window by its password', async () => {
    key = { ...KEY, ownPassword: true, sealed: true, readable: false, password: true };
    await render({ behindProxy: false });
    await press('Lock now');
    expect(calls.some((c) => c.path === '/api/masterpassword/lock' && c.init?.method === 'POST')).toBe(true);
  });

  it('leaves the trusted proxies out while no request comes through a proxy', async () => {
    await render({ behindProxy: false });
    expect(host.textContent).not.toContain('Trusted proxies');
  });

  it('offers the trusted proxies once requests come through a proxy', async () => {
    await render({ behindProxy: true });
    expect(host.textContent).toContain('Trusted proxies');
  });

  it('keeps the trusted proxies in view while the list has entries', async () => {
    await render({ behindProxy: false }, ['10.0.0.2']);
    expect(host.textContent).toContain('Trusted proxies');
  });
});
