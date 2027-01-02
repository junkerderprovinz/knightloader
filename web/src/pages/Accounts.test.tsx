// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { ToastProvider } from '../lib/toast';
import { Accounts } from './Accounts';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
let patched: unknown[];

const reply = (body: unknown) =>
  new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

/** Nothing listens, so the settings broadcast never comes. */
class QuietSocket {
  readyState = 0;
  send() {}
  close() {}
}

/** Rows are never scrolled into view, so no hoster icon is asked for. */
class OffScreen {
  observe() {}
  disconnect() {}
}

/** The last button reading `text`, since a window's button comes after the page's. */
const button = (text: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('button')].reverse().find((b) => b.textContent === text)!;

/** The card headed `title`. */
const card = (title: string) =>
  [...host.querySelectorAll('.glim-card')].find((c) => c.querySelector('h2')?.textContent?.startsWith(title))!;

/** The list of every account there is. */
const list = () => host.querySelector<HTMLElement>('[role="group"][aria-label="Your accounts"]');

/** The tile that adds an account of the kind titled `title`. */
const addTile = (title: string) =>
  [...host.querySelectorAll<HTMLButtonElement>('.glim-choice')].find((b) => b.querySelector('.glim-choice-title')?.textContent === title);

/** The gear at the end of the list's heading. */
const gear = () => card('Your accounts').querySelector<HTMLButtonElement>('button[aria-label="Card actions"]');

/** The entry of the open menu reading `text`. */
const entry = (text: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('[role="menu"] button')].find((b) => b.textContent === text)!;

/** openSwitches opens the list of every account from the gear on the list's heading. */
async function openSwitches() {
  await act(async () => gear()!.click());
  await act(async () => entry('Enable or disable accounts').click());
}

/** The switch of one account in the open list. */
const accountSwitch = (name: string) =>
  document.querySelector<HTMLButtonElement>(`[role="dialog"] [role="switch"][aria-label="Enable ${name}"]`)!;

/** addIn presses the tile that adds an account of the kind titled `title`. */
async function addIn(title: string) {
  await act(async () => addTile(title)!.click());
}

// jsdom has no SMIL clock for the priority pictures to hold.
Object.assign(SVGSVGElement.prototype, { pauseAnimations() {}, unpauseAnimations() {}, setCurrentTime() {} });

