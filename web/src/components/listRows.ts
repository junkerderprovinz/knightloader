import { useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react';
import type { Task, TorrentFileView } from '../lib/api';

// The flat row model and the window over it, shared by TaskList.tsx and
// listKeyboard.ts.

/**
 * ListRow is one line of the table: a package header, a link, or a file of a
 * torrent whose row is open. The rows are
 * flat so a window can slice them, and they are the on-screen order that the
 * Shift-range, drag preview and window all use.
 *
 * `level`, `posinset` and `setsize` live on the model because the DOM holds
 * only the window; they count within each sibling set.
 */
export type ListRow =
  | {
      kind: 'package';
      key: string;
      name: string;
      items: Task[];
      collapsed: boolean;
      divider: boolean;
      /** The one torrent of a package that holds nothing else and bears its
       *  name. The header then is that torrent's row, and its twisty opens
       *  the torrent's files rather than a folder holding one folder. */
      torrent?: Task;
      /** The torrent's rainbow position, beside `torrent`. */
      index?: number;
      level: 1;
      posinset: number;
      setsize: number;
    }
  | {
      kind: 'task';
      key: string;
      task: Task;
      /** Position among the drawn link rows, which sets the rainbow hue. */
      index: number;
      level: 2;
      posinset: number;
      setsize: number;
    }
  | {
      /** One file of an opened torrent. It is not a task: nothing selects,
       *  moves or removes it, and its switch is its only control. */
      kind: 'file';
      key: string;
      task: Task;
      file: TorrentFileView;
      /** The torrent's hue position, so its files wear its colour. */
      index: number;
      /** 2 under a package header that is its torrent, else 3. */
      level: 2 | 3;
      /** The package whose header is this file's torrent (see the package
       *  row's `torrent`), which the file travels and sweeps with. */
      under?: string;
      posinset: number;
      setsize: number;
    };

/** The ground a row takes in the shaded list (lib/listShade.ts). */
export type RowBand = 'head' | 'head-alt' | 'odd' | 'even';

/**
 * rowBands gives each row its shade: a package header heads its band, every
 * second header in the other head shade so folded packages stand apart, and
 * the rows under it alternate by their place among the drawn rows of that
 * package. Counted off the drawn rows rather than off posinset, so a torrent's
 * open files and a filter that hides a link never leave two neighbours alike.
 */
export function rowBands(rows: ListRow[]): RowBand[] {
  let at = 0;
  let heads = 0;
  return rows.map((row) => {
    if (row.kind === 'package') {
      at = 0;
      return heads++ % 2 === 0 ? 'head' : 'head-alt';
    }
    at++;
    return at % 2 === 1 ? 'odd' : 'even';
  });
}

// Below this many rows the table is drawn whole. Measured on a production
// build: 500 rows redraw in 26ms, while 1000 rows cost 62ms and 5000 cost
// 357ms per websocket tick, almost all of it React re-rendering rows.
const VIRTUALIZE_ABOVE = 150;

// Rows drawn beyond the viewport, so a single arrow step always lands on a
// mounted row.
const OVERSCAN = 12;

// A list opens with this margin and gets the whole one after the page has
// faded in: mounting and laying out a row is what makes a long list slow to
// open, and nobody sees the margin.
const OPENING_OVERSCAN = 2;
const OPENING_MS = 300;

/** The part of the strip in sight, in strip coordinates. */
interface Sight {
  top: number;
  bottom: number;
}

// Where the last list ended in the window. The next one usually stands in the
// same place, so its first render already draws the right rows.
let lastBottom = 0;

function sightOf(strip: HTMLElement): Sight {
  const r = strip.getBoundingClientRect();
  const bottom = Math.max(1, window.innerHeight - r.top);
  lastBottom = bottom;
  return { top: Math.max(0, -r.top), bottom };
}

function sliceOf(offsets: Float64Array, sight: Sight, overscan: number): { start: number; end: number } {
  return {
    start: Math.max(0, firstAfter(offsets, sight.top) - overscan),
    end: Math.min(offsets.length - 1, firstAfter(offsets, sight.bottom) + 1 + overscan),
  };
}

/** The first index whose row ends after y: the first row still on screen. */
function firstAfter(offsets: Float64Array, y: number): number {
  let lo = 0;
  let hi = offsets.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (offsets[mid + 1] <= y) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

export interface RowWindow {
  /** The slice to render: [start, end). */
  start: number;
  end: number;
  /** The height of everything before and after it, as two empty boxes. */
  padTop: number;
  padBottom: number;
  /**
   * Where a row starts in strip coordinates, the target of a keyboard probe.
   * Below VIRTUALIZE_ABOVE nothing is measured, so these are estimates; no
   * probe is placed there because every row is already drawn.
   */
  topOf: (i: number) => number;
  /** A row's height, with the same caveat as topOf. */
  heightOf: (i: number) => number;
}

/**
 * useRowWindow picks the slice of rows worth putting in the DOM. The list has
 * no scroll box of its own, so the window is read against the viewport through
 * the strip's bounding rect and a capture-phase scroll listener; overshooting a
 * shorter scroll box only draws extra rows.
 *
 * Heights are measured and kept per row, since package headers and failed rows
 * differ, and an average would put the scrollbar off by thousands of pixels.
 * `unmeasured` is the height of a row never measured, the row height setting's
 * (ROW_ESTIMATES). A new setting drops every measurement, since each was taken
 * at the old height.
 */
export function useRowWindow(
  rows: ListRow[],
  stripRef: RefObject<HTMLDivElement | null>,
  unmeasured: { package: number; task: number },
): RowWindow {
  const heights = useRef(new Map<string, number>());
  const estimate = useRef({ ...unmeasured });
  const measuredAt = useRef(unmeasured);
  if (measuredAt.current !== unmeasured) {
    measuredAt.current = unmeasured;
    heights.current = new Map();
    estimate.current = { ...unmeasured };
  }
  // Bumped only when a measurement moved, which ends the measure-render loop.
  const [measured, setMeasured] = useState(0);
  // Seeded to the top of the strip so the first render is already windowed; a
  // whole-table first pass at 5000 rows cost 3.4s. The layout effect corrects
  // any other position before paint.
  const [sight, setSight] = useState<Sight>(() => ({ top: 0, bottom: lastBottom || window.innerHeight }));
  const [overscan, setOverscan] = useState(OPENING_OVERSCAN);

  const on = rows.length > VIRTUALIZE_ABOVE;

  useEffect(() => {
    if (!on) return;
    const timer = setTimeout(() => setOverscan(OVERSCAN), OPENING_MS);
    return () => {
      clearTimeout(timer);
      setOverscan(OPENING_OVERSCAN);
    };
  }, [on]);

  // Running row offsets, recomputed on row or measurement changes, not scroll.
  const offsets = useMemo(() => {
    const known = heights.current;
    // Pruned to live rows once it grows well past the list, so a long-open tab
    // does not keep every row it has ever shown.
    if (known.size > rows.length * 4 + 64) {
      const kept = new Map<string, number>();
      for (const row of rows) {
        const h = known.get(row.key);
        if (h !== undefined) kept.set(row.key, h);
      }
      heights.current = kept;
    }
    const out = new Float64Array(rows.length + 1);
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      // A file row is drawn to a link row's height.
      const h = heights.current.get(row.key) ?? estimate.current[row.kind === 'package' ? 'package' : 'task'];
      out[i + 1] = out[i] + h;
    }
    return out;
    // `measured` signals changes to the heights and estimate refs.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rows, measured, unmeasured]);

  // A scroll that leaves the same rows in the window keeps the old position, so
  // the list is not drawn again for it.
  const look = useRef<(strip: HTMLElement) => void>(() => {});
  look.current = (strip) => {
    const next = sightOf(strip);
    setSight((was) => {
      const a = sliceOf(offsets, was, overscan);
      const b = sliceOf(offsets, next, overscan);
      return a.start === b.start && a.end === b.end ? was : next;
    });
  };

  // After every commit, since the strip can move without a scroll, for example
  // when the toolbar above it wraps.
  useLayoutEffect(() => {
    // A list drawn whole needs no reflow.
    if (!on) return;
    const el = stripRef.current;
    if (!el) return;
    if (measureRows(el, heights.current, estimate.current)) setMeasured((n) => n + 1);
    look.current(el);
  });

  useEffect(() => {
    let frame = 0;
    const read = () => {
      frame = 0;
      if (stripRef.current) look.current(stripRef.current);
    };
    // At most one read per frame.
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(read);
    };
    // Capture, because scroll does not bubble and the scrolling ancestor
    // differs by page.
    window.addEventListener('scroll', schedule, true);
    window.addEventListener('resize', schedule);
    return () => {
      if (frame) cancelAnimationFrame(frame);
      window.removeEventListener('scroll', schedule, true);
      window.removeEventListener('resize', schedule);
    };
  }, [stripRef]);

  // Both returns carry the same readers, windowed or not.
  const last = rows.length;
  const topOf = (i: number) => offsets[Math.max(0, Math.min(i, last))];
  const heightOf = (i: number) => (i < 0 || i >= last ? 0 : offsets[i + 1] - offsets[i]);

  if (!on) return { start: 0, end: rows.length, padTop: 0, padBottom: 0, topOf, heightOf };
  const { start, end } = sliceOf(offsets, sight, overscan);
  return { start, end, padTop: offsets[start], padBottom: offsets[rows.length] - offsets[end], topOf, heightOf };
}

/**
 * measureRows records the drawn rows' heights and reports whether any changed.
 * It uses getBoundingClientRect because offsetHeight rounds to whole pixels.
 * Every `data-row-key` element feeds the estimate, so nothing but a row, not
 * the spacers or the keyboard probe, may carry that attribute.
 */
function measureRows(
  strip: HTMLElement,
  heights: Map<string, number>,
  estimate: { package: number; task: number },
): boolean {
  const assumed = { ...estimate };
  let changed = false;
  let pkgSum = 0;
  let pkgCount = 0;
  let taskSum = 0;
  let taskCount = 0;
  strip.querySelectorAll<HTMLElement>('[data-row-key]').forEach((el) => {
    const key = el.dataset.rowKey ?? '';
    const h = el.getBoundingClientRect().height;
    if (h <= 0) return;
    const kind = el.dataset.rowKind === 'package' ? 'package' : 'task';
    if (kind === 'package') {
      pkgSum += h;
      pkgCount++;
    } else {
      taskSum += h;
      taskCount++;
    }
    const known = heights.get(key);
    if (known !== undefined && Math.abs(known - h) < 0.5) return;
    heights.set(key, h);
    // A row as tall as its estimate moves nothing below it.
    if (Math.abs((known ?? assumed[kind]) - h) >= 0.5) changed = true;
  });
  // Unmeasured rows are estimated from the average of their drawn siblings.
  if (pkgCount > 0) {
    const avg = pkgSum / pkgCount;
    if (Math.abs(estimate.package - avg) >= 0.5) {
      estimate.package = avg;
      changed = true;
    }
  }
  if (taskCount > 0) {
    const avg = taskSum / taskCount;
    if (Math.abs(estimate.task - avg) >= 0.5) {
      estimate.task = avg;
      changed = true;
    }
  }
  return changed;
}

/** RowDragKey is what one row drag carries: a link or a whole package. */
export type RowDragKey = { kind: 'task'; id: string } | { kind: 'package'; name: string };

/**
 * rowKey is the string a row is known by in drags and in the keyboard cursor.
 * The kind prefix keeps a package and a task with the same name apart, and
 * `pkg:` alone is the ungrouped package.
 */
export function rowKey(u: RowDragKey): string {
  return u.kind === 'task' ? `task:${u.id}` : `pkg:${u.name}`;
}

/** fileRowKey is a torrent file row's key: its task and its place in the
 *  torrent, which is fixed for the torrent's life. */
export function fileRowKey(taskId: string, at: number): string {
  return `file:${taskId}:${at}`;
}
