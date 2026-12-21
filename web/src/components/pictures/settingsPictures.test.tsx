// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { HealthReport, Settings } from '../../lib/api';
import { I18nProvider } from '../../lib/i18n';
import { ToastProvider } from '../../lib/toast';
import { SettingsProvider, type SettingsDraft } from '../../pages/settings/context';
import { StateCard } from '../../pages/settings/health/StateCard';
import { Rules } from '../../pages/settings/Rules';
import type { LinkReport, Rule } from '../RuleEditor';
import { ENTRY, LANE } from './lane';
import { PriorityFlow } from './PriorityFlow';
import { Pulse, type PulseCheck } from './Pulse';
import { RuleSwitch, wayOf, type Landing } from './RuleSwitch';
import { TrackMerge, type MediaTrack } from './TrackMerge';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

/** The system's answer to "less motion?". Most tests ask for it, so a picture stands on its still frame. */
function reducedMotion(reduced: boolean) {
  vi.stubGlobal('matchMedia', () => ({ matches: reduced, addEventListener() {}, removeEventListener() {} }));
}

/** A picture that may move asks the stage to hold it until it is on screen, which jsdom cannot answer. */
function letMove() {
  reducedMotion(false);
  Object.assign(SVGSVGElement.prototype, { pauseAnimations() {}, unpauseAnimations() {}, setCurrentTime() {} });
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      observe() {}
      disconnect() {}
    },
  );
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
  vi.unstubAllGlobals();
});

const draw = (picture: ReactNode) => act(async () => root.render(<I18nProvider>{picture}</I18nProvider>));
const label = () => host.querySelector('svg')!.getAttribute('aria-label');
const moving = (el: Element) => el.querySelectorAll('animate, animateMotion, animateTransform').length;

describe('the way of a link through the rules', () => {
  const rule = (reject = false): Rule => ({ name: '', conditions: [], action: reject ? { reject: true } : {} });
  const link = (matched: number[], rejected = false): LinkReport => ({
    url: 'https://example.org/a.mkv',
    filename: 'a.mkv',
    matched,
    effect: {},
    verdict: { rejected },
    result: { package: '', filename: 'a.mkv' },
  });

  it('runs past every rule while the list does not stop at a match', () => {
    expect(wayOf(link([0, 2]), [rule(), rule(), rule()], false, 'packagizer')).toEqual({
      matched: [0, 2],
      ends: -1,
      rejected: false,
    });
  });

  it('ends at the first match when the list stops there', () => {
    expect(wayOf(link([1]), [rule(), rule(), rule()], true, 'packagizer')).toEqual({
      matched: [1],
      ends: 1,
      rejected: false,
    });
  });

  it('ends at the first matching rule that rejects, whatever matches below it', () => {
    expect(wayOf(link([0, 1, 2], true), [rule(), rule(true), rule(true)], false, 'filter')).toEqual({
      matched: [0, 1],
      ends: 1,
      rejected: true,
    });
  });
});

