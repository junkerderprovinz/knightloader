// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { I18nProvider } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { InstanceCard } from './InstanceCard';
import { RemoteWindow } from './RemoteWindow';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const KEY = 'A'.repeat(26);
const MEMBER = 'd'.repeat(40);

let root: Root;
let host: HTMLDivElement;
let asked: string[];
// What the card's poll of the member answers, and what opening a window does.
let tasks: () => Response;
let opening: () => Response;

const answer = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  asked = [];
  tasks = () => answer([]);
  opening = () => answer({ path: `remote/${MEMBER}/${KEY}/` });
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }));
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      asked.push(url);
      return url.endsWith('/window') ? opening() : tasks();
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
  localStorage.clear();
  document.documentElement.removeAttribute('data-theme');
});

const show = (node: ReactNode) => act(async () => root.render(<I18nProvider>{node}</I18nProvider>));

const card = (onOpen = () => {}) => (
  <InstanceCard entry="member:nas" name="Cellar" base={`/api/instances/${MEMBER}`} remote={MEMBER} onOpen={onOpen} />
);

const openButton = () =>
  [...host.querySelectorAll('button')].find((b) => b.textContent === en['instances.open']) as HTMLButtonElement | undefined;

const dialog = () => document.querySelector('[role="dialog"]');

const closeButton = () =>
  [...document.querySelectorAll('button')].find(
    (b) => (b.getAttribute('aria-label') ?? b.textContent) === en['common.close'],
  ) as HTMLButtonElement;

it('opens the remote window from Open on a member that answers', async () => {
  const elsewhere = vi.fn();
  await show(card(elsewhere));
  await act(async () => openButton()!.click());
  expect(asked).toContain(`/api/connect/members/${MEMBER}/window`);
  expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Remote Control: Cellar');
  expect(elsewhere).not.toHaveBeenCalled();
});

it('keeps the remote window to members that answer', async () => {
  tasks = () => answer({ error: 'gone' }, 502);
  const elsewhere = vi.fn();
  await show(card(elsewhere));
  await act(async () => openButton()?.click());
  expect(asked.some((url) => url.endsWith('/window'))).toBe(false);
  expect(dialog()).toBeNull();
});

it('shows the member in a sandboxed frame without a referrer', async () => {
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  const frame = document.querySelector('iframe')!;
  expect(frame.getAttribute('src')?.split('#')[0]).toBe(`/remote/${MEMBER}/${KEY}/`);
  expect((frame.getAttribute('sandbox') ?? '').split(' ').sort()).toEqual([
    'allow-downloads',
    'allow-forms',
    'allow-popups',
    'allow-scripts',
  ]);
  expect(frame.getAttribute('referrerpolicy')).toBe('no-referrer');
});

it('opens the member in the look, language and region shown here', async () => {
  const hash = () => document.querySelector('iframe')!.getAttribute('src')!.replace(/^[^#]*/, '');
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  expect(hash()).toBe('#theme=light&lang=en');

  await act(async () => root.unmount());
  root = createRoot(host);
  document.documentElement.setAttribute('data-theme', 'dark');
  localStorage.setItem('kl-oled', '1');
  localStorage.setItem('kl-lang', 'de');
  localStorage.setItem('kl-region', 'AT');
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  expect(hash()).toBe('#theme=dark&lang=de&oled=1&region=AT');
});

it("turns a ring until the member's interface has loaded in the frame", async () => {
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  const ring = () => document.querySelector('[role="dialog"] [data-glim="BusyRing"]');
  expect(ring()).not.toBeNull();
  await act(async () => document.querySelector('iframe')!.dispatchEvent(new Event('load')));
  expect(ring()).toBeNull();
});

it('names the member as plain text with Close at the end of the top bar', async () => {
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  const title = [...document.querySelectorAll('h2')].find((h) => h.textContent === 'Remote Control: Cellar')!;
  expect(title).toBeTruthy();
  expect(title.querySelector('.glim-section-badge')).toBeNull();
  const close = closeButton();
  expect(close.closest('div')).toBe(title.parentElement);
  expect(title.compareDocumentPosition(close) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(title.parentElement?.className).toContain('justify-between');
  expect(dialog()?.className).toContain('ring-accent');
});

it('closes with Close and with Escape', async () => {
  const closed = vi.fn();
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={closed} />);
  await act(async () => closeButton().click());
  await act(async () => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  });
  expect(closed).toHaveBeenCalledTimes(2);
});

it.each([
  ['instanceTooOld', 'instances.remoteTooOld'],
  ['instanceNeedsSignin', 'instances.remoteNeedsSignin'],
] as const)('says why a member did not open when it answers %s', async (code, key) => {
  opening = () => answer({ error: 'no', code }, 403);
  await show(<RemoteWindow memberId={MEMBER} name="Cellar" onClose={() => {}} />);
  expect(document.querySelector('[role="alert"]')?.textContent).toBe(en[key]);
  expect(document.querySelector('iframe')).toBeNull();
});
