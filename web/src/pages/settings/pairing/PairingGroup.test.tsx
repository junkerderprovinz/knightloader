// @vitest-environment jsdom
import { act, useState } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { restoreNotices } from '@glimstone/core';

import type { ConnectInfo, FortressState } from '../../../lib/api';
import { I18nProvider } from '../../../lib/i18n';
import { en } from '../../../lib/locales/en';
import { PairingGroup } from './PairingGroup';

// Nobody else reaches the desktop window, so it shows the words without the warning a browser gets.
const shell = vi.hoisted(() => ({ desktop: false }));
vi.mock('../../../lib/desktop', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../../lib/desktop')>()),
  isDesktop: () => shell.desktop,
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
  vi.unstubAllGlobals();
  localStorage.clear();
  shell.desktop = false;
});

const base: ConnectInfo = {
  active: true,
  connected: true,
  passwordSet: true,
  relayUrl: 'wss://parleyport.halleluja.design/relay/connect',
  selfHosted: false,
  relayMode: 'project',
  projectRelayUrl: 'wss://parleyport.halleluja.design/relay/connect',
  name: 'nas',
  members: [],
  apps: [],
  away: [],
  joinedAgo: 0,
  memberSeen: false,
  pending: [],
  awaiting: false,
  fingerprint: '',
  relayKeyDropped: false,
  droppedInstances: [],
  behind: [],
};

function draw(group: Partial<ConnectInfo>, onGroup: (g: ConnectInfo) => void = () => {}, onRefresh: () => void = () => {}) {
  act(() =>
    root.render(
      <MemoryRouter>
        <I18nProvider>
          <PairingGroup group={{ ...base, ...group }} onGroup={onGroup} onRefresh={onRefresh} />
        </I18nProvider>
      </MemoryRouter>,
    ),
  );
}

/** The two cards with the page's own state around them, so the group a
 *  request answers with reaches them. */
function Live({ start }: { start: ConnectInfo }) {
  const [group, setGroup] = useState(start);
  return <PairingGroup group={group} onGroup={setGroup} onRefresh={() => {}} />;
}

const stage = () => host.querySelector('[data-stage]')!.getAttribute('data-stage');
const tiles = () => [...host.querySelectorAll<HTMLButtonElement>('button[data-choice]')];
const tile = (title: string) => tiles().find((b) => b.textContent?.startsWith(title))!;
const dialog = () => document.body.querySelector('[role="dialog"]');
const button = (text: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === text)!;
const rows = () => [...host.querySelectorAll('[data-testid="members"] [data-glim="ConnectionRow"]')];
/** A row's parts in words: its name, the badges beside it, the line under it and its buttons. */
const parts = (row: Element) => ({
  name: row.getAttribute('aria-label'),
  badges: [...row.querySelectorAll('.glim-connection-head .glim-badge')].map((b) => b.textContent),
  about: [...row.querySelectorAll('.glim-connection-about :is(.glim-badge, p)')].map((b) => b.textContent),
  buttons: [...row.querySelectorAll('button')].map((b) => b.textContent),
});
/** The button with these words in the row of `name`. */
const lineButton = (name: string, text: string) =>
  [...host.querySelectorAll(`[data-glim="ConnectionRow"][aria-label="${name}"] button`)].find(
    (b) => b.textContent === text,
  ) as HTMLButtonElement;
const WORDS = 'orbit wagon lemon crisp absent tunnel galaxy harbor pencil ribbon velvet yellow';

function answer(body: object) {
  const calls: string[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      calls.push(`${init?.method ?? 'GET'} ${url}`);
      return Promise.resolve(new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } }));
    }),
  );
  return calls;
}
const state = () => host.querySelector('[data-testid="pair-state"]')?.textContent ?? '';