describe('the rule switch', () => {
  const rules = [{ name: 'Films' }, { name: 'Series' }, { name: 'Old rule', skipped: 'Off' }, { name: 'Everything else' }];
  const folder: Landing = { kind: 'folder', title: '/downloads/series', note: 'Category: Series' };
  const state = (i: number) => host.querySelector(`[data-rule="${i}"]`)!.getAttribute('data-state');
  const states = () => rules.map((_, i) => state(i));
  const picture = (props: Partial<Parameters<typeof RuleSwitch>[0]> = {}) => (
    <RuleSwitch
      rules={rules}
      way={null}
      landing={null}
      off={false}
      label="Rules, in the order they run"
      onOpen={() => {}}
      onRemove={() => {}}
      {...props}
    />
  );

  it('stands the rules in their order and waits while there is no sample', async () => {
    await draw(picture());
    expect(host.querySelector('svg')!.getAttribute('data-state')).toBe('waiting');
    expect(states()).toEqual(['passed', 'passed', 'off', 'passed']);
    expect(host.querySelector('[data-way]')).toBeNull();
    expect(host.querySelector('[data-landing]')!.textContent).toBe('Enter a link above to see the way it takes');
    expect(label()).toBe('Rules, in the order they run: 1. Films, 2. Series, 3. Old rule, 4. Everything else');
  });

  it('turns the link off at the rule that stops it and never asks the rules below', async () => {
    await draw(picture({ way: { matched: [1], ends: 1, rejected: false }, landing: folder }));
    expect(states()).toEqual(['passed', 'takes', 'unasked', 'unasked']);
    // Down the lane to the second rule, then onto the siding and down to the landing.
    expect(host.querySelector('[data-way]')!.getAttribute('d')).toBe('M22 20L22 64L22 100L48 118L48 214');
    expect(host.querySelector('[data-landing]')!.getAttribute('data-landing')).toBe('folder');
    expect(host.querySelector('[data-landing]')!.textContent).toBe('/downloads/seriesCategory: Series');
    expect(label()).toBe('Rules, in the order they run: Series → /downloads/series → Category: Series');
  });

  it('carries the link past every rule when none stops it, and lights each that matches', async () => {
    await draw(picture({ way: { matched: [0, 3], ends: -1, rejected: false }, landing: folder }));
    expect(states()).toEqual(['takes', 'passed', 'off', 'takes']);
    expect(host.querySelector('[data-way]')!.getAttribute('d')).toBe('M22 20L22 64L22 100L22 136L22 172L48 190L48 214');
  });

  it('lands a link no rule matched and says so', async () => {
    const landing: Landing = { kind: 'folder', title: '/downloads', note: 'No rule matched' };
    await draw(picture({ way: { matched: [], ends: -1, rejected: false }, landing }));
    expect(states()).toEqual(['passed', 'passed', 'off', 'passed']);
    expect(label()).toBe('Rules, in the order they run: No rule matched → /downloads → No rule matched');
  });

  it('lands a rejected link in red', async () => {
    const landing: Landing = { kind: 'rejected', title: 'Rejected', note: 'Too small' };
    await draw(picture({ way: { matched: [0], ends: 0, rejected: true }, landing }));
    const end = host.querySelector('[data-landing="rejected"]')!;
    expect(end.querySelector('.kl-art-fill-fail')).not.toBeNull();
    expect(end.textContent).toBe('RejectedToo small');
  });

  it('stands grey while the whole list is switched off', async () => {
    await draw(picture({ off: true, way: { matched: [0], ends: -1, rejected: false }, landing: folder }));
    expect(host.querySelector('svg')!.getAttribute('data-state')).toBe('off');
    expect(states()).toEqual(['off', 'off', 'off', 'off']);
    expect(label()).toBe('Rules, in the order they run: This list is switched off');
  });

  it('opens a rule from its name', async () => {
    const opened: number[] = [];
    await draw(picture({ onOpen: (i) => opened.push(i) }));
    await act(async () => host.querySelector<HTMLButtonElement>('[data-rule="1"] button')!.click());
    expect(opened).toEqual([1]);
  });

  it('offers to edit and remove each rule among the row actions beside its name', async () => {
    const opened: number[] = [];
    const removed: number[] = [];
    await draw(picture({ onOpen: (i) => opened.push(i), onRemove: (i) => removed.push(i) }));
    const rule = host.querySelector('[data-rule="2"]')!;
    const edit = rule.querySelector<HTMLButtonElement>('[aria-label="Edit this rule"]')!;
    const remove = rule.querySelector<HTMLButtonElement>('[aria-label="Remove this rule"]')!;
    // The row actions come in under the pointer or the focus, and stay on a touch screen.
    expect(rule.classList).toContain('glim-row');
    expect(edit.closest('.glim-row-actions')).not.toBeNull();
    expect(remove.closest('.glim-row-actions')).not.toBeNull();

    await act(async () => edit.click());
    await act(async () => remove.click());
    expect(opened).toEqual([2]);
    expect(removed).toEqual([2]);
  });

  it('offers no row actions at the landing', async () => {
    await draw(picture({ onRemove: () => {} }));
    expect(host.querySelector('[data-landing] [aria-label="Remove this rule"]')).toBeNull();
  });

  it('sends the link along its way, and only the rules that match answer', async () => {
    letMove();
    await draw(picture({ way: { matched: [1], ends: 1, rejected: false }, landing: folder }));
    expect(host.querySelector('animateMotion')!.getAttribute('path')).toBe('M22 20L22 64L22 100L48 118L48 214');
    expect(moving(host.querySelector('[data-rule="0"]')!)).toBe(0);
    expect(moving(host.querySelector('[data-rule="1"]')!)).toBeGreaterThan(0);
    expect(moving(host.querySelector('[data-rule="3"]')!)).toBe(0);
  });
});