beforeEach(() => {
  patched = [];
  // A desktop width, with a pointer.
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  vi.stubGlobal('WebSocket', QuietSocket);
  vi.stubGlobal('IntersectionObserver', OffScreen);
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/settings' && init?.method === 'PATCH') {
        const body = JSON.parse(String(init.body));
        patched.push(body);
        return reply(body);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      // The accounts, the catalogue, the hoster logins and the routing cards
      // all read as empty.
      return reply([]);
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

it('lists a stored captcha account among the accounts, and only the accounts there are', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') {
        return reply([
          { id: 'torbox', label: 'TorBox', kind: 'apiKey', group: 'debrid', whereUrl: 'https://torbox.app/settings' },
          {
            id: 'capsolver',
            label: 'CapSolver',
            kind: 'apiKey',
            group: 'captchaSolver',
            whereUrl: 'https://dashboard.capsolver.com/',
          },
        ]);
      }
      if (url === '/api/accounts') {
        return reply([
          { id: 'capsolver', service: 'capsolver', account: '', label: '', enabled: true, configured: true, fromEnv: false, ok: false, detail: '', hosts: 0, tier: 'unknown' },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const rows = [...list()!.querySelectorAll('[data-glim="ConnectionRow"]')].map((r) => r.getAttribute('aria-label'));
  expect(rows).toEqual(['CapSolver']);
  expect(host.textContent).not.toContain('No debrid accounts yet');
});

it('offers Allow free downloads as the last line of the download order', async () => {
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const toggle = host.querySelector<HTMLButtonElement>('[role="switch"][aria-label="Allow free downloads"]');
  expect(toggle).not.toBeNull();
  expect(toggle!.getAttribute('aria-checked')).toBe('true');

  const order = card('Download priority order');
  expect(order.contains(toggle)).toBe(true);
  expect([...order.querySelectorAll('button')].pop()).toBe(toggle);

  // Switching free downloads off is premium only on, the setting as stored.
  await act(async () => toggle!.click());
  expect(patched).toEqual([{ premiumOnly: true }]);
  expect(toggle!.getAttribute('aria-checked')).toBe('false');
});

it('lists a multihoster login as a hoster login', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') {
        return reply([
          { id: 'mydebrid', label: 'MyDebrid', kind: 'usernamePassword', group: 'debrid', whereUrl: 'https://mydebrid.com/login' },
        ]);
      }
      if (url === '/api/hosterauth/logins') {
        // An older server still sends the multihoster mark, which must not
        // move the row.
        return reply([{ host: 'leechall.io', label: 'LeechAll', username: 'knight', status: 'active', enabled: true, multihoster: true }]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const row = list()!.querySelector('[data-glim="ConnectionRow"][aria-label="LeechAll"]')!;
  expect(row.querySelector('.glim-connection-badges')?.textContent).toBe('Connected');
  expect(row.querySelector('[data-connection="test"]')).toBeNull();
});

it('adds a seedbox login for the server, protocol and port of a pasted link', async () => {
  const posted: unknown[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts/catalogue') {
        return reply([
          {
            id: 'remotefs',
            label: 'Seedbox (FTP, SFTP, WebDAV)',
            kind: 'usernamePassword',
            group: 'remoteServer',
            whereUrl: 'https://junkerderprovinz.github.io/knightloader/getting-links-in/',
          },
        ]);
      }
      if (url === '/api/accounts' && init?.method === 'POST') {
        posted.push(JSON.parse(String(init.body)));
        return new Response(null, { status: 204 });
      }
      if (url === '/api/accounts') {
        return reply([
          { id: 'remotefs:nas.lan', service: 'remotefs', account: 'nas.lan', label: 'nas.lan', enabled: true, configured: true, fromEnv: false, ok: false, detail: '', hosts: 0, tier: 'unknown' },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  expect(list()?.textContent).toContain('nas.lan');

  const field = (caption: string) =>
    [...document.querySelectorAll('label')].find((l) => l.textContent?.startsWith(caption))!.querySelector('input')!;
  const type = (input: HTMLInputElement, text: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
    act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
  };

  await addIn('Own server');
  type(field('Hostname'), 'ftp://Seedbox.Example.net:2121/files/');
  type(field('Username'), 'knight');
  type(field('Password'), 'hunter2');
  await act(async () => button('Save').click());

  expect(posted).toEqual([{ service: 'remotefs', account: 'ftp://seedbox.example.net:2121', username: 'knight', password: 'hunter2' }]);
});

it('saves a seedbox only under a name a host can have', async () => {
  const posted: unknown[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts/catalogue') {
        return reply([
          {
            id: 'remotefs',
            label: 'Seedbox (FTP, SFTP, WebDAV)',
            kind: 'usernamePassword',
            group: 'remoteServer',
            whereUrl: 'https://junkerderprovinz.github.io/knightloader/getting-links-in/',
          },
        ]);
      }
      if (url === '/api/accounts' && init?.method === 'POST') {
        posted.push(JSON.parse(String(init.body)));
        return new Response(null, { status: 204 });
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const field = (caption: string) =>
    [...document.querySelectorAll('label')].find((l) => l.textContent?.startsWith(caption))!.querySelector('input')!;
  const type = (input: HTMLInputElement, text: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
    act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
  };

  await addIn('Own server');
  type(field('Username'), 'knight');
  type(field('Password'), 'hunter2');
  for (const name of ['nas!box', 'nas"box', 'nas{box}', 'two words']) {
    type(field('Hostname'), name);
    expect(button('Save').disabled, name).toBe(true);
  }
  type(field('Hostname'), 'sftp://[FE80::1]:22/');
  await act(async () => button('Save').click());

  expect(posted).toEqual([{ service: 'remotefs', account: 'sftp://[fe80::1]:22', username: 'knight', password: 'hunter2' }]);
});

it('gives a seedbox the usual port of its protocol until another is entered', async () => {
  const posted: { account: string }[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/accounts' && init?.method === 'POST') {
        posted.push(JSON.parse(String(init.body)));
        return new Response(null, { status: 204 });
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const row = (caption: string) => [...document.querySelectorAll('label')].find((l) => l.textContent?.startsWith(caption))!;
  const type = (caption: string, text: string) => {
    const input = row(caption).querySelector('input')!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
    act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
  };
  const pick = async (label: string) => {
    await act(async () => row('Protocol').querySelector('button[aria-haspopup]')!.dispatchEvent(new MouseEvent('click', { bubbles: true })));
    const option = [...document.querySelectorAll<HTMLElement>('[role="menu"] button')].find((o) => o.textContent === label)!;
    await act(async () => option.click());
  };
  const port = () => row('Port').querySelector('input')!.value;

  await addIn('Own server');
  expect(port()).toBe('22');
  await pick('WebDAV (HTTPS)');
  expect(port()).toBe('443');
  type('Port', '8443');
  await pick('FTP');
  expect(port()).toBe('8443');
  type('Hostname', 'nas.lan');
  type('Username', 'knight');
  type('Password', 'hunter2');
  await act(async () => button('Save').click());
  expect(posted.map((p) => p.account)).toEqual(['ftp://nas.lan:8443']);
});

it('lists the own Usenet servers with their level and saves a switch without the stored password', async () => {
  const posted: unknown[] = [];
  const server = {
    id: 'news.example.com',
    host: 'news.example.com',
    port: 563,
    tls: true,
    connections: 8,
    level: 1,
    retentionDays: 0,
    optional: false,
    enabled: true,
    username: 'reader',
    hasPassword: true,
  };
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/usenet/servers' && init?.method === 'POST') {
        posted.push(JSON.parse(String(init.body)));
        return reply([{ ...server, enabled: false }]);
      }
      if (url === '/api/usenet/servers') return reply([server]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () =>
    root.render(
      <I18nProvider>
        <ToastProvider>
          <MemoryRouter>
            <Accounts />
          </MemoryRouter>
        </ToastProvider>
      </I18nProvider>,
    ),
  );
  const row = list()!.querySelector('[data-glim="ConnectionRow"][aria-label="news.example.com · Level 1"]')!;
  expect(row.querySelector('.glim-connection-status')?.textContent).toBe('news.example.com');
  await openSwitches();
  await act(async () => accountSwitch('news.example.com · Level 1').click());
  expect(posted).toEqual([
    expect.objectContaining({ id: 'news.example.com', enabled: false, username: 'reader', password: '********' }),
  ]);
  expect(posted[0]).not.toHaveProperty('hasPassword');
});

const page = (
  <I18nProvider>
    <ToastProvider>
      <MemoryRouter>
        <Accounts />
      </MemoryRouter>
    </ToastProvider>
  </I18nProvider>
);

const services = [
  { id: 'torbox', label: 'TorBox', kind: 'apiKey', group: 'debrid', whereUrl: 'https://torbox.app/settings' },
  { id: 'remotefs', label: 'Seedbox (FTP, SFTP, WebDAV)', kind: 'usernamePassword', group: 'remoteServer', whereUrl: '' },
  { id: 'capsolver', label: 'CapSolver', kind: 'apiKey', group: 'captchaSolver', whereUrl: 'https://dashboard.capsolver.com/' },
];

/** The catalogue answers with `catalogue` and the hoster list with `hosts`, everything else as empty. */
function stubCatalogue(catalogue: unknown[], hosts = [{ id: 'rapidgator.net', label: 'Rapidgator' }]) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') return reply(catalogue);
      if (url === '/api/hosterauth/hosts') return reply(hosts);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
}

const windowTitle = () => document.querySelector('[role="dialog"] h2')?.textContent;

it('offers a tile for every kind of account and no other way to add one', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));

  expect([...host.querySelectorAll('.glim-choice-title')].map((t) => t.textContent)).toEqual([
    'Debrid account',
    'Hoster account',
    'Usenet server',
    'Usenet indexer',
    'Own server',
    'Captcha account',
  ]);
  const loose = [...document.querySelectorAll('button')].filter((b) => /^Add /.test(b.textContent ?? ''));
  expect(loose).toEqual([]);
});

it('shows the tiles alone while there is no account, and the list under them once there is one', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));
  expect(card('Your accounts')).toBeUndefined();

  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/usenet/indexers') return reply([{ id: 'geek', name: 'NZBgeek', url: 'https://api.nzbgeek.info', enabled: true, hasKey: true }]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  act(() => root.unmount());
  root = createRoot(host);
  await act(async () => root.render(page));
  const cards = [...host.querySelectorAll<HTMLElement>('.glim-card')].slice(0, 2);
  expect(cards.map((c) => c.querySelector('h2')?.textContent)).toEqual([
    expect.stringMatching(/^Add an account/),
    expect.stringMatching(/^Your accounts/),
  ]);
  expect(cards.map((c) => c.style.getPropertyValue('--item-hue'))).toEqual([0, 1].map((n) => `var(--rb-${n})`));
  expect(list()?.querySelector('[data-glim="ConnectionRow"][aria-label="NZBgeek"]')).not.toBeNull();
});

