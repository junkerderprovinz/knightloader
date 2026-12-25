// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { Instances } from './Instances';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

const noGroup = {
  active: false,
  connected: false,
  passwordSet: true,
  relayUrl: '',
  selfHosted: false,
  relayMode: 'project',
  projectRelayUrl: '',
  name: 'nas',
  members: [],
  apps: [],
  joinedAgo: 0,
  memberSeen: false,
  pending: [],
  awaiting: false,
  droppedInstances: [] as string[],
  behind: [],
};

/** An instance of the group reached directly, which announced itself as a
 *  server build at its address on the network. */
const cellar = {
  name: 'id-cellar',
  relayId: 'id-cellar',
  displayName: 'cellar',
  deployment: 'server',
  address: 'http://192.168.1.9:8749',
};

function serve(connect: object, instances: object[] = []) {
  const answers: Record<string, unknown> = {
    '/api/connect': connect,
    '/api/instances': instances,
    '/api/features': { modules: [], pages: [] },
    '/api/settings': { instanceName: 'nas' },
    '/api/tasks': [],
  };
  const calls: string[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      calls.push(`${init?.method ?? 'GET'} ${url}`);
      return Promise.resolve(
        new Response(JSON.stringify(answers[url.split('?')[0]] ?? []), { headers: { 'Content-Type': 'application/json' } }),
      );
    }),
  );
  return calls;
}

/** The card of the grid that carries this name; the net's nodes carry it too. */
const card = (name: string) =>
  [...host.querySelectorAll<HTMLElement>('[data-nk]')].find((c) => !c.closest('svg') && c.textContent?.includes(name))!;
const buttons = (within: Element) =>
  [...within.querySelectorAll('button')].map((b) => b.textContent || b.getAttribute('aria-label'));
const button = (within: Element, text: string) => [...within.querySelectorAll('button')].find((b) => b.textContent === text)!;

/** Answers every width query as a window of px pixels would. */
function width(px: number) {
  vi.stubGlobal('matchMedia', (query: string) => {
    const min = /min-width: ([\d.]+)(rem|px)/.exec(query);
    const max = /max-width: ([\d.]+)(rem|px)/.exec(query);
    const of = (m: RegExpExecArray) => Number(m[1]) * (m[2] === 'rem' ? 16 : 1);
    return {
      matches: !!(min || max) && (!min || px >= of(min)) && (!max || px <= of(max)),
      addEventListener() {},
      removeEventListener() {},
    };
  });
}