describe('the lane under the entry link', () => {
  /** Whether the track part is masked out across the entry's square, so it never shows through the link's rings. */
  function trackClearsEntry(): boolean {
    const masked = host.querySelector('g[data-part="track"]')!.closest('g[mask]');
    if (!masked) return false;
    const id = /url\(#(.+)\)/.exec(masked.getAttribute('mask')!)![1];
    const hole = host.querySelector(`mask[id="${id}"] rect[fill="#000"]`);
    if (!hole) return false;
    const [x, y, w, h] = ['x', 'y', 'width', 'height'].map((a) => Number(hole.getAttribute(a)));
    return x <= LANE && x + w >= LANE && y <= ENTRY && y + h >= ENTRY;
  }

  it('keeps the priority order track out of the link', async () => {
    await draw(<PriorityFlow backends={[{ id: 'a', name: 'A' }]} label="Order" />);
    expect(trackClearsEntry()).toBe(true);
  });

  it('keeps the rule track out of the link', async () => {
    await draw(<RuleSwitch rules={[{ name: 'Films' }]} way={null} landing={null} off={false} label="Rules" onOpen={() => {}} onRemove={() => {}} />);
    expect(trackClearsEntry()).toBe(true);
  });
});

describe('the rules card', () => {
  const reply = (body: unknown) =>
    new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
  const packagizer = {
    rules: [
      { name: 'Films', conditions: [], action: {} },
      { name: 'Series', conditions: [], action: { category: 'series' } },
    ],
  };
  const cfg = {
    downloadDir: '/downloads',
    categories: [{ id: 'series', name: 'Series', dir: '/media/series' }],
    packagizer,
  } as unknown as Settings;
  let asked: { set: { rules: Rule[] }; links: { url: string }[] }[];
  let patched: Partial<Settings>[];

  beforeEach(() => {
    asked = [];
    patched = [];
    const unobserved = class {
      observe() {}
      disconnect() {}
    };
    vi.stubGlobal('IntersectionObserver', unobserved);
    vi.stubGlobal('ResizeObserver', unobserved);
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/rules/grammar') {
          return reply({ fields: [], operators: [], actions: [], variables: [], categories: [], limits: {} });
        }
        if (url === '/api/rules/preview') {
          const body = JSON.parse(String(init!.body));
          asked.push(body);
          const rulesOf = body.set.rules.map((r: Rule, index: number) => ({ index, name: r.name, matched: 0 }));
          const links = body.links.map((l: { url: string }) => ({
            url: l.url,
            filename: '',
            matched: [1],
            effect: { category: 'series' },
            verdict: { rejected: false },
            result: { package: '', filename: '' },
          }));
          return reply({ problems: [], rules: rulesOf, links });
        }
        if (url.startsWith('/api/uistate')) return reply({});
        return reply([]);
      }),
    );
  });

  const page = () => {
    const draft = {
      cfg,
      saved: cfg,
      patch(p: Partial<Settings>) {
        patched.push(p);
      },
      replace() {},
      dirty: false,
      async patchNow() {},
      reseed() {},
      fieldError: () => undefined,
      showRefusalsAt: () => () => {},
    } satisfies SettingsDraft;
    return (
      <ToastProvider>
        <MemoryRouter>
          <SettingsProvider draft={draft} features={{ features: { modules: [], pages: [] }, toggle: async () => {} }}>
            <Rules />
          </SettingsProvider>
        </MemoryRouter>
      </ToastProvider>
    );
  };
  const picture = () => host.querySelector('[data-new="rule-switch"]');
  /** The rows of the rule list. The categories below are rows of the same kind, without a way to duplicate one. */
  const ruleRows = () =>
    [...host.querySelectorAll('[data-new="row-window"] > li')].filter((row) => row.querySelector('[aria-label="Duplicate this rule"]'));
  /** The card remembers which of the two it shows, also from one test to the next. */
  const show = (view: 'Graphic' | 'List') =>
    act(async () =>
      [...host.querySelectorAll<HTMLElement>('[aria-label="View"] [role="tab"]')].find((tab) => tab.textContent === view)!.click(),
    );
  /** The dry run waits a quarter of a second after the last edit. */
  const dryRun = () => act(async () => void (await new Promise((done) => setTimeout(done, 320))));

  it('draws the way of the sample typed above it, with the folder and the category it lands in', async () => {
    await draw(page());
    await dryRun();
    expect(picture()!.getAttribute('data-state')).toBe('waiting');

    const field = host.querySelector<HTMLInputElement>('label input')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, 'https://example.org/s01e01.mkv');
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await dryRun();

    expect(asked[asked.length - 1].links).toEqual([expect.objectContaining({ url: 'https://example.org/s01e01.mkv' })]);
    expect(picture()!.getAttribute('data-state')).toBe('going');
    expect(picture()!.querySelector('[data-rule="1"]')!.getAttribute('data-state')).toBe('takes');
    expect(picture()!.querySelector('[data-landing]')!.textContent).toBe('/media/seriesCategory: Series');
  });

  it('keeps the list with its switches and buttons behind the selector', async () => {
    await draw(page());
    await dryRun();
    expect(ruleRows()).toHaveLength(0);

    await show('List');
    expect(picture()).toBeNull();
    const rows = ruleRows();
    expect(rows).toHaveLength(2);
    expect([...rows[0].querySelectorAll('button[aria-label]')].map((b) => b.getAttribute('aria-label'))).toEqual([
      'This rule runs',
      'Move up',
      'Move down',
      'Duplicate this rule',
      'Remove this rule',
    ]);
  });

  it('opens a rule in its window from the picture', async () => {
    await draw(page());
    await dryRun();
    await show('Graphic');
    await act(async () => picture()!.querySelector<HTMLButtonElement>('[data-rule="1"] button')!.click());
    expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Series');
  });

  it('opens a rule in the list view\'s window from the picture\'s pencil', async () => {
    await draw(page());
    await dryRun();
    await show('Graphic');
    await act(async () => picture()!.querySelector<HTMLButtonElement>('[data-rule="1"] [aria-label="Edit this rule"]')!.click());
    expect(document.querySelector('[role="dialog"] h2')!.textContent).toContain('Series');
  });

  it('removes a rule from the picture the way the list does', async () => {
    await draw(page());
    await dryRun();
    await show('Graphic');
    await act(async () => picture()!.querySelector<HTMLButtonElement>('[data-rule="0"] [aria-label="Remove this rule"]')!.click());
    expect(patched[patched.length - 1]).toEqual({ packagizer: { rules: [packagizer.rules[1]] } });
  });

  it('names the stop switch at the start of its row, with the switch after it', async () => {
    await draw(page());
    await dryRun();
    const name = host.querySelector('[data-glim-label="Stop at the first matching rule"]')!;
    const toggle = name.parentElement!.querySelector<HTMLButtonElement>('[role="switch"]')!;
    expect(name.compareDocumentPosition(toggle) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    await act(async () => toggle.click());
    expect(patched[patched.length - 1]).toEqual({ packagizer: { ...packagizer, stopAfterMatch: true } });
  });
});