it('lists every kind of account in one list, the debrid accounts first and the captcha solvers last', async () => {
  const stored = (service: string, account = '') => ({
    id: account ? `${service}:${account}` : service,
    service,
    account,
    label: '',
    enabled: true,
    configured: true,
    fromEnv: false,
    ok: true,
    detail: 'ok',
    hosts: 0,
  });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/accounts') return reply([stored('capsolver'), stored('remotefs', 'nas.lan'), stored('torbox')]);
      if (url === '/api/hosterauth/logins') return reply([{ host: 'rapidgator.net', label: 'Rapidgator', username: 'maria', status: 'active', enabled: true }]);
      if (url === '/api/usenet/servers') {
        return reply([{ id: 'eweka', host: 'news.eweka.nl', port: 563, tls: true, connections: 8, level: 0, enabled: true, hasPassword: true }]);
      }
      if (url === '/api/usenet/indexers') return reply([{ id: 'geek', name: 'NZBgeek', url: 'https://api.nzbgeek.info', enabled: true, hasKey: true }]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const rows = [...list()!.querySelectorAll('[data-glim="ConnectionRow"]')];
  expect(rows.map((r) => r.getAttribute('aria-label'))).toEqual(['TorBox', 'Rapidgator', 'Eweka', 'NZBgeek', 'nas.lan', 'CapSolver']);
  // Each says where it leads, unless its name says that already.
  expect(rows.map((r) => r.querySelector('.glim-connection-status')?.textContent)).toEqual([
    'torbox.app',
    undefined,
    'news.eweka.nl',
    'api.nzbgeek.info',
    undefined,
    'dashboard.capsolver.com',
  ]);
  // The badge stands in the row's head, across from the name.
  expect(rows.map((r) => r.querySelector('.glim-connection-head .glim-connection-badges')?.textContent)).toEqual([
    'Connected',
    'Connected',
    'Not checked',
    'Not checked',
    'Not checked',
    'Connected',
  ]);
});

it('names the browsers KnightLoader cannot read once, under the list', async () => {
  const site = (id: string, name: string) => ({
    id,
    name,
    host: `${id}.com`,
    loginUrl: '',
    domains: [`${id}.com`],
    state: 'signedOut',
    unreadable: ['Chrome'],
    readsBrowsers: true,
    listed: true,
  });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/sitelogins') return reply([site('patreon', 'Patreon'), site('youtube', 'YouTube')]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const yours = card('Your accounts');
  expect((yours.textContent ?? '').split('cannot read sign-ins from Chrome').length).toBe(2);
  expect(list()!.textContent).not.toContain('cannot read sign-ins');
});

it('offers no tile for an own server where the instance has no such service', async () => {
  stubCatalogue(services.filter((s) => s.group !== 'remoteServer'));
  await act(async () => root.render(page));
  expect(addTile('Own server')).toBeUndefined();
  expect(addTile('Captcha account')).toBeDefined();
});

it('opens the picker in a window of its own, with taller tiles and the same room on every side', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));
  await addIn('Debrid account');
  const window = document.querySelector('[role="dialog"]')!;
  expect(window.classList).toContain('glim-pick-window');
  expect(window.classList).toContain('kl-window');
  expect(window.className).toMatch(/\bgap-6\b/);
  expect(window.className).not.toMatch(/max-w-/);
});

it('opens the picker of its own kind from a tile, in one window', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));
  await addIn('Captcha account');
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
  expect(document.querySelector('[data-new="account-picker"]')?.textContent).toContain('CapSolver');
  expect(document.querySelector('[data-new="account-picker"]')?.textContent).not.toContain('TorBox');
  expect(document.querySelector('[role="dialog"] input[type="search"]')).toBeNull();
});

it('opens the list of services from the debrid tile, and a new account leads back to it', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));

  await addIn('Debrid account');
  expect(windowTitle()).toContain('Choose a debrid account');
  expect(document.querySelector('[role="dialog"] input[type="search"]')).toBeNull();
  // A tile without a key is the brand's name alone, under the pointer too.
  const service = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
    (b) => b.textContent === 'TorBox',
  )!;
  await act(async () => service.click());
  expect(windowTitle()).toContain('Add your TorBox account');

  // The form's row is Back and Save, as in the window it was picked in.
  const dialog = document.querySelector('[role="dialog"]')!;
  const row = [...dialog.querySelectorAll('button')].map((b) => b.textContent).filter(Boolean);
  expect(row.slice(-2)).toEqual(['Back', 'Save']);
  await act(async () => button('Back').click());
  expect(windowTitle()).toContain('Choose a debrid account');

  await act(async () => button('Cancel').click());
  await addIn('Captcha account');
  expect(windowTitle()).toContain('Choose a captcha account');
});

it('says there is nothing to add when no service or hoster is offered', async () => {
  stubCatalogue(services.filter((s) => s.group !== 'debrid'), []);
  await act(async () => root.render(page));

  await addIn('Debrid account');
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain('No services available.');
  await act(async () => button('Cancel').click());
  await addIn('Hoster account');
  expect(document.querySelector('[role="dialog"]')?.textContent).toContain('No hosters available.');
});

it('opens the window of the kinds that keep their own, each time it is asked for', async () => {
  stubCatalogue(services);
  await act(async () => root.render(page));

  await addIn('Usenet server');
  expect(windowTitle()).toContain('Choose a Usenet provider');
  await act(async () => button('Cancel').click());
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await addIn('Usenet server');
  expect(windowTitle()).toContain('Choose a Usenet provider');
  await act(async () => button('Cancel').click());

  await addIn('Hoster account');
  expect(windowTitle()).toContain('Choose a hoster account');
  expect(document.querySelector('[role="dialog"] input[type="search"]')).toBeNull();
  await act(async () => button('Cancel').click());
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await addIn('Hoster account');
  expect(windowTitle()).toContain('Choose a hoster account');
});

