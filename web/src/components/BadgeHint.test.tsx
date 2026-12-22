// @vitest-environment jsdom
import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

import { StatePill } from './StatePill';
import { LabelBadge } from './ui';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;

beforeEach(() => {
  vi.useFakeTimers();
  host = document.createElement('div');
  document.body.append(host);
  root = createRoot(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.useRealTimers();
});

/** Draws the badge, rests the pointer on it and returns what the bubble says. */
function hintOf(badge: ReactNode): string | undefined {
  act(() => root.render(badge));
  act(() => {
    host.firstElementChild!.dispatchEvent(new MouseEvent('mouseover', { bubbles: true }));
    vi.advanceTimersByTime(1000);
  });
  return document.querySelector('[role="tooltip"]')?.textContent ?? undefined;
}

it.each([
  ['a state pill', <StatePill label="Paired" tone="ok" tip="Connects only while in use." />],
  ['a label badge', <LabelBadge label="Paired" tone="ok" tip="Connects only while in use." />],
])('explains %s from the badge itself, without an (i)', (_, badge) => {
  expect(hintOf(badge)).toBe('Connects only while in use.');
  expect(host.querySelector('svg')).toBeNull();
  expect(host.querySelector<HTMLElement>('[role="note"]')!.tabIndex).toBe(0);
});

it('makes no keyboard stop of a badge without a hint', () => {
  expect(hintOf(<StatePill label="Connected" tone="ok" />)).toBeUndefined();
  expect(host.querySelector('[tabindex]')).toBeNull();
});