describe('the tracks of a video', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        disconnect() {}
      },
    );
  });

  const tracks: MediaTrack[] = [
    { id: 'video', name: 'Video', value: 'Up to 1080p' },
    { id: 'audio', name: 'Audio', value: 'Best available' },
    { id: 'subtitle', name: 'Subtitles', value: 'en,de' },
  ];
  const track = (id: string) => host.querySelector(`[data-track="${id}"]`)!;
  const picture = (list = tracks, filename = '%(title)s.%(ext)s', more = {}) => (
    <TrackMerge tracks={list} extension="mkv" filename={filename} label="Quality" {...more} />
  );

  it('says what each track takes and what file comes out', async () => {
    await draw(picture());
    expect(label()).toBe('Quality: Video Up to 1080p, Audio Best available, Subtitles en,de, mkv, %(title)s.%(ext)s');
    expect(track('video').textContent).toBe('VideoUp to 1080p');
    expect(host.querySelector('[data-file]')!.getAttribute('data-file')).toBe('mkv');
    expect(host.querySelector('[data-extension]')!.textContent).toBe('mkv');
    expect(host.querySelector('[data-filename]')!.textContent).toBe('%(title)s.%(ext)s');
  });

  it('runs every track into the file', async () => {
    await draw(picture());
    const ways = tracks.map((tr) => track(tr.id).querySelector('path')!.getAttribute('d'));
    expect(ways).toEqual(['M24 104L78 44H244L288 104', 'M24 104L78 104H244L288 104', 'M24 104L78 164H244L288 104']);
    expect(track('subtitle').querySelector('.glim-art-fill-accent')).not.toBeNull();
  });

  it('lays itself out at the width of its card and keeps the file at the far end', async () => {
    const width = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(900);
    await draw(picture());
    expect(host.querySelector('svg')!.getAttribute('viewBox')).toMatch(/^0 0 900 /);
    expect(host.querySelector('[data-file]')!.getAttribute('transform')).toBe('translate(868 104)');
    width.mockRestore();
  });

  it('draws the files the chapters become and a sidecar beside the file, and says so', async () => {
    await draw(picture(tracks, '%(title)s.%(ext)s', { split: 'One more file per chapter', sidecar: 'nfo' }));
    expect(host.querySelector('[data-split]')).not.toBeNull();
    expect(host.querySelector('[data-sidecar="nfo"]')).not.toBeNull();
    expect(label()).toBe(
      'Quality: Video Up to 1080p, Audio Best available, Subtitles en,de, mkv, nfo, %(title)s.%(ext)s, One more file per chapter',
    );
  });

  it('gives the file and every track a rainbow position of its own', async () => {
    await draw(picture());
    const hues = [...host.querySelectorAll<SVGGElement>('.kl-pic-hue')].map((g) => g.style.getPropertyValue('--item-hue'));
    expect(hues).toHaveLength(tracks.length + 1);
    expect(new Set(hues).size).toBe(hues.length);
  });

  it('shows the output template as it is set', async () => {
    await draw(picture(tracks, '%(uploader)s/%(title)s.%(ext)s'));
    expect(host.querySelector('[data-filename]')!.textContent).toBe('%(uploader)s/%(title)s.%(ext)s');
  });

  it('ends every track that is a file in a file of its own when nothing is merged', async () => {
    const all: MediaTrack[] = [...tracks, { id: 'metadata', name: 'Tags', value: 'Title' }];
    await draw(picture(all, '%(title)s.%(ext)s', { apart: 'each in a file of its own' }));
    expect(host.querySelector('[data-file]')!.getAttribute('data-file')).toBe('video');
    expect([...host.querySelectorAll('[data-apart]')].map((g) => g.getAttribute('data-apart'))).toEqual(['audio', 'subtitle']);
    const ways = all.map((tr) => track(tr.id).querySelector('path')!.getAttribute('d'));
    // Each file on its own line, and the tags into the video's.
    expect(ways).toEqual(['M24 134L78 44H244L288 44', 'M24 134L78 104H244L288 104', 'M24 134L78 164H244L288 164', 'M24 134L78 224H244L288 44']);
    expect(label()).toBe(
      'Quality: Video Up to 1080p, Audio Best available, Subtitles en,de, Tags Title, each in a file of its own, %(title)s.%(ext)s',
    );
  });

  it('sends one parcel per track', async () => {
    letMove();
    await draw(picture());
    expect(host.querySelectorAll('animateMotion')).toHaveLength(tracks.length);
  });
});