describe('a new Usenet server', () => {
  const field = (caption: string) =>
    [...document.querySelectorAll('[role="dialog"] label')].find((l) => l.textContent?.startsWith(caption))!.querySelector('input')!;
  const type = (input: HTMLInputElement, text: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
    act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
  };
  const tile = (name: string) =>
    [...document.querySelectorAll<HTMLButtonElement>('[data-new="account-picker"] button')].find((b) =>
      b.textContent?.startsWith(name),
    )!;
  const tls = () => document.querySelector('[role="dialog"] [role="switch"][aria-label="Encrypted connection (TLS)"]')!;

  it('starts from the tiles of well-known providers and fills in the server of the one picked', async () => {
    const posted: Record<string, unknown>[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/usenet/servers' && init?.method === 'POST') {
          posted.push(JSON.parse(String(init.body)));
          return reply([]);
        }
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    await addIn('Usenet server');
    expect(tile('Eweka').textContent).toBe('Eweka');

    await act(async () => tile('Eweka').click());
    expect(windowTitle()).toContain('Add your Eweka account');
    expect(field('Server').value).toBe('news.eweka.nl');
    expect(field('Port').value).toBe('563');
    expect(field('Connections').value).toBe('50');
    expect(tls().getAttribute('aria-checked')).toBe('true');

    type(field('Username'), 'reader');
    type(field('Password'), 'hunter2');
    await act(async () => button('Save').click());
    expect(posted).toEqual([
      expect.objectContaining({ id: '', host: 'news.eweka.nl', port: 563, tls: true, connections: 50, username: 'reader', password: 'hunter2' }),
    ]);
  });

  it('keeps an empty form for any other server', async () => {
    stubCatalogue(services);
    await act(async () => root.render(page));
    await addIn('Usenet server');
    await act(async () => tile('Other server').click());
    expect(windowTitle()).toContain('New Usenet server');
    expect(field('Server').value).toBe('');
    expect(field('Port').value).toBe('563');
  });

  it('leads back from a provider\'s form to the tiles', async () => {
    stubCatalogue(services);
    await act(async () => root.render(page));
    await addIn('Usenet server');
    await act(async () => tile('Newshosting').click());
    await act(async () => button('Back').click());
    expect(windowTitle()).toContain('Choose a Usenet provider');
    expect(tile('Newshosting')).toBeDefined();
  });
});