beforeEach(() => {
  // A desktop width, where the floating action shows its words.
  width(1280);
  vi.stubGlobal(
    'WebSocket',
    class {
      close() {}
    },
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

/** Where the router stands, for the actions that lead off the page. */
function Where() {
  return <span data-testid="where">{useLocation().pathname}</span>;
}

async function draw() {
  await act(async () =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <Instances />
          <Where />
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
}

describe('Instances', () => {
  it('leaves the way into pairing to the floating action before there is a group', async () => {
    serve(noGroup);
    await draw();
    // This instance alone, with no tile beside it that repeats the action.
    expect([...host.querySelectorAll('[data-nk]')].map((c) => c.getAttribute('data-nk'))).toEqual(['self']);
    expect(card('nas').textContent).toContain('This instance');
    expect(host.textContent).not.toContain('Connect your instances');
    // Nothing to draw a net of yet.
    expect(host.querySelector('[data-testid="group-net"]')).toBeNull();

    const ways = [...host.querySelectorAll('button')].filter((b) => b.textContent?.trim() === 'Pairing');
    expect(ways).toHaveLength(1);
    await act(async () => ways[0].click());
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/settings/pairing');
  });

  it('stands every card on the page itself, the picture of the group included', async () => {
    serve({ ...noGroup, active: true, apps: [{ id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1 }] }, [
      cellar,
    ]);
    await draw();
    const picture = host.querySelector<HTMLElement>('[data-testid="group-net"]')!.closest<HTMLElement>('.glim-card')!;
    for (const one of [picture, card('nas'), card('cellar'), card('Pixel 8')]) {
      expect(one.classList.contains('glim-card')).toBe(true);
      expect(one.parentElement!.closest('.glim-card')).toBeNull();
    }
  });

  it('shows a card for every phone of the group, connected or not', async () => {
    serve({
      ...noGroup,
      active: true,
      apps: [
        { id: 'p1', name: 'Pixel 8', connected: true, lastSeen: 1_800_000_000 },
        { id: 'p2', name: 'Galaxy S24', connected: false, lastSeen: 1_700_000_000 },
      ],
    });
    await draw();
    expect(host.textContent).toContain('Pixel 8');
    expect(host.textContent).toContain('Galaxy S24');
    expect(host.textContent).toContain('Last seen');
    expect(host.textContent).not.toContain('Fleet');
  });

  it('names the kind of every card under its name and wears the logo on every card', async () => {
    serve(
      {
        ...noGroup,
        active: true,
        apps: [
          { id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1_800_000_000 },
          { id: 'b1', name: 'Browser', deployment: 'extension', connected: false, lastSeen: 1_800_000_000 },
        ],
      },
      [
        { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop', deployment: 'desktop' },
        { name: 'id-nas', relayId: 'id-nas', displayName: 'NAS', deployment: 'container' },
        cellar,
      ],
    );
    await draw();
    for (const [name, kind] of [
      ['Pixel 8', 'Android app'],
      ['Browser', 'Browser extension'],
      ['Laptop', 'Desktop app'],
      ['NAS', 'Container'],
      ['cellar', 'Server'],
    ]) {
      expect(card(name).textContent, name).toContain(kind);
      expect(card(name).querySelector('.glim-instance-badges')!.textContent, name).not.toContain(kind);
    }
    expect(host.querySelector('[data-new="instance-kind"]')).toBeNull();
    for (const name of ['nas', 'Laptop', 'NAS', 'cellar', 'Pixel 8', 'Browser']) {
      expect(card(name).querySelector('.glim-instance-mark svg'), name).not.toBeNull();
    }
    // The name is never cut short for the badges beside it.
    for (const name of ['Pixel 8', 'cellar']) {
      const line = card(name).querySelector('.glim-instance-name')!;
      expect(line.textContent, name).toContain(name);
      expect(line.querySelector('[data-new="instance-badges"]'), name).not.toBeNull();
      expect(line.querySelector('.truncate'), name).toBeNull();
    }
  });

  it('says on each card how the instance is reached', async () => {
    serve(
      {
        ...noGroup,
        active: true,
        members: [
          { id: 'id-laptop', name: 'Laptop', direct: true, relay: false },
          { id: 'id-nas', name: 'NAS', direct: false, relay: true },
          { id: 'id-attic', name: 'Attic', direct: false, relay: true, linked: true },
        ],
      },
      [
        { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop' },
        { name: 'id-nas', relayId: 'id-nas', displayName: 'NAS' },
        { name: 'id-attic', relayId: 'id-attic', displayName: 'Attic' },
      ],
    );
    await draw();
    const route = (name: string) => card(name).querySelector('[data-new="instance-route"]')?.textContent;
    expect(route('Laptop')).toBe('Direct');
    expect(route('NAS')).toBe('Via relay');
    expect(route('Attic')).toBe('Yggdrasil');
  });

  it('names the Android version and the app version on a phone that said them', async () => {
    serve({
      ...noGroup,
      active: true,
      apps: [
        { id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1, system: 'Android 16', version: '3.1.7' },
        { id: 'p2', name: 'Pixel 5', deployment: 'mobile', connected: true, lastSeen: 1 },
      ],
    });
    await draw();
    expect(card('Pixel 8').textContent).toContain('Android 16');
    expect(card('Pixel 8').textContent).toContain('3.1.7');
    expect(card('Pixel 8').textContent).not.toContain('Android app');
    expect(card('Pixel 5').textContent).toContain('Android app');
  });

  it('draws the group as a net above the cards and lights a card with its node', async () => {
    serve(
      { ...noGroup, active: true, apps: [{ id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: false, lastSeen: 1 }] },
      [{ name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop' }],
    );
    await draw();
    const wide = host.querySelector('[data-testid="group-net"] svg.wide')!;
    const spokes = [...wide.querySelectorAll('g[data-nk]')];
    expect(spokes.map((g) => g.getAttribute('data-nk'))).toEqual(['member:id-laptop', 'app:p1', 'self']);
    expect(spokes[1].classList.contains('dim')).toBe(true);

    act(() => {
      spokes[0].querySelector('[role="button"]')!.dispatchEvent(new MouseEvent('pointerover', { bubbles: true }));
    });
    expect(card('Laptop').hasAttribute('data-lit')).toBe(true);
    expect(card('Pixel 8').hasAttribute('data-lit')).toBe(false);
  });

  it('leaves a device that waits for approval to the Pairing card', async () => {
    serve(
      {
        ...noGroup,
        active: true,
        members: [
          { id: 'id-laptop', name: 'Laptop', direct: true, relay: false },
          { id: 'id-new', name: 'Newcomer', direct: true, relay: false },
        ],
        apps: [
          { id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1 },
          { id: 'p2', name: 'Stranger phone', deployment: 'mobile', connected: true, lastSeen: 1 },
          { id: 'b2', name: 'Stranger browser', deployment: 'extension', connected: true, lastSeen: 1 },
        ],
        pending: [
          { id: 'id-new', name: 'Newcomer', kind: 'instance', fingerprint: 'aaaa bbbb cccc dddd' },
          { id: 'p2', name: 'Stranger phone', kind: 'mobile', fingerprint: 'eeee ffff 0000 1111' },
          { id: 'b2', name: 'Stranger browser', kind: 'extension', fingerprint: '2222 3333 4444 5555' },
        ],
      },
      [
        { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop' },
        { name: 'id-new', relayId: 'id-new', displayName: 'Newcomer' },
      ],
    );
    await draw();
    expect([...host.querySelectorAll('[data-nk]')].filter((c) => !c.closest('svg')).map((c) => c.getAttribute('data-nk'))).toEqual([
      'self',
      'member:id-laptop',
      'app:p1',
    ]);
    const nodes = [...host.querySelectorAll('[data-testid="group-net"] svg.wide g[data-nk]')].map((g) => g.getAttribute('data-nk'));
    expect(nodes).toEqual(['member:id-laptop', 'app:p1', 'self']);
    expect(host.textContent).not.toMatch(/Newcomer|Stranger/);
  });

  it('opens the rest about an instance in a window', async () => {
    serve({ ...noGroup, active: true }, [cellar]);
    await draw();
    expect(buttons(card('cellar'))).toEqual(['Details', 'Remove', 'Open']);
    // This instance has nothing more to say about itself and cannot be taken out.
    expect(buttons(card('nas'))).toEqual(['Open']);

    await act(async () => button(card('cellar'), 'Details').click());
    const window = document.body.querySelector('[role="dialog"]')!;
    expect(window.querySelector('h2')!.textContent).toBe('cellar');

    expect(document.body.querySelector('[role="dialog"]')!.textContent).not.toContain('192.168.1.9');
  });

  it('takes an instance or a phone out on the second press of its Remove, which asks first', async () => {
    const calls = serve(
      { ...noGroup, active: true, apps: [{ id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1 }] },
      [
        { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop' },
        cellar,
      ],
    );
    await draw();
    const remove = async (name: string) => {
      await act(async () => button(card(name), 'Remove').click());
      await act(async () => button(card(name), 'Really remove?').click());
    };

    await act(async () => button(card('Laptop'), 'Remove').click());
    expect(document.body.querySelector('[role="dialog"]')).toBeNull();
    expect(calls.some((c) => c.startsWith('DELETE'))).toBe(false);
    await act(async () => button(card('Laptop'), 'Really remove?').click());
    expect(calls).toContain('DELETE /api/connect/members/id-laptop');

    await remove('cellar');
    expect(calls).toContain('DELETE /api/connect/members/id-cellar');

    await remove('Pixel 8');
    expect(calls).toContain('DELETE /api/connect/apps/p1');
  });

  it('shows no address on any card and opens a member that answers in a window here', async () => {
    const open = vi.fn();
    const calls = serve({ ...noGroup, active: true }, [
      { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop', address: 'http://192.168.20.86:8749' },
    ]);
    vi.stubGlobal('open', open);
    await draw();
    expect(host.textContent).not.toContain('192.168.20.86');
    expect(host.textContent).not.toContain(location.host);

    const cards = [...host.querySelectorAll('button')].filter((b) => b.textContent === 'Open');
    await act(async () => cards[1].click());
    expect(calls).toContain('POST /api/connect/members/id-laptop/window');
    expect(open).not.toHaveBeenCalled();
  });

  it('opens a member that does not answer where it said its interface is', async () => {
    const open = vi.fn();
    serve({ ...noGroup, active: true }, [
      { name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop', address: 'http://192.168.20.86:8749' },
    ]);
    const answered = fetch as unknown as (url: string, init?: RequestInit) => Promise<Response>;
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) =>
        url.startsWith('/api/instances/id-laptop/') ? Promise.resolve(new Response('{}', { status: 502 })) : answered(url, init),
      ),
    );
    vi.stubGlobal('open', open);
    await draw();

    const cards = [...host.querySelectorAll('button')].filter((b) => b.textContent === 'Open');
    await act(async () => cards[1].click());
    expect(open).toHaveBeenCalledWith('http://192.168.20.86:8749', '_blank', 'noopener,noreferrer');
  });

  it('opens a member that announced anything but a web address here instead of handing it on', async () => {
    const open = vi.fn();
    serve({ ...noGroup, active: true }, [
      { name: 'id-odd', relayId: 'id-odd', displayName: 'Odd', address: 'javascript:alert(1)' },
    ]);
    vi.stubGlobal('open', open);
    await draw();

    const cards = [...host.querySelectorAll('button')].filter((b) => b.textContent === 'Open');
    await act(async () => cards[1].click());
    expect(open).not.toHaveBeenCalled();
  });

  it('names the instances that were added by their address once, until the note is put away', async () => {
    serve({ ...noGroup, active: true, droppedInstances: ['cellar', 'attic'] });
    await draw();
    const note = host.querySelector('[role="status"]')!;
    expect(note.textContent).toContain('cellar, attic had been added here by their address.');
    const calls = serve({ ...noGroup, active: true });
    await act(async () => button(note.closest('.glim-card')!, 'Got it').click());
    expect(calls).toContain('DELETE /api/connect/dropped-instances');
    expect(host.querySelector('[role="status"]')).toBeNull();
  });

  it('says when an instance of the group has not approved this one yet', async () => {
    serve({ ...noGroup, active: true }, [{ name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop' }]);
    const answer = vi.mocked(fetch).getMockImplementation()!;
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) =>
        url.startsWith('/api/instances/id-laptop/tasks')
          ? Promise.resolve(Response.json({ code: 'memberPending', error: 'this device waits for approval' }, { status: 403 }))
          : answer(url, init),
      ),
    );
    await draw();
    expect(card('Laptop').textContent).toContain('Not approved yet');
    expect(card('Laptop').textContent).not.toContain('Not connected');
  });

  it('says when a desktop app of the group is locked rather than not reachable', async () => {
    serve({ ...noGroup, active: true }, [{ name: 'id-desk', relayId: 'id-desk', displayName: 'Desk', deployment: 'desktop' }]);
    const answer = vi.mocked(fetch).getMockImplementation()!;
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) =>
        url.startsWith('/api/instances/id-desk/tasks')
          ? Promise.resolve(Response.json({ code: 'desktopLocked', error: 'the desktop app is locked' }, { status: 423 }))
          : answer(url, init),
      ),
    );
    await draw();
    expect(card('Desk').textContent).toContain('Locked');
    expect(card('Desk').textContent).not.toContain('Not reachable');
  });

  it('gives the Pairing button no info bubble', async () => {
    serve({ ...noGroup, active: true, apps: [{ id: 'p1', name: 'Pixel 8', connected: true, lastSeen: 1 }] });
    await draw();
    const pairing = [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Pairing');
    expect(pairing).toBeDefined();
    expect(pairing!.closest('div')!.querySelector('[role="note"]')).toBeNull();
  });

  it('sends a parcel along the line of whoever the server names in a handover', async () => {
    const sockets: { onmessage: ((e: { data: string }) => void) | null }[] = [];
    vi.stubGlobal(
      'WebSocket',
      class {
        static OPEN = 1;
        static CONNECTING = 0;
        readyState = 1;
        onmessage = null;
        constructor() {
          sockets.push(this);
        }
        send() {}
        close() {}
      },
    );
    serve(
      {
        ...noGroup,
        active: true,
        members: [
          { id: 'id-nas', name: 'NAS', direct: false, relay: true },
          { id: 'id-cellar', name: 'cellar', direct: true, relay: false },
        ],
        apps: [{ id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1 }],
      },
      [
        { name: 'id-nas', relayId: 'id-nas', displayName: 'NAS' },
        cellar,
      ],
    );
    await draw();
    const spoke = (key: string) => host.querySelector(`svg.wide g[data-nk="${key}"]`)!;
    const parcels = (key: string) => spoke(key).querySelectorAll('.kl-net-parcel').length;
    const dashed = (key: string) => spoke(key).querySelector('.kl-net-link')!.classList.contains('relay');
    // The line says what the card says: through the relay or not.
    expect([dashed('member:id-nas'), dashed('app:p1'), dashed('member:id-cellar')]).toEqual([true, true, false]);

    const hear = (data: object) =>
      act(() => sockets.forEach((s) => s.onmessage?.({ data: JSON.stringify({ type: 'handover', data }) })));
    hear({ peer: 'id-cellar', out: true });
    expect([parcels('member:id-cellar'), parcels('member:id-nas'), parcels('app:p1')]).toEqual([1, 0, 0]);
    hear({ peer: 'p1', out: false });
    hear({ peer: 'id-nas', out: true });
    expect([parcels('member:id-cellar'), parcels('member:id-nas'), parcels('app:p1')]).toEqual([1, 1, 1]);
    // Somebody the page does not list has no line to travel on.
    hear({ peer: 'stranger', out: false });
    expect(host.querySelectorAll('svg.wide .kl-net-parcel')).toHaveLength(3);
  });

  it('shows an approved extension between its calls as paired and follows the group as it changes', async () => {
    const sockets: { onmessage: ((e: { data: string }) => void) | null }[] = [];
    vi.stubGlobal(
      'WebSocket',
      class {
        static OPEN = 1;
        static CONNECTING = 0;
        readyState = 1;
        onmessage = null;
        constructor() {
          sockets.push(this);
        }
        send() {}
        close() {}
      },
    );
    const browser = { id: 'b1', name: 'Firefox', deployment: 'extension', connected: false, approved: true, lastSeen: 1 };
    const phone = { id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: false, approved: true, lastSeen: 1 };
    serve({ ...noGroup, active: true, apps: [browser, phone] });
    await draw();
    expect(card('Firefox').textContent).toContain('Paired');
    expect(card('Firefox').textContent).not.toContain('Not connected');
    // A phone that is away is not reachable, which is no fault.
    expect(card('Pixel 8').textContent).toContain('Not reachable');
    expect(card('Pixel 8').textContent).not.toContain('Not connected');
    const dim = (key: string) => host.querySelector(`svg.wide g[data-nk="${key}"]`)!.classList.contains('dim');
    expect([dim('app:b1'), dim('app:p1')]).toEqual([false, true]);

    vi.useFakeTimers();
    try {
      serve({ ...noGroup, active: true, apps: [browser, { ...phone, connected: true }] });
      await act(async () => {
        sockets.forEach((s) => s.onmessage?.({ data: JSON.stringify({ type: 'group', data: null }) }));
        await vi.advanceTimersByTimeAsync(600);
      });
    } finally {
      vi.useRealTimers();
    }
    await act(async () => {});
    expect(card('Pixel 8').textContent).toContain('Connected');
    expect(card('Pixel 8').textContent).not.toContain('Not reachable');
  });

  it('says a card is being checked until its instance answers, and shows this instance connected at once', async () => {
    serve({ ...noGroup, active: true }, [{ name: 'id-nas', relayId: 'id-nas', displayName: 'NAS' }]);
    const answered = vi.mocked(fetch);
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) =>
        url.endsWith('/tasks') ? new Promise<Response>(() => {}) : answered(url, init),
      ),
    );
    await draw();
    expect(card('NAS').textContent).toContain('Checking');
    expect(card('NAS').textContent).not.toContain('Not connected');
    expect(host.querySelector('svg.wide g[data-nk="member:id-nas"]')!.classList.contains('dim')).toBe(false);
    expect(card('nas').textContent).toContain('Connected');
    expect(card('nas').textContent).not.toMatch(/Checking|Not connected/);
  });

  it('keeps a desktop app of the group that was closed as not reachable until it is removed', async () => {
    const zathallia = {
      id: 'id-zath',
      name: 'Zathallia',
      deployment: 'desktop',
      lastSeen: 1_800_000_000,
    };
    const calls = serve({ ...noGroup, active: true, away: [zathallia] });
    await draw();
    const away = card('Zathallia');
    expect(away.textContent).toContain('Not reachable');
    expect(away.textContent).not.toContain('Inactive');
    expect(away.textContent).toContain('Last seen');
    expect(away.textContent).toContain('Desktop app');
    expect(away.textContent).not.toContain('Not connected');
    // Nothing to open or count while it is closed.
    expect(buttons(away)).toEqual(['Remove']);
    const node = host.querySelector('svg.wide g[data-nk="member:id-zath"]')!;
    expect(node.classList.contains('dim')).toBe(true);
    expect(node.textContent).toContain('Not reachable');

    await act(async () => button(away, 'Remove').click());
    await act(async () => button(away, 'Really remove?').click());
    expect(calls).toContain('DELETE /api/connect/members/id-zath');
  });

  it('shows a member that came back once, as the instance it is', async () => {
    serve(
      {
        ...noGroup,
        active: true,
        members: [{ id: 'id-zath', name: 'Zathallia', direct: true, relay: false }],
        away: [{ id: 'id-zath', name: 'Zathallia', deployment: 'desktop', lastSeen: 1 }],
      },
      [{ name: 'id-zath', relayId: 'id-zath', displayName: 'Zathallia', deployment: 'desktop' }],
    );
    await draw();
    const cards = [...host.querySelectorAll('[data-nk="member:id-zath"]')].filter((c) => !c.closest('svg'));
    expect(cards).toHaveLength(1);
    expect(cards[0].textContent).not.toContain('Not reachable');
    expect(host.querySelectorAll('svg.wide g[data-nk="member:id-zath"]')).toHaveLength(1);
  });

  it('draws every node of the net as the shield with its kind in a badge', async () => {
    serve(
      {
        ...noGroup,
        active: true,
        apps: [
          { id: 'p1', name: 'Arthallia', deployment: 'mobile', connected: true, lastSeen: 1 },
          { id: 'b1', name: 'Firefox', deployment: 'extension', connected: false, approved: true, lastSeen: 1 },
        ],
      },
      [{ name: 'id-laptop', relayId: 'id-laptop', displayName: 'Laptop', deployment: 'desktop' }],
    );
    await draw();
    const spokes = [...host.querySelectorAll('svg.wide g[data-nk]')].filter((g) => g.getAttribute('data-nk') !== 'self');
    expect(spokes).toHaveLength(3);
    for (const spoke of spokes) {
      const key = spoke.getAttribute('data-nk');
      expect(spoke.querySelector('[role="button"] image'), key!).not.toBeNull();
      expect(spoke.querySelectorAll('.kl-net-badge'), key!).toHaveLength(1);
    }
    // A long name wraps under its node rather than being cut short.
    expect(host.querySelector('[data-testid="group-net"] .truncate')).toBeNull();
  });

  it('gives every card of the grid one width and one height, the net standing above the grid', async () => {
    serve({ ...noGroup, active: true, apps: [{ id: 'p1', name: 'Pixel 8', deployment: 'mobile', connected: true, lastSeen: 1 }] });
    await draw();
    const grid = card('Pixel 8').parentElement!;
    expect(grid.classList.contains('glim-instance-grid')).toBe(true);
    expect(grid.contains(card('nas'))).toBe(true);
    expect(grid.contains(host.querySelector('[data-testid="group-net"]'))).toBe(false);
  });

  it('gathers the cards on one card on a phone, where a press anywhere on a card opens it', async () => {
    width(390);
    serve({ ...noGroup, active: true }, [cellar]);
    await draw();
    const group = card('nas').closest('[data-glim="InstanceGroup"]')!;
    expect(group.querySelector('h2')!.textContent).toBe('Instances');
    expect(group.contains(card('cellar'))).toBe(true);
    await act(async () => card('nas').click());
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/downloads');
  });

  it('opens another instance from a remote window only at its own address', async () => {
    document.head.innerHTML = `<base href="/remote/${'0a'.repeat(20)}/${'A'.repeat(26)}/">`;
    serve({ ...noGroup, active: true }, [cellar, { name: 'id-attic', relayId: 'id-attic', displayName: 'attic' }]);
    await draw();
    document.head.innerHTML = '';
    expect(buttons(card('cellar'))).toContain('Open');
    expect(buttons(card('attic'))).not.toContain('Open');
  });
});
