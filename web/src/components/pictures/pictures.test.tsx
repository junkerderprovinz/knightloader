// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { DiskVolume, Settings } from '../../lib/api';
import { I18nProvider } from '../../lib/i18n';
import { IconPlay } from '../../lib/icons';
import { ToastProvider } from '../../lib/toast';
import { Accounts } from '../../pages/Accounts';
import { DiskVolumeRow } from '../DiskSpaceTile';
import { ProgressBar } from '../ProgressBar';
import { AfterDownload, type AfterDownloadSteps } from './AfterDownload';
import { EmptyPicture, type EmptyKind } from './emptyArt';
import { FinishedArt, WelcomeArt } from './Onboarding';
import { PriorityFlow } from './PriorityFlow';
import { ReconnectScene } from './ReconnectScene';
import { TRAVEL, trip } from './scene';
import { SeedGauge, SeedRing } from './SeedRing';
import { Vessel } from './Vessel';
import { WeekBand, stretches } from './WeekBand';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

/** The system's answer to "less motion?". Most tests ask for it, so a picture stands on its still frame. */
function reducedMotion(reduced: boolean) {
  vi.stubGlobal('matchMedia', () => ({ matches: reduced, addEventListener() {}, removeEventListener() {} }));
}

beforeEach(() => {
  reducedMotion(true);
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  delete document.documentElement.dataset.motion;
  vi.unstubAllGlobals();
});

const draw = (picture: ReactNode) => act(async () => root.render(<I18nProvider>{picture}</I18nProvider>));

describe('a vessel', () => {
  /** How far down the picture the liquid's surface stands. */
  function surface(): number {
    const level = host.querySelector('g[clip-path] > g')!.getAttribute('transform')!;
    return Number(/translate\(0 ([\d.]+)\)/.exec(level)![1]);
  }

  it('stands the liquid higher the fuller it is', async () => {
    await draw(<Vessel share={0.25} label="Used" />);
    const quarter = surface();
    await draw(<Vessel share={0.75} label="Used" />);
    expect(surface()).toBeLessThan(quarter);
    // The floor is at 36 and the brim at 12.3.
    expect(surface()).toBeCloseTo(36 - 0.75 * 23.7, 1);
    expect(host.querySelector('[role="progressbar"]')!.getAttribute('aria-valuenow')).toBe('75');
  });

  it('draws a mark as a line at the level it names', async () => {
    await draw(<Vessel share={0.5} label="Used" marks={[{ at: 0.9, tone: 'fail', label: 'Everything stops below here' }]} />);
    const line = host.querySelector('path[stroke="var(--status-fail-solid)"]')!;
    const [, x0, y, x1] = /^M([\d.]+) ([\d.]+)H([\d.]+)$/.exec(line.getAttribute('d')!)!.map(Number);
    expect(y).toBeCloseTo(36 - 0.9 * 23.7, 1);
    // Inside the walls, which stand 13 from the middle at the brim.
    expect(x0).toBeGreaterThan(17 - 13);
    expect(x1).toBeLessThan(17 + 13);
    const words = host.querySelector<HTMLElement>('[role="img"][aria-label="Everything stops below here"]')!;
    expect(parseFloat(words.style.top)).toBeCloseTo((y / 40) * 100, 1);
  });

  it('stands with its liquid low and its rim plain when nothing says how much it holds', async () => {
    await draw(<Vessel share={null} label="Volume" />);
    expect(host.querySelector('[role="progressbar"]')).toBeNull();
    expect(host.querySelector('[role="img"]')!.getAttribute('aria-label')).toBe('Volume');
    expect(host.querySelector('.kl-vessel-full')).toBeNull();
    expect(host.querySelector('[stroke-dasharray]')).toBeNull();
  });

  it('stands as a bucket seen a little from above, with a rim and a handle and no line for full', async () => {
    await draw(<Vessel share={0.5} label="Used" />);
    expect(host.querySelector('.kl-vessel-rim')).not.toBeNull();
    expect(host.querySelector('.kl-vessel-handle')).not.toBeNull();
    expect(host.querySelector('.kl-vessel-full')).toBeNull();
    for (const part of host.querySelectorAll('[data-part="tank"] *')) expect(part.getAttribute('stroke')).toBeNull();
    expect(host.querySelector('[stroke-dasharray]')).toBeNull();
  });

  it('says it is full by its rim once the liquid reaches it', async () => {
    await draw(<Vessel share={0.99} label="Used" />);
    expect(host.querySelector('svg.kl-vessel-full')).not.toBeNull();
  });

  it("keeps its liquid sloshing through the stylesheet's motion dials rather than a loop of its own", async () => {
    await draw(<Vessel share={0.5} label="Used" />);
    const liquid = host.querySelector('g[clip-path] .glim-slosh')!;
    expect(liquid.previousElementSibling!.getAttribute('class')).toBe('glim-slosh-back');
    expect(liquid.querySelectorAll('.glim-slosh-crest-left')).toHaveLength(1);
    expect(liquid.querySelectorAll('.glim-slosh-crest-right')).toHaveLength(1);
    expect(liquid.querySelectorAll('.glim-slosh-hump')).toHaveLength(1);
    expect(liquid.querySelector('animateTransform')).toBeNull();
  });

  it('gives the stylesheet the depth its bubbles rise through', async () => {
    await draw(<Vessel share={0.5} label="Used" />);
    const svg = host.querySelector<SVGSVGElement>('svg')!;
    expect(Number(svg.style.getPropertyValue('--liquid-depth'))).toBeCloseTo(0.5 * 23.7, 1);
    await draw(<Vessel share={null} label="Volume" />);
    expect(Number(svg.style.getPropertyValue('--liquid-depth'))).toBeGreaterThan(0);
  });

  it('lets bubbles rise and some of them pop with a ring and three droplets', async () => {
    await draw(<Vessel share={0.5} label="Used" />);
    const level = host.querySelector('g[clip-path] > g')!;
    // The stylesheet times bubbles and pops by their place, so each kind stands
    // alone in its group.
    const bubbles = level.querySelectorAll('.glim-slosh-bubble');
    expect(bubbles).toHaveLength(3);
    expect(new Set([...bubbles].map((b) => b.parentElement))).toHaveProperty('size', 1);
    const pops = level.querySelectorAll('.glim-slosh-pop');
    expect(pops).toHaveLength(3);
    expect(new Set([...pops].map((p) => p.parentElement))).toHaveProperty('size', 1);
    for (const pop of pops) {
      const parts = [...pop.children].map((c) => c.getAttribute('class'));
      expect(parts).toEqual([
        'glim-slosh-pop-bubble',
        'glim-slosh-pop-ring',
        'glim-slosh-pop-drop',
        'glim-slosh-pop-drop',
        'glim-slosh-pop-drop',
      ]);
    }
  });
});