it('offers an account’s options as buttons on its row, Remove last', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/accounts') {
        return reply([
          { id: 'torbox', service: 'torbox', account: '', label: '', enabled: true, configured: true, fromEnv: false, ok: true, detail: 'ok', hosts: 0, tier: 'premium' },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const row = list()!.querySelector('[data-glim="ConnectionRow"][aria-label="TorBox"]')!;
  const words = [...row.querySelectorAll('.glim-connection-actions button')].map((b) => b.textContent);
  expect(words).toEqual(['Disable', 'Refresh', 'Edit', 'Remove']);

  await act(async () => row.querySelector<HTMLButtonElement>('[data-connection="edit"]')!.click());
  expect(windowTitle()).toContain('TorBox');
});

it('removes a stored account on the second press of its Remove, which asks first', async () => {
  const posted: unknown[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts' && init?.method === 'POST') {
        posted.push(JSON.parse(String(init.body)));
        return reply({});
      }
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/accounts') {
        return reply([
          { id: 'torbox', service: 'torbox', account: '', label: '', enabled: true, configured: true, fromEnv: false, ok: true, detail: 'ok', hosts: 0, tier: 'premium' },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const remove = () =>
    list()!.querySelector<HTMLButtonElement>('[data-glim="ConnectionRow"][aria-label="TorBox"] [data-connection="remove"] button')!;

  await act(async () => remove().click());
  expect(posted).toEqual([]);
  expect(remove().textContent).toBe('Really remove?');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await act(async () => remove().click());
  expect(posted).toEqual([{ service: 'torbox', account: '' }]);
});

describe('every connected service as a connection row', () => {
  const later = '2027-06-08T12:00:00Z';
  const account = (extra: Record<string, unknown>) => ({
    id: 'realdebrid',
    service: 'realdebrid',
    account: '',
    label: '',
    enabled: true,
    configured: true,
    fromEnv: false,
    ok: true,
    detail: 'ok',
    hosts: 0,
    tier: 'premium',
    traffic: { used: 30 * 1024 ** 3, limit: 100 * 1024 ** 3, unlimited: false },
    ...extra,
  });
  const catalogue = [
    { id: 'realdebrid', label: 'Real-Debrid', kind: 'apiKey', group: 'debrid', whereUrl: 'https://real-debrid.com/apitoken' },
    { id: 'premiumize', label: 'Premiumize.me', kind: 'apiKey', group: 'debrid', whereUrl: '' },
    { id: 'remotefs', label: 'Seedbox (FTP, SFTP, WebDAV)', kind: 'usernamePassword', group: 'remoteServer', whereUrl: '' },
  ];
  let answers: Record<string, unknown>;

  beforeEach(() => {
    answers = { '/api/accounts/catalogue': catalogue };
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url in answers) return reply(answers[url]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
  });

  const row = (name: string) => host.querySelector<HTMLElement>(`[data-glim="ConnectionRow"][aria-label="${name}"]`)!;
  const status = (name: string) => row(name).querySelector('.glim-connection-status')?.textContent;
  const statuses = (name: string) => [...row(name).querySelectorAll('.glim-connection-status')].map((p) => p.textContent);
  const buttons = (name: string) => [...row(name).querySelectorAll('.glim-connection-actions button')].map((b) => b.textContent);

  /** What the bubble on a row's badge says, once the keyboard reaches it. */
  async function badgeBubble(name: string): Promise<string> {
    const note = row(name).querySelector('.glim-connection-badges [role="note"]')!;
    await act(async () => note.dispatchEvent(new FocusEvent('focusin', { bubbles: true })));
    return document.querySelector('[role="tooltip"]')?.textContent ?? '';
  }

  it('says where a debrid account leads, shows its traffic as a bar and offers to renew it', async () => {
    answers['/api/accounts'] = [account({ expiry: later })];
    await act(async () => root.render(page));
    expect(status('Real-Debrid')).toBe('real-debrid.com');
    expect(row('Real-Debrid').querySelector('[role="meter"]')?.getAttribute('aria-valuenow')).toBe('30');
    expect(row('Real-Debrid').textContent).toContain('30 GB used');
    expect(row('Real-Debrid').textContent).toContain('70 GB of 100 GB left');
    expect(row('Real-Debrid').querySelector('.glim-connection-badges')?.textContent).toBe('Connected');
    expect(buttons('Real-Debrid')).toEqual(['Renew', 'Disable', 'Refresh', 'Edit', 'Remove']);
  });

  it('names each hoster whose own volume is spent under the allowance, with the time it comes back', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 9, 30, 9, 0));
    const back = new Date(2026, 9, 30, 13, 0).toISOString();
    answers['/api/accounts'] = [
      account({
        paused: [
          { volume: true, until: back },
          { volume: true, host: 'down.example', until: back },
          { host: 'off.example', until: back },
          { volume: true, host: 'over.example', until: new Date(2026, 9, 30, 8, 0).toISOString() },
          { volume: true, host: 'rapidgator.net', until: back },
        ],
      }),
    ];
    await act(async () => root.render(page));
    vi.useRealTimers();
    const lines = statuses('Real-Debrid').slice(1).map((s) => s?.replace(/\s/g, ' '));
    expect(lines).toEqual(['down.example used up until 1:00 PM', 'Rapidgator used up until 1:00 PM']);
  });

  it('puts a debrid account’s plan and how long it runs behind its badge', async () => {
    answers['/api/accounts'] = [account({ expiry: later })];
    await act(async () => root.render(page));
    expect(await badgeBubble('Real-Debrid')).toMatch(/^Premium · Runs until .*2027/);
  });

  it('puts a failed check in the badge and its reason under where the account leads', async () => {
    answers['/api/accounts'] = [account({ ok: false, detail: 'The key was refused (401)' })];
    await act(async () => root.render(page));
    expect(row('Real-Debrid').querySelector('.glim-connection-badges')?.textContent).toBe('Not working');
    expect(statuses('Real-Debrid')).toEqual(['real-debrid.com', 'The key was refused (401)']);
  });

  it('turns the Refresh button red with the reason when the account still fails', async () => {
    answers['/api/accounts'] = [account({})];
    answers['/api/accounts/realdebrid/test'] = account({ ok: false, detail: 'The key was refused (401)' });
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url.startsWith('/api/accounts/test')) return reply(answers['/api/accounts/realdebrid/test']);
        if (url in answers) return reply(answers[url]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    await act(async () => row('Real-Debrid').querySelector<HTMLButtonElement>('[data-connection="test"]')!.click());
    const test = row('Real-Debrid').querySelector<HTMLButtonElement>('[data-connection="test"]')!;
    expect(test.className).toContain('bg-statusFailWash');
    expect(row('Real-Debrid').querySelector('.glim-connection-foot > [role="status"]')?.textContent).toBe('The key was refused (401)');
  });

  it('checks a key again once it is saved, so the row opens with its plan', async () => {
    const asked: string[] = [];
    let saved = account({ ok: false, detail: '', tier: 'unknown' });
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (init?.method === 'POST') asked.push(url);
        if (url === '/api/accounts/verify') return reply({ ok: true, hosts: 3, detail: '' });
        if (url === '/api/accounts/test') return reply((saved = account({})));
        if (url === '/api/accounts' && init?.method !== 'POST') return reply([saved]);
        if (url in answers) return reply(answers[url]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    expect(row('Real-Debrid').querySelector('.glim-connection-badges')?.textContent).toBe('Not checked');
    const edit = [...row('Real-Debrid').querySelectorAll('button')].find((b) => b.textContent === 'Edit')!;
    await act(async () => edit.click());
    const key = document.querySelector<HTMLInputElement>('[role="dialog"] input[type="password"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(key, 'new-key');
      key.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => button('Save').click());
    expect(asked).toEqual(['/api/accounts/verify', '/api/accounts', '/api/accounts/test']);
    expect(row('Real-Debrid').querySelector('.glim-connection-badges')?.textContent).toBe('Connected');
  });

  it('keeps an account from the environment and says where it is set', async () => {
    answers['/api/accounts'] = [account({ id: 'premiumize', service: 'premiumize', fromEnv: true, envVar: 'KL_PREMIUMIZE' })];
    await act(async () => root.render(page));
    expect(buttons('Premiumize.me')).toEqual(['Disable', 'Refresh', 'Edit']);
    expect(row('Premiumize.me').textContent).toContain('KL_PREMIUMIZE');
  });

  it('gives a seedbox no test, since only a download tries its login', async () => {
    answers['/api/accounts'] = [account({ id: 'remotefs:nas.lan', service: 'remotefs', account: 'nas.lan', detail: '', tier: 'unknown' })];
    await act(async () => root.render(page));
    expect(buttons('nas.lan')).toEqual(['Disable', 'Edit', 'Remove']);
    expect(row('nas.lan').querySelector('.glim-connection-badges')?.textContent).toBe('Not checked');
    expect(await badgeBubble('nas.lan')).toContain('only when it downloads from it');
  });

  const seedbox = (server: object) =>
    account({ id: 'remotefs:sftp://nas.lan:2222', service: 'remotefs', account: 'sftp://nas.lan:2222', detail: '', tier: 'unknown', server });

  it('names an own server by its host and says how it is reached', async () => {
    answers['/api/accounts'] = [seedbox({ host: 'nas.lan', protocol: 'sftp', port: 2222, keyKnown: false })];
    await act(async () => root.render(page));
    expect(status('nas.lan')).toBe('SFTP · Port 2222');
    expect(buttons('nas.lan')).toEqual(['Disable', 'Edit', 'Remove']);
  });

  it('tells two logins of one own server apart in the list of switches', async () => {
    answers['/api/accounts'] = [
      seedbox({ host: 'nas.lan', protocol: 'sftp', port: 2222, keyKnown: false }),
      { ...seedbox({ host: 'nas.lan', protocol: 'webdavs', port: 443, keyKnown: false }), id: 'remotefs:webdavs://nas.lan:443' },
    ];
    await act(async () => root.render(page));
    await openSwitches();
    expect(accountSwitch('nas.lan · SFTP · Port 2222')).not.toBeNull();
    expect(accountSwitch('nas.lan · WebDAV (HTTPS) · Port 443')).not.toBeNull();
  });

  it('forgets a remembered SSH key on the second press', async () => {
    const posted: unknown[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/accounts/forget-key') {
          posted.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        }
        if (url === '/api/accounts') {
          return reply([seedbox({ host: 'nas.lan', protocol: 'sftp', port: 2222, keyKnown: posted.length === 0 })]);
        }
        if (url in answers) return reply(answers[url]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    const forget = () => row('nas.lan').querySelector<HTMLButtonElement>('[data-connection="forget-key"] button');
    expect(forget()!.textContent).toBe('Forget SSH key');
    await act(async () => forget()!.click());
    expect(posted).toEqual([]);
    expect(forget()!.textContent).toBe('Really forget?');
    await act(async () => forget()!.click());
    expect(posted).toEqual([{ account: 'sftp://nas.lan:2222' }]);
    expect(forget()).toBeNull();
  });

  it('shows a hoster login’s traffic, puts its plan behind its badge and offers no test', async () => {
    answers['/api/hosterauth/logins'] = [
      { host: 'rapidgator.net', label: 'Rapidgator', username: 'maria', status: 'active', enabled: true, tier: 'free', expiry: later, trafficLeft: 3 * 1024 ** 3, trafficMax: 10 * 1024 ** 3 },
    ];
    await act(async () => root.render(page));
    expect(row('Rapidgator').textContent).toContain('7.0 GB used');
    expect(row('Rapidgator').textContent).toContain('3.0 GB of 10 GB left');
    expect(await badgeBubble('Rapidgator')).toMatch(/^Free · Runs until /);
    expect(buttons('Rapidgator')).toEqual(['Disable', 'Edit', 'Remove']);
  });

  it('marks a disabled hoster login and offers to enable it again', async () => {
    const posted: unknown[] = [];
    answers['/api/hosterauth/logins'] = [{ host: 'nitroflare.com', label: 'Nitroflare', username: 'maria', status: 'off', enabled: false }];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/hosterauth/logins/enabled') posted.push(JSON.parse(String(init?.body)));
        if (url in answers) return reply(answers[url]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    expect(row('Nitroflare').querySelector('.glim-connection-badges')?.textContent).toBe('Disabled');
    await act(async () => row('Nitroflare').querySelector<HTMLButtonElement>('[data-connection="switch"]')!.click());
    expect(posted).toEqual([{ host: 'nitroflare.com', enabled: true }]);
  });

  it('tests a Usenet server from its row and says what the server answered', async () => {
    const server = { id: 'news.example.com', host: 'news.example.com', port: 563, tls: true, connections: 8, level: 0, retentionDays: 0, optional: false, enabled: true, username: 'reader', hasPassword: true };
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/usenet/servers/test') return reply({ ok: false, detail: '481 authentication failed' });
        if (url === '/api/usenet/servers') return reply([server]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    await act(async () => root.render(page));
    expect(row('news.example.com').querySelector('.glim-connection-badges')?.textContent).toBe('Not checked');
    expect(statuses('news.example.com')).toEqual([]);
    await act(async () => row('news.example.com').querySelector<HTMLButtonElement>('[data-connection="test"]')!.click());
    expect(statuses('news.example.com')).toEqual(['481 authentication failed']);
    expect(row('news.example.com').querySelector('.glim-connection-badges')?.textContent).toBe('Not working');
  });
});

it('offers to load the Usenet servers again when the list does not come, instead of saying there are none', async () => {
  let up = false;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/usenet/servers') {
        if (!up) return new Response('', { status: 500 });
        return reply([
          { id: 'news.example.com', host: 'news.example.com', port: 563, tls: true, connections: 8, enabled: true },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const usenet = card('Your accounts');
  expect(usenet.textContent).not.toContain('No Usenet servers yet');
  expect(usenet.textContent).toContain('Could not load this.');
  up = true;
  await act(async () => [...usenet.querySelectorAll('button')].find((b) => b.textContent === 'Try again')!.click());
  expect(list()?.textContent).toContain('news.example.com');
});

describe('enabling and disabling accounts', () => {
  const debrid = (id: string, label: string) => ({ id, label, kind: 'apiKey', group: 'debrid', whereUrl: '' });
  const key = (service: string, enabled: boolean) => ({
    id: service,
    service,
    account: '',
    label: '',
    enabled,
    configured: true,
    fromEnv: false,
    ok: true,
    detail: 'ok',
    hosts: 0,
    tier: 'premium',
  });
  let switched: unknown[];
  let refuse: string;

  beforeEach(() => {
    switched = [];
    refuse = '';
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/accounts/enabled') {
          switched.push(JSON.parse(String(init?.body)));
          return refuse ? new Response(refuse, { status: 500 }) : reply({});
        }
        if (url === '/api/accounts/catalogue') return reply([debrid('torbox', 'TorBox'), debrid('realdebrid', 'Real-Debrid')]);
        if (url === '/api/accounts') return reply([key('torbox', true), key('realdebrid', false)]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
  });

  const row = (name: string) => list()!.querySelector(`[data-glim="ConnectionRow"][aria-label="${name}"]`)!;

  it('leaves the switch out of the rows and says in its row that an account is disabled', async () => {
    await act(async () => root.render(page));
    expect(card('Your accounts').querySelector('[role="switch"]')).toBeNull();
    expect(row('Real-Debrid').textContent).toContain('Disabled');
    expect(row('TorBox').textContent).not.toContain('Disabled');
  });

  it('switches one account at a time in the list behind the gear on the list', async () => {
    await act(async () => root.render(page));
    await openSwitches();
    expect(accountSwitch('TorBox').getAttribute('aria-checked')).toBe('true');
    expect(accountSwitch('Real-Debrid').getAttribute('aria-checked')).toBe('false');
    await act(async () => accountSwitch('Real-Debrid').click());
    expect(switched).toEqual([{ service: 'realdebrid', account: '', enabled: true }]);
    expect(accountSwitch('Real-Debrid').getAttribute('aria-checked')).toBe('true');
  });

  it('enables every account at once from the gear, and leaves the ones already on alone', async () => {
    await act(async () => root.render(page));
    await act(async () => gear()!.click());
    expect(entry('Disable all').disabled).toBe(false);
    await act(async () => entry('Enable all').click());
    expect(switched).toEqual([{ service: 'realdebrid', account: '', enabled: true }]);
    expect(row('Real-Debrid').textContent).not.toContain('Disabled');
  });

  it('offers to enable all only while one is disabled', async () => {
    await act(async () => root.render(page));
    await act(async () => gear()!.click());
    await act(async () => entry('Disable all').click());
    await act(async () => gear()!.click());
    expect(entry('Disable all').disabled).toBe(true);
    expect(entry('Enable all').disabled).toBe(false);
  });

  it('disables one account from its own row', async () => {
    await act(async () => root.render(page));
    await act(async () => row('TorBox').querySelector<HTMLButtonElement>('[data-connection="switch"]')!.click());
    expect(switched).toEqual([{ service: 'torbox', account: '', enabled: false }]);
    expect(row('TorBox').textContent).toContain('Disabled');
  });

  it('says a refused switch did not work, not that something failed to load', async () => {
    refuse = 'the key comes from the environment';
    await act(async () => root.render(page));
    await act(async () => row('TorBox').querySelector<HTMLButtonElement>('[data-connection="switch"]')!.click());
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('That did not work: the key comes from the environment'),
    );
    expect(document.body.textContent).not.toContain('Could not load this');
  });
});

it('keeps every connected debrid account in the download order, and says why one does not work', async () => {
  const debrid = (id: string, label: string) => ({ id, label, kind: 'apiKey', group: 'debrid', whereUrl: '' });
  const key = (service: string, ok: boolean, detail: string) => ({
    id: service,
    service,
    account: '',
    label: '',
    enabled: true,
    configured: true,
    fromEnv: false,
    ok,
    detail,
  });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/accounts/catalogue') return reply([debrid('torbox', 'TorBox'), debrid('realdebrid', 'Real-Debrid')]);
      if (url === '/api/accounts') return reply([key('torbox', true, 'credential accepted'), key('realdebrid', false, 'bad token')]);
      // The instance has wired TorBox, not yet Real-Debrid.
      if (url === '/api/resolvers/priority') return reply([{ id: 'torbox', prio: 50 }, { id: 'direct', prio: 40 }]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const list = host.querySelector('ol[aria-label="Download priority order"]')!;
  const rows = [...list.querySelectorAll('li')];
  expect(rows.map((r) => r.getAttribute('data-ladder-id'))).toEqual(['torbox', 'direct', 'realdebrid']);
  expect(rows.map((r) => r.textContent)).toEqual(['TorBox', 'Direct download', 'Real-Debrid']);
  expect(rows[2].querySelector('[aria-label="The last check of this account failed: bad token"]')).not.toBeNull();
  expect(rows[0].querySelector('[aria-label^="The last check"]')).toBeNull();
});

it.each([
  [
    'ownActivate',
    'The hoster says the email address of this account is not activated yet. Activate it with the link in the hoster’s activation mail (check the spam folder too), then sign in again.',
  ],
  [
    'ownNewAddress',
    'The hoster saw a sign-in from a new IP address and wants it confirmed through the link it just emailed. Confirm it, then switch this login off and on again.',
  ],
])('says what a hoster login refused with %s waits for, not to check the password', async (code, words) => {
  const refused = { host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'rejected', code, enabled: true };
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/hosterauth/logins') return reply([refused]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const row = list()!.querySelector('[data-glim="ConnectionRow"][aria-label="Rapidgator"]')!;
  expect(row.querySelector('.glim-connection-status')?.textContent).toBe(words);
});

/** stubPriority answers the download order with `rows` and records what the card saves. */
function stubPriority(rows: unknown[], saved: unknown[]) {
  const debrid = { id: 'torbox', label: 'TorBox', kind: 'apiKey', group: 'debrid', whereUrl: '' };
  const torbox = { id: 'torbox', service: 'torbox', account: '', label: '', enabled: true, configured: true, fromEnv: false, ok: true, detail: '' };
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts/catalogue') return reply([debrid]);
      if (url === '/api/accounts') return reply([torbox]);
      if (url === '/api/resolvers/priority' && init?.method === 'POST') {
        saved.push(JSON.parse(String(init.body)));
        return reply(rows);
      }
      if (url === '/api/resolvers/priority') return reply(rows);
      if (url === '/api/hosterauth/logins')
        return reply([{ host: 'ddownload.com', label: 'ddownload', username: 'maria', status: 'active', enabled: true }]);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
}

it('shows a hoster in the download order only once a login for it is connected', async () => {
  stubPriority(
    [
      { id: 'mega', prio: 55 },
      { id: 'torbox', prio: 50 },
      { id: 'ddownload', prio: 42, ownHoster: true },
      { id: 'login:ddownload.com', prio: 60 },
      { id: 'pixeldrain', prio: 42, ownHoster: true },
      { id: 'direct', prio: 40 },
      { id: 'ytdlp', prio: 30 },
    ],
    [],
  );
  await act(async () => root.render(page));
  const rows = [...host.querySelectorAll('ol[aria-label="Download priority order"] li')];
  expect(rows.map((r) => r.getAttribute('data-ladder-id'))).toEqual(['mega', 'torbox', 'login:ddownload.com', 'direct', 'ytdlp']);
  expect(rows[2]!.textContent).toContain('ddownload');
  expect(rows[2]!.textContent).not.toContain('ddownload.com');
});

it('has no order to set while only the built-in backends and the free hoster clients are there', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/resolvers/priority') {
        return reply([
          { id: 'mega', prio: 55 },
          { id: 'torrent', prio: 50 },
          { id: 'filespace', prio: 42, ownHoster: true },
          { id: 'direct', prio: 40 },
          { id: 'ytdlp', prio: 30 },
        ]);
      }
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  expect(host.querySelector('ol[aria-label="Download priority order"]')).toBeNull();
  expect(host.textContent).toContain('No account is connected, so there is no order to set yet.');
  expect(card('Download priority order').querySelector('[role="switch"][aria-label="Allow free downloads"]')).not.toBeNull();
});

it('offers to load the download order again when the request for it fails', async () => {
  let up = false;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url === '/api/resolvers/priority') {
        if (!up) return new Response('', { status: 500 });
        return reply([{ id: 'torbox', prio: 50 }]);
      }
      if (url === '/api/accounts/catalogue') return reply(services);
      if (url === '/api/settings') return reply({ premiumOnly: false });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  const order = card('Download priority order');
  expect(order.textContent).not.toContain('Loading');
  expect(order.textContent).toContain('Could not load this.');
  up = true;
  await act(async () => [...order.querySelectorAll('button')].find((b) => b.textContent === 'Try again')!.click());
  expect(host.querySelector('ol[aria-label="Download priority order"]')).not.toBeNull();
});

it('keeps the place of the hoster clients it leaves out when a row is moved', async () => {
  const saved: unknown[] = [];
  stubPriority(
    [
      { id: 'torbox', prio: 1000 },
      { id: 'ddownload', prio: 999, ownHoster: true },
      { id: 'ytdlp', prio: 998 },
      { id: 'katfile', prio: 42, ownHoster: true },
      { id: 'direct', prio: 40 },
    ],
    saved,
  );
  await act(async () => root.render(page));
  const grip = host.querySelector<HTMLButtonElement>('[aria-label="Download priority order"] button[aria-label="Move TorBox"]')!;
  await act(async () => grip.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'ArrowDown' })));
  expect(saved).toEqual([{ order: ['ytdlp', 'ddownload', 'torbox', 'katfile', 'direct'] }]);
});