describe('the pulse of the self-test', () => {
  const checks = (...statuses: PulseCheck['status'][]): PulseCheck[] =>
    statuses.map((status, i) => ({ id: `check${i}`, name: `Check ${i + 1}`, status, word: status === 'pending' ? 'Waiting' : status }));
  /** The wide arrangement, which stands first. */
  const row = () => host.querySelector('svg')!;
  const bead = (i: number) => row().querySelector(`[data-check="check${i}"]`)!;
  const fill = (i: number) => bead(i).querySelector('circle')!.getAttribute('class');

  it('gives each bead the colour of its answer', async () => {
    await draw(<Pulse checks={checks('pass', 'warn', 'fail', 'unknown', 'skipped')} running={false} label="Self-test" />);
    expect([0, 1, 2, 3, 4].map(fill)).toEqual([
      'glim-art-fill-ok-shade',
      'kl-art-fill-warn-shade',
      'kl-art-fill-fail-shade',
      'kl-art-fill-info-shade',
      'kl-art-place',
    ]);
    expect(row().getAttribute('aria-label')).toBe(
      'Self-test: Check 1 pass, Check 2 warn, Check 3 fail, Check 4 unknown, Check 5 skipped',
    );
  });

  it('shows the whole line in colour at rest', async () => {
    await draw(<Pulse checks={checks('pass', 'pass', 'fail')} running={false} label="Self-test" />);
    expect(host.firstElementChild!.getAttribute('data-state')).toBe('rest');
    expect(row().querySelector('[data-done]')!.getAttribute('data-done')).toBe('2');
    expect(row().querySelector('[data-beat]')).toBeNull();
  });

  it('marks the check that is being made, and colours the line as far as the test has come', async () => {
    await draw(<Pulse checks={checks('pass', 'pending', 'pending')} running label="Self-test" />);
    expect(host.firstElementChild!.getAttribute('data-state')).toBe('running');
    expect(bead(1).querySelector('[data-beat-ring]')).not.toBeNull();
    expect(bead(2).querySelector('[data-beat-ring]')).toBeNull();
    expect(row().querySelector('[data-done]')!.getAttribute('data-done')).toBe('1');
  });

  it('stands still, with no beat, when the system asks for less motion', async () => {
    await draw(<Pulse checks={checks('pass', 'pending')} running label="Self-test" />);
    expect(moving(host)).toBe(0);
  });

  it('moves the beat from the bead it stood on to the next check without an answer', async () => {
    letMove();
    await draw(<Pulse checks={checks('pending', 'pending', 'pending')} running label="Self-test" />);
    expect(row().querySelector('[data-beat]')!.getAttribute('data-beat')).toBe('0');
    // It starts on the first bead, so nothing travels yet.
    expect(row().querySelector('animateMotion')).toBeNull();

    await draw(<Pulse checks={checks('pass', 'fail', 'pending')} running label="Self-test" />);
    expect(row().querySelector('[data-beat]')!.getAttribute('data-beat')).toBe('2');
    const way = row().querySelector('animateMotion')!.getAttribute('path')!;
    expect(way.startsWith('M44 30L')).toBe(true);
    expect(way.endsWith('L220 30')).toBe(true);
    expect(fill(1)).toBe('kl-art-fill-fail-shade');
  });

  it('lets the beat go when the run has finished', async () => {
    letMove();
    await draw(<Pulse checks={checks('pass', 'pending')} running label="Self-test" />);
    expect(row().querySelector('[data-beat]')).not.toBeNull();
    await draw(<Pulse checks={checks('pass', 'pass')} running={false} label="Self-test" />);
    expect(row().querySelector('[data-beat]')).toBeNull();
    expect(moving(host)).toBe(0);
  });
});