describe('an empty picture', () => {
  it('stands its thing on nothing that reads as a line under it', async () => {
    for (const kind of ['downloads', 'collector', 'search', 'router'] as EmptyKind[]) {
      await draw(<EmptyPicture kind={kind} />);
      expect(host.querySelector('[data-part="plinth"]')).toBeNull();
    }
  });

  it('draws the plug without a cable running along the floor', async () => {
    await draw(<EmptyPicture kind="plug" />);
    expect(host.querySelector('[data-kit="plug-body"]')).not.toBeNull();
    expect(host.querySelector('[data-kit="plug-cable"]')).toBeNull();
  });
});

describe('a bar that shows a level', () => {
  it('ends its fill in a liquid surface and draws no front edge', async () => {
    await draw(<ProgressBar active level percent={40} />);
    const fill = host.querySelector<HTMLElement>('.kl-bar-fill')!;
    expect(fill.classList.contains('glim-slosh-edge')).toBe(true);
    expect(host.querySelector('.kl-bar-edge')).toBeNull();
  });

  it('carries the bubbles that pop past its end inside the fill', async () => {
    await draw(<ProgressBar active level percent={40} />);
    const pops = host.querySelectorAll('.glim-slosh-pop-bar');
    expect(pops).toHaveLength(2);
    for (const pop of pops) expect(pop.parentElement!.classList.contains('glim-slosh-edge')).toBe(true);
  });

  it('shows no surface while it is empty', async () => {
    await draw(<ProgressBar active level percent={0} />);
    expect(host.querySelector('.glim-slosh-edge')).toBeNull();
    expect(host.querySelector('.glim-slosh-pop-bar')).toBeNull();
  });

  it('leaves a transfer its pulsing edge', async () => {
    await draw(<ProgressBar active moving percent={40} />);
    expect(host.querySelector('.glim-slosh-edge')).toBeNull();
    expect(host.querySelector('.glim-slosh-pop-bar')).toBeNull();
    expect(host.querySelector('.kl-bar-edge-live')).not.toBeNull();
  });
});