it('orders the connected captcha accounts beside the download backends and saves without a settings draft', async () => {
  const solver = (id: string, label: string) => ({ id, label, kind: 'apiKey', group: 'captchaSolver', whereUrl: '' });
  const key = (service: string) => ({ id: service, service, account: '', label: '', enabled: true, configured: true, fromEnv: false });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/accounts/catalogue') return reply([...services, solver('2captcha', '2Captcha')]);
      if (url === '/api/accounts') return reply([key('capsolver'), key('2captcha')]);
      if (url === '/api/settings' && init?.method === 'PATCH') {
        const body = JSON.parse(String(init.body));
        patched.push(body);
        return reply({ premiumOnly: false, captchaSolverOrder: null, ...body });
      }
      if (url === '/api/settings') return reply({ premiumOnly: false, captchaSolverOrder: null });
      if (url === '/api/features') return reply({ modules: [], pages: [] });
      return reply([]);
    }),
  );
  await act(async () => root.render(page));
  expect(host.textContent).toContain('Download priority order');
  expect(host.textContent).toContain('Captcha priority order');

  const grip = host.querySelector<HTMLButtonElement>('[aria-label="Captcha priority order"] button[aria-label="Move CapSolver"]')!;
  await act(async () => grip.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'ArrowDown' })));
  // Edits are gathered for a moment before they go out.
  await act(async () => void (await new Promise((done) => setTimeout(done, 700))));
  expect(patched).toEqual([{ captchaSolverOrder: ['2captcha', 'capsolver'] }]);
});