describe('the pictures on their pages', () => {
  const reply = (body: unknown, status = 200) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  let answers: Record<string, () => unknown>;

  beforeEach(() => {
    answers = {};
    const unobserved = class {
      observe() {}
      disconnect() {}
    };
    vi.stubGlobal('IntersectionObserver', unobserved);
    vi.stubGlobal('ResizeObserver', unobserved);
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const answer = answers[`${init?.method ?? 'GET'} ${url}`];
        if (answer) return reply(answer());
        if (url.startsWith('/api/uistate')) return reply({});
        return reply({}, 404);
      }),
    );
  });

  const on = (cfg: object, modules: object[], page: ReactNode) => {
    const draft = {
      cfg: cfg as Settings,
      saved: cfg as Settings,
      patch() {},
      replace() {},
      dirty: false,
      async patchNow() {},
      reseed() {},
      fieldError: () => undefined,
      showRefusalsAt: () => () => {},
    } satisfies SettingsDraft;
    return (
      <ToastProvider>
        <MemoryRouter>
          <SettingsProvider draft={draft} features={{ features: { modules, pages: [] } as never, toggle: async () => {} }}>
            {page}
          </SettingsProvider>
        </MemoryRouter>
      </ToastProvider>
    );
  };
  const settle = () => act(async () => void (await new Promise((done) => setTimeout(done, 0))));

  describe('the self-test on the health card', () => {
    const result = (id: string, status: string) => ({ id, status, code: `${id}.ok`, at: '2026-10-01T10:00:00Z' });
    const bead = (id: string) => host.querySelector(`[data-check="${id}"]`);

    it('says so when the instance was never tested', async () => {
      answers['GET /api/selftest'] = () => ({ id: '', startedAt: '0001-01-01T00:00:00Z', planned: [], results: [] });
      await draw(on({}, [], <StateCard hue={1} report={{ subsystems: [] } as unknown as HealthReport} failed={false} />));
      await settle();
      expect(host.textContent).toContain('Not run yet.');
      expect(host.querySelector('[data-new="selftest-pulse"]')).toBeNull();
    });

    it('shows the last run at rest, a bead per check that was planned', async () => {
      answers['GET /api/selftest'] = () => ({
        id: 'a',
        startedAt: '2026-10-01T10:00:00Z',
        finishedAt: '2026-10-01T10:00:05Z',
        planned: ['folders', 'ytdlp', 'relay'],
        results: [result('folders', 'pass'), result('ytdlp', 'fail'), result('relay', 'skipped')],
      });
      await draw(on({}, [], <StateCard hue={1} report={{ subsystems: [] } as unknown as HealthReport} failed={false} />));
      await settle();
      expect(host.querySelector('[data-new="selftest-pulse"]')!.getAttribute('data-state')).toBe('rest');
      expect(['folders', 'ytdlp', 'relay'].map((id) => bead(id)!.getAttribute('data-status'))).toEqual(['pass', 'fail', 'skipped']);
      expect(host.querySelector('svg[role="img"]')!.getAttribute('aria-label')).toBe(
        'Self-test: Download and working folder Fine, yt-dlp Broken, Relay Not set up',
      );
    });

    it('starts a run and waits on its first check', async () => {
      answers['GET /api/selftest'] = () => ({ id: '', startedAt: '0001-01-01T00:00:00Z', planned: [], results: [] });
      answers['POST /api/selftest'] = () => ({ id: 'b', startedAt: '2026-10-01T10:00:00Z', planned: ['folders', 'ytdlp'], results: [] });
      await draw(on({}, [], <StateCard hue={1} report={{ subsystems: [] } as unknown as HealthReport} failed={false} />));
      await settle();
      const run = [...host.querySelectorAll('button')].find((b) => b.textContent === 'Run self-test')!;
      await act(async () => run.click());
      await settle();
      expect(host.querySelector('[data-new="selftest-pulse"]')!.getAttribute('data-state')).toBe('running');
      expect(bead('folders')!.getAttribute('data-status')).toBe('pending');
      expect(bead('folders')!.querySelector('[data-beat-ring]')).not.toBeNull();
    });
  });
});