describe('a target folder', () => {
  const GB = 1e9;
  const folder = (free: number): DiskVolume =>
    ({
      dir: '/downloads',
      measured: '/downloads',
      exists: true,
      known: true,
      free,
      used: 100 * GB - free,
      total: 100 * GB,
      queued: 0,
      tasks: 0,
      role: 'downloads',
    }) as DiskVolume;
  const floors = { diskLowSpace: 20 * GB, diskCriticalSpace: 5 * GB } as Settings;

  it('carries both floors as lines on its vessel, the stop floor above the start floor', async () => {
    await draw(<DiskVolumeRow v={folder(60 * GB)} cfg={floors} />);
    const top = (label: string) =>
      parseFloat(host.querySelector<HTMLElement>(`[role="img"][aria-label="${label}"]`)!.style.top);
    expect(top('Everything stops below here')).toBeLessThan(top('Nothing new starts below here'));
    expect(host.querySelector('[role="progressbar"]')!.getAttribute('aria-valuenow')).toBe('40');
  });

  it('turns the liquid red once the free space is under the stop floor', async () => {
    await draw(<DiskVolumeRow v={folder(60 * GB)} cfg={floors} />);
    const liquid = () => host.querySelector('.glim-slosh-back')!.getAttribute('fill');
    expect(liquid()).toBe('var(--accent)');
    await draw(<DiskVolumeRow v={folder(2 * GB)} cfg={floors} />);
    expect(liquid()).toBe('var(--status-fail-solid)');
  });
});

describe('the scene after a download', () => {
  const all: AfterDownloadSteps = { verify: true, repair: true, unpack: true, move: true, cleanup: true };
  const station = (id: string) => host.querySelector(`[data-station="${id}"]`)!;
  const lit = (id: string) => station(id).querySelector('[data-lit]') !== null;

  it('leaves a switched-off station grey and says it is off', async () => {
    await draw(<AfterDownload title="After a download" steps={{ ...all, verify: false, cleanup: false }} />);
    expect(station('verify').getAttribute('data-state')).toBe('off');
    expect(lit('verify')).toBe(false);
    expect(lit('cleanup')).toBe(false);
    expect(lit('unpack')).toBe(true);
    // The download itself has no switch.
    expect(lit('download')).toBe(true);
    expect(host.querySelector('svg')!.textContent).toContain('VerifyingOff');
  });

  it('reads out the steps that run', async () => {
    await draw(<AfterDownload title="After a download" steps={{ ...all, repair: false, move: false }} />);
    expect(host.querySelector('[role="img"]')!.getAttribute('aria-label')).toBe(
      'After a download: Downloading, Verifying, Unpacking, Cleaning up',
    );
  });

  it('keeps the thing at a station in its own colours and marks a done step with a green check', async () => {
    await draw(<AfterDownload title="After a download" steps={{ ...all, verify: false }} />);
    const check = station('unpack').querySelector('[data-lit]')!;
    expect(check.querySelector('.glim-art-fill-ok')).not.toBeNull();
    expect(check.querySelector('path.glim-art-stroke-cut')).not.toBeNull();
    expect(check.querySelector('svg')).toBeNull();
    expect(station('verify').querySelector('[data-lit]')).toBeNull();
  });

  it('lights a station again when its step is switched on', async () => {
    await draw(<AfterDownload title="After a download" steps={{ ...all, unpack: false }} />);
    expect(lit('unpack')).toBe(false);
    await draw(<AfterDownload title="After a download" steps={all} />);
    expect(lit('unpack')).toBe(true);
  });

  describe('with a way to a setting', () => {
    const way = (id: string) => station(id).closest<SVGGElement>('[role="link"]');
    let went: string[];
    const ways = {
      verify: { leadsTo: 'Go to "Checksum verification" under Downloads', go: () => went.push('verify') },
    };

    beforeEach(() => {
      went = [];
    });

    it('makes the station a link that says where it leads', async () => {
      await draw(<AfterDownload title="After a download" steps={all} ways={ways} />);
      expect(way('verify')!.getAttribute('aria-label')).toBe('Verifying. Go to "Checksum verification" under Downloads');
      expect(way('verify')!.getAttribute('tabindex')).toBe('0');
      // The name belongs to the link, so a click on it goes too.
      expect(way('verify')!.textContent).toContain('Verifying');
    });

    it('goes there on a click and on Enter, and on no other key', async () => {
      await draw(<AfterDownload title="After a download" steps={all} ways={ways} />);
      const key = (k: string) => way('verify')!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
      act(() => {
        way('verify')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
        key('Enter');
        key('a');
      });
      expect(went).toEqual(['verify', 'verify']);
    });

    it('leaves a station with nothing to set plain', async () => {
      await draw(<AfterDownload title="After a download" steps={all} ways={ways} />);
      expect(way('download')).toBeNull();
      expect(way('unpack')).toBeNull();
      expect(station('download').querySelector('.kl-station-ring')).toBeNull();
    });

    it('is a group of parts once one of them can be pressed', async () => {
      await draw(<AfterDownload title="After a download" steps={all} ways={ways} />);
      expect(host.querySelector('svg')!.getAttribute('role')).toBe('group');
      expect(host.querySelector('svg')!.getAttribute('aria-label')).toContain('After a download');
    });
  });
});