describe('a hoster login with two-factor sign-in', () => {
  const field = (caption: string) =>
    [...document.querySelectorAll('[role="dialog"] label')].find((l) => l.textContent?.startsWith(caption))?.querySelector('input');
  const type = (input: HTMLInputElement, text: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text);
    act(() => input.dispatchEvent(new Event('input', { bubbles: true })));
  };

  /**
   * The server answers each save with the next of `rows` and lists `stored`
   * as the logins there are.
   */
  function stubSaves(rows: unknown[], { stored = [] as unknown[] } = {}) {
    const posted: Record<string, unknown>[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/hosterauth/logins' && init?.method === 'POST') {
          posted.push(JSON.parse(String(init.body)));
          return reply(rows[posted.length - 1]);
        }
        if (url === '/api/hosterauth/logins') return reply(stored);
        if (url === '/api/hosterauth/hosts') return reply([{ id: 'rapidgator.net', label: 'Rapidgator' }]);
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
    return posted;
  }

  const asking = (code: string) => ({ host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'rejected', code, enabled: true, askCode: true });

  async function openNewLogin() {
    await act(async () => root.render(page));
    await addIn('Hoster account');
    const tile = [...document.querySelectorAll<HTMLButtonElement>('[data-new="hoster-logos"] button')].find((b) =>
      b.textContent?.startsWith('Rapidgator'),
    )!;
    await act(async () => tile.click());
    type(field('Username')!, 'john');
    type(field('Password')!, 'hunter2');
  }

  async function openStored() {
    await act(async () => root.render(page));
    const row = list()!.querySelector('[data-glim="ConnectionRow"][aria-label="Rapidgator"]')!;
    await act(async () => row.querySelector<HTMLButtonElement>('[data-connection="edit"]')!.click());
  }

  async function saveLogin() {
    await openNewLogin();
    expect(field('Sign-in code')).toBeUndefined();
    await act(async () => button('Save').click());
  }

  it('leaves the code field out of a new login until the hoster asks for one', async () => {
    const posted = stubSaves([{ host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'active', enabled: true }]);
    await openNewLogin();
    expect(field('Sign-in code')).toBeUndefined();
    await act(async () => button('Save').click());

    expect(posted).toEqual([{ host: 'rapidgator.net', username: 'john', password: 'hunter2' }]);
    expect(document.querySelector('[role="dialog"]')?.textContent).toContain('Connected');
  });

  it.each(['ownInvalid', 'ownActivate', 'ownNewAddress'])('edits a login refused with %s without the code field', async (code) => {
    stubSaves([], { stored: [{ host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'rejected', code, enabled: true }] });
    await openStored();
    expect(field('Password')).toBeDefined();
    expect(field('Sign-in code')).toBeUndefined();
  });

  it('keeps the code field on a login whose session ended, and signs in with the new code', async () => {
    const posted = stubSaves([{ host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'active', enabled: true }], {
      stored: [asking('ownCodeEnded')],
    });
    await openStored();
    expect(document.querySelector('#hoster-code-note')?.textContent).toBe(
      'The session has ended. Enter a new code to sign in again.',
    );
    expect(button('Save').disabled).toBe(true);
    type(field('Sign-in code')!, '482913');
    await act(async () => button('Save').click());

    expect(posted).toEqual([{ host: 'rapidgator.net', username: 'john', password: '********', code: '482913' }]);
  });

  it('asks for the code the hoster wants and signs in with it, keeping the window open until then', async () => {
    const posted = stubSaves([asking('ownCodeNeeded'), { host: 'rapidgator.net', label: 'Rapidgator', username: 'john', status: 'active', enabled: true }]);
    await saveLogin();

    const code = field('Sign-in code')!;
    expect(code.getAttribute('inputmode')).toBe('numeric');
    expect(code.getAttribute('autocomplete')).toBe('one-time-code');
    expect(button('Save').disabled).toBe(true);
    type(code, '48 29-13');
    expect(code.value).toBe('482913');
    await act(async () => button('Save').click());

    expect(posted).toEqual([
      { host: 'rapidgator.net', username: 'john', password: 'hunter2' },
      { host: 'rapidgator.net', username: 'john', password: 'hunter2', code: '482913' },
    ]);
    expect(document.querySelector('[role="dialog"]')?.textContent).toContain('Connected');
  });

  it('says so when the hoster turned the code down, and clears it for the next', async () => {
    stubSaves([asking('ownCodeNeeded'), asking('ownCodeWrong')]);
    await saveLogin();
    type(field('Sign-in code')!, '000000');
    await act(async () => button('Save').click());

    expect(document.querySelector('[role="dialog"] [role="alert"]')?.textContent).toBe(
      'That code did not work. Enter the current one from the app or the newest mail.',
    );
    expect(field('Sign-in code')!.value).toBe('');
  });
});