describe('PairingGroup', () => {
  it('offers the two tiles outside a group and lists this instance alone', () => {
    draw({ active: false });
    expect(stage()).toBe('unpaired');
    const titles = tiles().map((b) => b.textContent);
    expect(titles[0]).toContain('Generate phrase');
    expect(titles[1]).toContain('Enter phrase');
    expect(dialog()).toBeNull();
    expect(rows().map(parts)).toEqual([{ name: 'nas', badges: ['This instance'], about: [], buttons: [] }]);
  });

  it('keeps a generated phrase on the card, with the way to the other instance', async () => {
    const calls = answer({ phrase: WORDS, info: { ...base, joinedAgo: 0 } });
    act(() =>
      root.render(
        <MemoryRouter>
          <I18nProvider>
            <Live start={{ ...base, active: false }} />
          </I18nProvider>
        </MemoryRouter>,
      ),
    );
    await act(async () => tile('Generate phrase').click());
    expect(calls).toContain('POST /api/connect/activate');
    expect(stage()).toBe('new');
    expect(dialog()).toBeNull();
    const slots = [...host.querySelectorAll('li[data-slot]')].map((li) => li.textContent);
    expect(slots).toEqual(WORDS.split(' ').map((w, i) => `${i + 1}${w}`));
    expect(host.textContent).toContain('Now, on the other instance');
    const foot = [...host.querySelector('[data-stage]')!.querySelectorAll('button')].map((b) => b.textContent);
    expect(foot.slice(-3)).toEqual(['Enter phrase', 'Copy', 'Leave group']);
    expect(state()).toBe('New group');
    expect(host.textContent).toContain('Waiting for the next instance');
  });

  it('takes a first instance\'s words in a window with Close, Paste and Pair', () => {
    draw({ active: false });
    act(() => tile('Enter phrase').click());
    expect([...dialog()!.querySelectorAll('h2')].map((h) => h.textContent)).toContain('Enter phrase');
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(12);
    const row = [...dialog()!.querySelectorAll('button')].map((b) => b.textContent);
    expect(row.slice(-3)).toEqual(['Close', 'Paste', 'Pair']);
  });

  it('offers both tiles without a login password and says what that means', () => {
    draw({ active: false, passwordSet: false });
    expect(host.textContent).toContain('Anyone who can open this web interface');
    for (const tile of tiles()) expect(tile.disabled).toBe(false);
  });

  it('says nothing about a password once one is set', () => {
    draw({ active: false });
    expect(host.textContent).not.toContain('Anyone who can open this web interface');
  });

  it('says Searching on this instance\'s row in the first minute after entering a phrase', () => {
    draw({ joinedAgo: 12 });
    expect(stage()).toBe('searching');
    expect(state()).toBe('Searching');
    expect(host.textContent).toContain('0:12');
    expect(host.textContent).toContain('Phrase entered.');
  });

  it('says Still alone after a minute and offers the two ways out, with nothing open', () => {
    draw({ joinedAgo: 75 });
    expect(stage()).toBe('alone');
    expect(state()).toBe('Still alone');
    expect(host.textContent).toContain('Nothing entered over there yet?');
    expect(host.textContent).toContain('Generated a phrase over there too?');
    expect(host.querySelector('textarea')).toBeNull();
    expect(host.querySelector('ol')).toBeNull();
    expect(host.textContent).not.toContain('Relay not reachable');
    expect(button('Leave group')).toBeDefined();
  });

  it('joins the other group in one step, without leaving this one first', async () => {
    const calls: string[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? 'GET'} ${url}`);
        return Promise.resolve(
          new Response(JSON.stringify({ ...base, members: [{ id: 'b', name: 'office', direct: true, relay: false }] }), {
            headers: { 'Content-Type': 'application/json' },
          }),
        );
      }),
    );
    const onGroup = vi.fn();
    draw({ joinedAgo: 75 }, onGroup);
    act(() => tile('Generated a phrase over there too?').click());
    // One title with one (i), the twelve slots and the buttons in one row.
    expect([...host.querySelectorAll('h2')].map((h) => h.textContent)).toContain('Enter its words');
    expect(host.querySelectorAll('li[data-slot]')).toHaveLength(12);

    const area = host.querySelector('textarea')!;
    const set = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!;
    act(() => {
      set.call(area, 'orbit wagon lemon crisp absent tunnel galaxy harbor pencil ribbon velvet yellow');
      area.dispatchEvent(new Event('input', { bubbles: true }));
    });
    const pair = [...host.querySelectorAll('button')].find((b) => b.textContent === 'Pair')!;
    await act(async () => pair.click());

    expect(calls.filter((c) => c.includes('/api/connect'))).toEqual(['POST /api/connect/join']);
    expect(onGroup).toHaveBeenCalledWith(expect.objectContaining({ members: [expect.objectContaining({ id: 'b' })] }));
    expect(host.querySelector('textarea')).toBeNull();
  });

  it('puts the note about a missing password away for good in this browser', () => {
    draw({ active: false, passwordSet: false });
    const dismiss = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss notice"]')!;
    act(() => dismiss.click());
    expect(host.textContent).not.toContain('Anyone who can open this web interface');

    act(() => root.unmount());
    root = createRoot(host);
    draw({ active: false, passwordSet: false });
    expect(host.textContent).not.toContain('Anyone who can open this web interface');
  });

  it('brings the note about a missing password back once hidden notices are shown again', () => {
    draw({ active: false, passwordSet: false });
    act(() => host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss notice"]')!.click());
    expect(host.textContent).not.toContain('Anyone who can open this web interface');

    act(() => restoreNotices());
    expect(host.textContent).toContain('Anyone who can open this web interface');
  });

  it('says the relay cannot be reached when nobody came, and asks again on request', () => {
    const onRefresh = vi.fn();
    draw({ joinedAgo: 75, connected: false }, () => {}, onRefresh);
    expect(host.textContent).toContain('Relay not reachable');
    act(() => button('Check again').click());
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  it('points at the relay card when there is no relay', () => {
    draw({ joinedAgo: 75, relayMode: 'off', connected: false });
    expect(host.textContent).toContain('Is the other instance on another network?');
    expect(host.textContent).not.toContain('Relay not reachable');
  });

  it('shows all twelve words in a window with Copy beside Close', async () => {
    shell.desktop = true;
    answer({ phrase: WORDS });
    draw({ joinedAgo: 75, passwordSet: false });
    await act(async () => tile('Nothing entered over there yet?').click());

    const slots = [...dialog()!.querySelectorAll('li[data-slot]')].map((li) => li.textContent);
    expect(slots).toEqual(WORDS.split(' ').map((w, i) => `${i + 1}${w}`));
    // The title names the words once; nothing inside repeats it.
    expect(dialog()!.textContent!.split('The twelve words').length - 1).toBe(1);
    const row = [...dialog()!.querySelectorAll('button')].map((b) => b.textContent);
    expect(row.slice(-2)).toEqual(['Close', 'Copy']);
  });

  it('copies the words with the address of an own relay, as the QR code has it', async () => {
    shell.desktop = true;
    answer({ phrase: WORDS });
    const copied: string[] = [];
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: async (text: string) => void copied.push(text) },
      configurable: true,
    });
    draw({ joinedAgo: 75, passwordSet: false, relayMode: 'own', relayUrl: 'https://relay.example.com' });
    await act(async () => tile('Nothing entered over there yet?').click());
    await act(async () => button('Copy').click());
    Reflect.deleteProperty(navigator, 'clipboard');
    expect(copied).toEqual([`${WORDS}\nwss://relay.example.com/relay/connect`]);
  });

  it('keeps the words across a poll of the same group and drops them once the group changes', async () => {
    shell.desktop = true;
    const calls = answer({ phrase: WORDS });
    draw({ joinedAgo: 75, passwordSet: false });
    await act(async () => tile('Nothing entered over there yet?').click());
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(12);

    draw({ joinedAgo: 76, passwordSet: false });
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(12);

    // Another tab left and generated a new phrase.
    draw({ joinedAgo: 3, passwordSet: true });
    expect(dialog()).toBeNull();
    await act(async () => button('Show phrase').click());
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(0);
    expect(calls.filter((c) => c === 'POST /api/connect/reveal')).toHaveLength(1);
  });

  it('shows a browser the words without a password and warns who else can read them', async () => {
    const calls = answer({ phrase: WORDS });
    draw({ joinedAgo: 75, passwordSet: false });
    await act(async () => tile('Nothing entered over there yet?').click());
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(12);
    expect(dialog()!.querySelector('.glim-notice')!.textContent).toContain(
      'anyone who can reach this page can read these words',
    );
    expect(calls.filter((c) => c === 'POST /api/connect/reveal')).toHaveLength(1);
  });

  it('leaves the warning out of the desktop window', async () => {
    shell.desktop = true;
    answer({ phrase: WORDS });
    draw({ joinedAgo: 75, passwordSet: false });
    await act(async () => tile('Nothing entered over there yet?').click());
    expect(dialog()!.querySelectorAll('li[data-slot]')).toHaveLength(12);
    expect(dialog()!.querySelector('.glim-notice')).toBeNull();
  });

  it('lists every instance and app as a connection, with its way beside the name and its kind under it', () => {
    draw({
      joinedAgo: 500,
      memberSeen: true,
      members: [
        { id: 'b', name: 'office', direct: false, relay: true, deployment: 'container' },
        { id: 'c', name: 'attic', direct: true, relay: true, deployment: 'server' },
        { id: 'd', name: 'cabin', direct: false, relay: true, linked: true, deployment: 'desktop' },
      ],
      apps: [
        { id: 'p', name: 'Pixel 8', deployment: 'mobile', connected: true, approved: true, lastSeen: 1 },
        { id: 'e', name: 'Firefox', deployment: 'extension', connected: false, approved: true, lastSeen: 1 },
      ],
    });
    expect(rows().map(parts)).toEqual([
      { name: 'nas', badges: ['This instance'], about: [], buttons: [] },
      { name: 'office', badges: ['Via the relay'], about: ['Container'], buttons: ['Remove'] },
      { name: 'attic', badges: ['Direct on the same network'], about: ['Server'], buttons: ['Remove'] },
      { name: 'cabin', badges: ['Direct via Yggdrasil'], about: ['Desktop app'], buttons: ['Remove'] },
      { name: 'Pixel 8', badges: ['Via the relay'], about: ['Android app'], buttons: ['Remove'] },
      { name: 'Firefox', badges: [], about: ['Browser extension'], buttons: ['Remove'] },
    ]);
  });

  it('says of one that is away that it cannot be reached and when it was last there', () => {
    const lastSeen = Math.floor(Date.now() / 1000) - 3 * 3600;
    draw({
      joinedAgo: 500,
      memberSeen: true,
      away: [{ id: 'z', name: 'Zathallia', deployment: 'desktop', lastSeen }],
      apps: [{ id: 'q', name: 'Old phone', deployment: 'mobile', connected: false, approved: true, lastSeen }],
    });
    const about = (kind: string) => [kind, 'Not reachable', 'Last seen 3 hours ago'];
    expect(rows().slice(1).map(parts)).toEqual([
      { name: 'Zathallia', badges: [], about: about('Desktop app'), buttons: ['Remove'] },
      { name: 'Old phone', badges: [], about: about('Android app'), buttons: ['Remove'] },
    ]);
  });

  it('shows the kind on the tile and leaves the picture of the group to the Instances page', () => {
    draw({ joinedAgo: 500, memberSeen: true, members: [{ id: 'b', name: 'office', direct: true, relay: false, deployment: 'container' }] });
    const tile = rows()[1].querySelector('.glim-connection-tile')!;
    expect(tile.querySelector('[data-glim="KindGlyph"], svg')).not.toBeNull();
    expect(host.querySelector('[data-testid="group-net"]')).toBeNull();
  });

  it('takes a phone out of the group on the second press of its Remove, without a window', async () => {
    const calls = answer([]);
    draw({
      joinedAgo: 500,
      memberSeen: true,
      apps: [{ id: 'q', name: 'Old phone', deployment: 'mobile', connected: false, approved: true, lastSeen: 1 }],
    });
    await act(async () => lineButton('Old phone', 'Remove').click());
    expect(dialog()).toBeNull();
    expect(calls.some((c) => c.startsWith('DELETE'))).toBe(false);

    await act(async () => lineButton('Old phone', 'Really remove?').click());
    expect(calls).toContain('DELETE /api/connect/apps/q');
  });

  it('lets a Remove that asks fall back on Escape without taking anything out', async () => {
    const calls = answer([]);
    draw({ joinedAgo: 500, memberSeen: true, members: [{ id: 'b', name: 'office', direct: false, relay: true }] });
    await act(async () => lineButton('office', 'Remove').click());
    act(() => {
      lineButton('office', 'Really remove?').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(lineButton('office', 'Remove')).toBeDefined();
    expect(calls.some((c) => c.startsWith('DELETE'))).toBe(false);
  });

  it('names the devices that did not come along into the fortress by name and kind, and takes one out', async () => {
    const calls = answer([]);
    draw({
      joinedAgo: 500,
      memberSeen: true,
      away: [{ id: 'z', name: 'Zathallia', deployment: 'desktop', lastSeen: 1 }],
      behind: [
        { id: 'a', name: 'Attic', kind: 'instance', deployment: 'container' },
        { id: 'p', name: 'Old phone', kind: 'mobile', deployment: '' },
      ],
    });
    const behind = host.querySelector('[data-testid="behind"]')!;
    expect(behind.textContent).toContain("Didn't come along");
    expect([...behind.querySelectorAll('[data-glim="ConnectionRow"]')].map(parts)).toEqual([
      { name: 'Attic', badges: [], about: ['Container'], buttons: ['Remove'] },
      { name: 'Old phone', badges: [], about: ['Android app'], buttons: ['Remove'] },
    ]);
    expect(rows().map((r) => r.textContent)).not.toContainEqual(expect.stringContaining('Attic'));

    await act(async () => lineButton('Attic', 'Remove').click());
    await act(async () => lineButton('Attic', 'Really remove?').click());
    expect(calls).toContain('DELETE /api/connect/members/a');
  });

  it('takes another instance out of the group on the second press of its Remove', async () => {
    const calls = answer([]);
    draw({
      joinedAgo: 500,
      memberSeen: true,
      members: [{ id: 'b', name: 'office', direct: false, relay: true }],
    });
    await act(async () => lineButton('office', 'Remove').click());
    expect(calls.some((c) => c.startsWith('DELETE'))).toBe(false);

    await act(async () => lineButton('office', 'Really remove?').click());
    expect(calls).toContain('DELETE /api/connect/members/b');
  });

  it("leaves the relay to the relay card", () => {
    for (const connected of [true, false]) {
      draw({ joinedAgo: 12, connected });
      expect(host.textContent).not.toMatch(/Connected|Not connected|No relay/);
    }
  });

  it('leaves out that the group is paired, and says Searching once the others are gone', () => {
    draw({ joinedAgo: 500, memberSeen: true, members: [{ id: 'b', name: 'office', direct: false, relay: true }] });
    expect(stage()).toBe('paired');
    expect(state()).toBe('');

    draw({ joinedAgo: 500, memberSeen: true, members: [] });
    expect(stage()).toBe('gone');
    expect(state()).toBe('Searching');
  });

  it('counts a connected phone as the other member', () => {
    draw({ joinedAgo: 500, memberSeen: true, apps: [{ id: 'p', name: 'Pixel 8', deployment: 'mobile', connected: true, approved: true, lastSeen: 1 }] });
    expect(stage()).toBe('paired');
    expect(host.textContent).toContain('Pixel 8');
  });

  it('lists a device waiting for approval once, with its kind and fingerprint, and approves it', async () => {
    const calls = answer({});
    draw({
      joinedAgo: 500,
      memberSeen: true,
      apps: [{ id: 'p', name: 'Pixel 8', deployment: 'mobile', connected: true, approved: false, lastSeen: 1 }],
      pending: [{ id: 'p', name: 'Pixel 8', kind: 'mobile', fingerprint: '3fa2 9c01 77be 0d45' }],
    });
    const pending = host.querySelector('[data-testid="pending"]')!;
    expect(pending.textContent).toContain('Waiting for approval');
    expect(pending.textContent).toContain('Android app');
    expect(pending.textContent).toContain('Key 3fa2 9c01 77be 0d45');
    expect(host.querySelector('[data-testid="members"]')!.textContent).not.toContain('Pixel 8');
    const row = pending.querySelector('[data-glim="ConnectionRow"]')!;
    expect(parts(row).buttons).toEqual(['Refuse', 'Approve']);
    // Neither answer is filled, so neither reads as the one to take.
    expect(row.querySelector('.bg-accent')).toBeNull();

    await act(async () => [...pending.querySelectorAll('button')].find((b) => b.textContent === 'Approve')!.click());
    expect(calls).toContain('POST /api/connect/devices/p/approve');
  });

  it('refuses a waiting device on the second press of Refuse, which asks first', async () => {
    const calls = answer({});
    draw({ joinedAgo: 500, memberSeen: true, pending: [{ id: 'x', name: '', kind: 'instance', fingerprint: 'aaaa bbbb cccc dddd' }] });
    const pending = host.querySelector('[data-testid="pending"]')!;
    const press = (text: string) =>
      act(async () => [...pending.querySelectorAll('button')].find((b) => b.textContent === text)!.click());
    await press('Refuse');
    expect(dialog()).toBeNull();
    expect(calls.some((c) => c.includes('/refuse'))).toBe(false);
    await press('Really refuse?');
    expect(calls).toContain('POST /api/connect/devices/x/refuse');
  });

  it('shows its own key so the owner can compare it with the one another instance lists', () => {
    draw({ joinedAgo: 500, memberSeen: true, fingerprint: '31f3 3d37 07b2 209f' });
    expect(host.querySelector('[data-testid="own-key"]')?.textContent).toContain("This instance's key: 31f3 3d37 07b2 209f");
    draw({ active: false, joinedAgo: 0, fingerprint: '' });
    expect(host.querySelector('[data-testid="own-key"]')).toBeNull();
  });

  it('says where to approve this instance while another one keeps it waiting', () => {
    draw({ joinedAgo: 500, memberSeen: true, awaiting: true });
    expect(host.textContent).toContain('waiting for approval from the others in the group');
    draw({ joinedAgo: 500, memberSeen: true, awaiting: false });
    expect(host.textContent).not.toContain('waiting for approval from the others in the group');
  });
});

describe('PairingGroup in a fortress', () => {
  const fortress = (left: string[], over: Partial<FortressState> = {}): FortressState => ({
    joined: true,
    steppedOut: false,
    phrase: true,
    device: 'nas',
    defaultDevice: 'nas',
    passwordSet: true,
    members: [],
    permissions: [],
    pairedWith: ['attic'],
    behind: [],
    left,
    removed: [],
    removedHere: false,
    phraseChanged: false,
    ...over,
  });
  const drawMoved = (group: Partial<ConnectInfo>, left: string[], over: Partial<FortressState> = {}) =>
    act(() =>
      root.render(
        <MemoryRouter>
          <I18nProvider>
            <PairingGroup group={{ ...base, ...group }} fortress={fortress(left, over)} onGroup={() => {}} onRefresh={() => {}} />
          </I18nProvider>
        </MemoryRouter>,
      ),
    );

  it('holds Show phrase and Change at the top of the card, above who has not followed', () => {
    drawMoved({}, ['attic', 'pixel']);
    const row = host.querySelector('[data-fortress="show"]')!.closest('.glim-field-row')!;
    expect([...row.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Show phrase', 'Change']);
    const card = row.closest('.glim-card')!;
    expect(card.textContent).toContain(en['pairing.movedTitle']);
    const left = [...card.querySelectorAll('p')].find((p) => p.textContent === en['pairing.oldPhrase'].replace('{names}', 'attic and pixel'))!;
    expect(row.compareDocumentPosition(left) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const words = [...host.querySelectorAll('button')].map((b) => b.textContent);
    expect(words.filter((w) => w === en['pairing.show'])).toHaveLength(1);
    expect(words).not.toContain(en['pairing.leave']);
    expect(tiles()).toHaveLength(0);
  });

  it('says nothing about the old phrase once everybody followed, and still lists the group', () => {
    drawMoved({ active: false, members: [{ id: 'm1', name: 'attic', deployment: 'container', direct: true, relay: false }] }, []);
    expect(host.textContent).toContain(en['pairing.movedTitle']);
    expect(host.textContent).not.toContain('old phrase');
    expect(tiles()).toHaveLength(0);
    expect(host.textContent).toContain('attic');
  });

  it('keeps the phrase card for an instance its own phrase put in the fortress', () => {
    drawMoved({ joinedAgo: 500 }, [], { phrase: false });
    expect(host.textContent).not.toContain(en['pairing.movedTitle']);
    expect(host.textContent).toContain(en['pairing.phraseTitle']);
  });
});