describe('a trip', () => {
  const points: [number, number][] = [
    [0, 0],
    [70, 0],
    [210, 0],
  ];

  it('moves at one speed, so a leg twice as long takes twice as long', () => {
    const { dur, stops } = trip(points, () => 0);
    const first = (stops[1].arrive - stops[0].leave) * dur;
    const second = (stops[2].arrive - stops[1].leave) * dur;
    expect(first).toBeCloseTo(70 / TRAVEL, 5);
    expect(second).toBeCloseTo(2 * first, 5);
  });

  it('passes a point nothing rests at without stopping', () => {
    const { stops } = trip(points, (i) => (i === 2 ? 1 : 0));
    expect(stops[1].leave).toBe(stops[1].arrive);
    expect(stops[2].leave).toBeGreaterThan(stops[2].arrive);
  });
});

describe('the priority flow', () => {
  const backends = [
    { id: 'realdebrid', name: 'Real-Debrid' },
    { id: 'ytdlp', name: 'yt-dlp' },
    { id: 'direct', name: 'Direct download' },
  ];
  const names = () => [...host.querySelectorAll('foreignObject')].map((f) => f.textContent);

  it('stands the backends in the order they are asked', async () => {
    await draw(<PriorityFlow backends={backends} label="Priority order" />);
    expect(names()).toEqual(['Real-Debrid', 'yt-dlp', 'Direct download']);
    expect(host.querySelector('[role="img"]')!.getAttribute('aria-label')).toBe(
      'Priority order: 1. Real-Debrid, 2. yt-dlp, 3. Direct download',
    );
  });

  it('follows a new order', async () => {
    await draw(<PriorityFlow backends={backends} label="Priority order" />);
    await draw(<PriorityFlow backends={[backends[2], backends[0], backends[1]]} label="Priority order" />);
    expect(names()).toEqual(['Direct download', 'Real-Debrid', 'yt-dlp']);
  });
});

