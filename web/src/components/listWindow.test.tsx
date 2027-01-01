// @vitest-environment jsdom
import { act, useRef } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { useRowWindow, type ListRow, type RowWindow } from './listRows';

import type { Task } from '../lib/api';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// jsdom's window is 768px high, so a strip that starts at 348 shows 15 rows.
const ROW = 28;
const IN_SIGHT = 15;
const SIZE = { package: ROW + 1, task: ROW };

const rows: ListRow[] = Array.from({ length: 400 }, (_, i) => ({
  kind: 'task',
  key: `task:${i}`,
  task: { id: String(i) } as Task,
  index: i,
  level: 2,
  posinset: i + 1,
  setsize: 400,
}));

let root: Root;
let host: HTMLDivElement;
let top: number;
let passes: number;
let win: RowWindow;

function List() {
  const strip = useRef<HTMLDivElement>(null);
  win = useRowWindow(rows, strip, SIZE);
  passes++;
  return (
    <div ref={strip}>
      {rows.slice(win.start, win.end).map((r) => (
        <div key={r.key} data-row-key={r.key} data-row-kind={r.kind} />
      ))}
    </div>
  );
}

function open() {
  root = createRoot(host);
  passes = 0;
  act(() => root.render(<List />));
}

beforeEach(() => {
  vi.useFakeTimers();
  top = 348;
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    return this.hasAttribute('data-row-key') ? new DOMRect(0, 0, 900, ROW) : new DOMRect(0, top, 900, rows.length * ROW);
  });
  host = document.createElement('div');
  document.body.append(host);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

it('opens with the rows in sight and draws the margin below them afterwards', () => {
  open();
  expect(win.start).toBe(0);
  expect(win.end).toBeGreaterThanOrEqual(IN_SIGHT);
  expect(win.end).toBeLessThanOrEqual(IN_SIGHT + 4);

  act(() => vi.advanceTimersByTime(1000));
  expect(win.end).toBeGreaterThanOrEqual(IN_SIGHT + 12);
});

it('draws the rows once when they are as tall as assumed and the list stands where the last one stood', () => {
  open();
  act(() => root.unmount());
  open();
  expect(passes).toBe(1);
});

it('draws again only when a scroll brings another row into sight', () => {
  open();
  act(() => vi.advanceTimersByTime(1000));
  const scrollTo = (y: number) => {
    top = y;
    act(() => {
      window.dispatchEvent(new Event('scroll'));
      vi.advanceTimersByTime(50);
    });
  };
  scrollTo(-20 * ROW - 2);
  const before = passes;
  scrollTo(-20 * ROW - 6);
  expect(passes).toBe(before);
  scrollTo(-23 * ROW - 6);
  expect(passes).toBeGreaterThan(before);
  expect(win.start).toBe(23 - 12);
});