describe('the priority order card', () => {
  const reply = (body: unknown) =>
    new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
  let saved: unknown[];

  beforeEach(() => {
    saved = [];
    vi.stubGlobal(
      'WebSocket',
      class {
        readyState = 0;
        send() {}
        close() {}
      },
    );
    const unobserved = class {
      observe() {}
      disconnect() {}
    };
    vi.stubGlobal('IntersectionObserver', unobserved);
    vi.stubGlobal('ResizeObserver', unobserved);
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/resolvers/priority' && init?.method === 'POST') {
          const { order } = JSON.parse(String(init.body)) as { order: string[] };
          saved.push(order);
          return reply(order.map((id, i) => ({ id, prio: order.length - i })));
        }
        if (url === '/api/resolvers/priority') {
          return reply([
            { id: 'torbox', prio: 3 },
            { id: 'ytdlp', prio: 2 },
            { id: 'direct', prio: 1 },
          ]);
        }
        if (url === '/api/settings') return reply({ premiumOnly: false });
        if (url.startsWith('/api/uistate')) return reply({});
        if (url === '/api/features') return reply({ modules: [], pages: [] });
        return reply([]);
      }),
    );
  });

  const showCard = () =>
    draw(
      <ToastProvider>
        <MemoryRouter>
          <Accounts />
        </MemoryRouter>
      </ToastProvider>,
    );
  const order = () => [...host.querySelectorAll('[data-ladder-id]')].map((row) => row.getAttribute('data-ladder-id'));
  const row = (id: string) => host.querySelector<HTMLElement>(`[data-ladder-id="${id}"]`)!;
  const pointer = (type: string, target: EventTarget, y: number) =>
    target.dispatchEvent(
      new PointerEvent(type, { bubbles: true, button: 0, isPrimary: true, pointerId: 1, pointerType: 'mouse', clientY: y }),
    );

  it('draws only the picture, with the names beside its stations as the rows to order', async () => {
    await showCard();
    expect(host.querySelector('[aria-label="View"]')).toBeNull();
    const list = host.querySelector('ol[aria-label="Download priority order"]')!;
    expect(list.parentElement!.querySelector(':scope > svg')!.getAttribute('aria-hidden')).toBe('true');
    expect(order()).toEqual(['torbox', 'ytdlp', 'direct']);
    expect(host.textContent).toContain('Automatic');
  });

  it('keeps how to move a name in the (i) of its title', async () => {
    await showCard();
    const card = host.querySelector('[data-new="priority-flow"]')!;
    expect(card.textContent).not.toContain('Drag a name to move it.');
    await act(async () => card.querySelector('.glim-info-icon')!.dispatchEvent(new MouseEvent('mouseover', { bubbles: true })));
    expect(document.body.textContent).toContain('Drag a name to move it.');
  });

  it('saves the order a row is dragged into', async () => {
    await showCard();
    // The first move lifts the row, the next carries it below the others.
    await act(async () => pointer('pointerdown', row('torbox'), 0));
    await act(async () => pointer('pointermove', document, 40));
    await act(async () => pointer('pointermove', document, 120));
    await act(async () => pointer('pointerup', document, 120));
    expect(saved).toEqual([['ytdlp', 'direct', 'torbox']]);
  });

  it('moves a row with the arrow keys on its grip', async () => {
    await showCard();
    const grip = row('ytdlp').querySelector('button')!;
    await act(async () => {
      grip.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'ArrowUp' }));
    });
    expect(saved).toEqual([['ytdlp', 'torbox', 'direct']]);
    expect(order()).toEqual(['ytdlp', 'torbox', 'direct']);
  });
});

describe('the week band', () => {
  const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  // A Wednesday at noon.
  const now = new Date(2026, 9, 7, 12, 0);
  const band = (entries: Parameters<typeof WeekBand>[0]['entries'], quiet = false) => (
    <WeekBand entries={entries} dayLabels={days} now={now} nowLabel="12:00" quiet={quiet} label="Schedules" />
  );
  const lane = (day: number) => host.querySelector(`[data-day="${day}"]`)!;

  it('carries a window past midnight into the next day', () => {
    const night = stretches([{ days: [1], start: '22:00', end: '06:00', action: 'pause' }]);
    expect(night.map(({ day, from, to }) => [day, from, to])).toEqual([
      [1, 22 * 60, 24 * 60],
      [2, 0, 6 * 60],
    ]);
  });

  it('draws no stretch for a row that starts the link collector at a moment', () => {
    expect(stretches([{ days: [1], start: '02:00', end: '06:00', action: 'confirm' }])).toEqual([]);
  });

  it('keeps two schedules that overlap on lines of their own', () => {
    const both = stretches([
      { days: [1], start: '08:00', end: '12:00', action: 'pause' },
      { days: [1], start: '10:00', end: '14:00', action: 'limit' },
      { days: [1], start: '13:00', end: '15:00', action: 'resume' },
    ]);
    expect(both.map((s) => s.track)).toEqual([0, 1, 0]);
  });

  it('draws each schedule on the days it was given, over its hours and in its action', async () => {
    await draw(
      band([
        { days: [1, 3], start: '06:00', end: '12:00', action: 'pause' },
        { days: [6], start: '00:00', end: '18:00', action: 'limit' },
      ]),
    );
    const monday = lane(1).querySelector<HTMLElement>('[data-entry="0"]')!;
    expect(monday.getAttribute('data-action')).toBe('pause');
    expect(parseFloat(monday.style.insetInlineStart)).toBe(25);
    expect(parseFloat(monday.style.width)).toBe(25);
    expect(lane(3).querySelector('[data-entry="0"]')).not.toBeNull();
    expect(lane(2).querySelector('[data-entry]')).toBeNull();
    expect(lane(6).querySelector('[data-entry="1"]')!.getAttribute('data-action')).toBe('limit');
    expect(host.querySelectorAll('[data-entry]')).toHaveLength(3);
  });

  it('marks the present moment on today and on no other day', async () => {
    await draw(band([]));
    const needle = lane(3).querySelector<HTMLElement>('[data-now]')!;
    expect(parseFloat(needle.style.insetInlineStart)).toBe(50);
    expect(needle.textContent).toBe('12:00');
    expect(host.querySelectorAll('[data-now]')).toHaveLength(1);
  });

  it('draws a schedule that is switched off faintly', async () => {
    await draw(
      band([
        { days: [1], start: '06:00', end: '12:00', action: 'pause', disabled: true },
        { days: [2], start: '06:00', end: '12:00', action: 'pause' },
      ]),
    );
    expect(lane(1).querySelector('[data-entry]')!.className).toContain('opacity-40');
    expect(lane(2).querySelector('[data-entry]')!.className).not.toContain('opacity-40');
  });
});

describe('the reconnect scene', () => {
  const glyph = <IconPlay width={16} height={16} />;

  it('stands grey, with no address, while reconnect is off', async () => {
    await draw(<ReconnectScene method="none" glyph={undefined} off />);
    const scene = host.querySelector('[role="img"]')!;
    expect(scene.getAttribute('data-state')).toBe('off');
    expect(scene.getAttribute('aria-label')).toContain('Reconnect is off');
    expect(scene.querySelector('[stroke="var(--accent-glyph)"]')).toBeNull();
    expect(scene.textContent).not.toContain('address');
  });

  it('holds a new address once a method is chosen', async () => {
    await draw(<ReconnectScene method="command" glyph={glyph} off={false} />);
    const scene = host.querySelector('[role="img"]')!;
    expect(scene.getAttribute('data-state')).toBe('on');
    expect(scene.querySelector('[stroke="var(--accent-glyph)"]')).not.toBeNull();
    expect(scene.textContent).toContain('New address');
  });

  it('shows the address the last run came back with', async () => {
    await draw(<ReconnectScene method="command" glyph={glyph} off={false} from="198.51.100.7" to="203.0.113.9" />);
    expect(host.textContent).toContain('203.0.113.9');
    expect(host.textContent).not.toContain('New address');
  });
});

describe('the seed ring', () => {
  const around = 2 * Math.PI * 27;
  const arc = () => host.querySelector('circle[stroke-linecap="round"]');
  const drawn = () => Number(arc()!.getAttribute('stroke-dasharray')!.split(' ')[0]);

  it('closes by the share of the target that is seeded', async () => {
    await draw(<SeedRing ratio={0.5} target={2} label="Ratio" />);
    expect(drawn()).toBeCloseTo(around / 4, 1);
    expect(arc()!.getAttribute('stroke')).toBe('var(--accent-glyph)');
    expect(host.querySelector('text')!.textContent).toBe('0.50');
  });

  it('is closed and green once the target is reached', async () => {
    await draw(<SeedRing ratio={2.4} target={2} label="Ratio" />);
    expect(drawn()).toBeCloseTo(around, 1);
    expect(arc()!.getAttribute('stroke')).toBe('var(--status-ok-solid)');
  });

  it('stays an open track when no target is set', async () => {
    await draw(<SeedGauge ratio={1.2} target={0} />);
    expect(arc()).toBeNull();
    expect(host.querySelector('[role="progressbar"]')).toBeNull();
    expect(host.textContent).toContain('No seed target');
  });

  it('names the target it measures against', async () => {
    await draw(<SeedGauge ratio={1.2} target={2} />);
    expect(host.textContent).toContain('Target 2.00');
  });
});

describe('the motion gate', () => {
  const steps: AfterDownloadSteps = { verify: true, repair: false, unpack: true, move: false, cleanup: true };
  const moving = () => host.querySelectorAll('animate, animateMotion, animateTransform').length;

  let paused: number;
  let restarts: number;
  let comeIntoView: () => void;

  beforeEach(() => {
    paused = 0;
    restarts = 0;
    comeIntoView = () => {};
    // jsdom has no SMIL clock.
    Object.assign(SVGSVGElement.prototype, {
      pauseAnimations: () => void paused++,
      unpauseAnimations: () => {},
      setCurrentTime: (at: number) => void (at === 0 && restarts++),
    });
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(seen: (entries: { isIntersecting: boolean }[]) => void) {
          comeIntoView = () => seen([{ isIntersecting: true }]);
        }
        observe() {}
        disconnect() {}
      },
    );
  });

  it('shows a still frame when the system asks for less motion', async () => {
    await draw(<AfterDownload title="After a download" steps={steps} />);
    expect(moving()).toBe(0);
    expect(paused).toBe(0);
  });

  it('shows a still frame at the motion level off, and moves again when the level is raised', async () => {
    reducedMotion(false);
    document.documentElement.dataset.motion = 'off';
    await draw(<Vessel share={0.5} label="Used" />);
    expect(moving()).toBe(0);

    await act(async () => {
      document.documentElement.dataset.motion = 'subtle';
      await Promise.resolve();
    });
    expect(moving()).toBeGreaterThan(0);
  });

  it('starts a scene over once it is on screen, never pausing it meanwhile', async () => {
    reducedMotion(false);
    await draw(<SeedRing ratio={1} target={2} label="Ratio" />);
    expect(moving()).toBeGreaterThan(0);
    expect([paused, restarts]).toEqual([0, 1]);
    comeIntoView();
    expect(restarts).toBe(2);
  });

  it('sends the request to the router with the glyph of the chosen method', async () => {
    reducedMotion(false);
    await draw(<ReconnectScene method="command" glyph={<IconPlay width={16} height={16} data-method="command" />} off={false} />);
    const request = host.querySelector('[data-method="command"]')!;
    expect(request.closest('g[opacity="0"]')!.querySelector('animateMotion')).not.toBeNull();
    // While the scene plays, the old address is on the line first.
    expect(host.textContent).toContain('Old address');
  });

  it('gives a station that is off no answer and no stop', async () => {
    reducedMotion(false);
    await draw(<AfterDownload title="After a download" steps={steps} />);
    const row = host.querySelector('svg')!;
    expect(row.querySelector('[data-station="repair"]')!.querySelectorAll('animate, animateTransform')).toHaveLength(0);
    expect(row.querySelector('[data-station="verify"]')!.querySelectorAll('animate, animateTransform').length).toBeGreaterThan(0);
  });
});

describe('the pictures of the first-run tour', () => {
  it('welcomes with the knight between the hoster and the folder, without a seal', async () => {
    await draw(<WelcomeArt label="Welcome" />);
    const svg = host.querySelector('svg')!;
    expect(svg.getAttribute('aria-label')).toBe('Welcome');
    expect(svg.querySelector('[data-part="knight"] image')).not.toBeNull();
    expect(svg.querySelector('[data-part="cloud"]')).not.toBeNull();
    expect(svg.querySelector('[data-part="seal"]')).toBeNull();
  });

  it('closes with the green seal at the knight', async () => {
    await draw(<FinishedArt label="All set" />);
    const svg = host.querySelector('svg')!;
    expect(svg.getAttribute('aria-label')).toBe('All set');
    expect(svg.querySelector('[data-part="seal"]')).not.toBeNull();
    expect(svg.querySelector('[data-part="card"]')).not.toBeNull();
  });

  it('draws no animation of its own, so only the motion engine moves it', async () => {
    await draw(<WelcomeArt label="Welcome" />);
    expect(host.querySelectorAll('animate, animateTransform, animateMotion')).toHaveLength(0);
  });
});
