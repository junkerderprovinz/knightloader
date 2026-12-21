// The context menu shell: placement, closing and keyboard navigation, with
// callers supplying groups of items. Every panel, the menu and each open
// submenu, renders into <body> as a sibling so no overflow above can clip it,
// and is placed against the viewport. The rows are GlimStone's own
// (.glim-menu, menuRowView), so they light up as its menus do. A row with
// `ask` asks in place on its first press, as a ConfirmButton does, and runs on
// the second.
import { focusFirstMenuRow, menuQuestion, menuRowView, watchArmed, type ConfirmAsk } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import {
  createContext,
  Fragment,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { useT } from '../lib/i18n';
import { IconCheck, IconExpand } from '../lib/icons';

/** Where the menu was asked for, in viewport coordinates. */
export interface MenuAnchor {
  x: number;
  y: number;
  /** Where the menu flips to when it does not fit; see Spot. */
  flipAt?: number;
  /** The menu opens upwards and ends at this point; see anchorAbove. */
  above?: boolean;
}

export interface MenuItem {
  id: string;
  label: string;
  icon?: ReactNode;
  /** Quiet text at the end of the row, such as a count or the choice a submenu holds. */
  detail?: string;
  /** The key that does the same, shown as a key cap at the row's end. */
  shortcut?: string;
  /** A figure at the row's end, such as how many rows the entry acts on. */
  count?: number;
  // No `danger` flag: a destructive entry looks like its neighbours until it
  // asks, or the dialog it opens does the warning.
  disabled?: boolean;
  /** For an action that cannot be undone: the first press turns the row into the question and the second runs it. */
  ask?: ConfirmAsk;
  /**
   * Marks the current value in a submenu of choices. Setting it at all turns
   * the group into a radio set, or into checkboxes in a group of `many`; it is
   * separate from `icon` because a radio row can need both.
   */
  checked?: boolean;
  /** Absent on an item whose only job is its submenu. */
  onSelect?: () => void;
  /** A nested menu. An item with one opens it rather than firing. */
  submenu?: MenuGroup[];
}

/** A run of items separated from its neighbours by a hairline. */
export interface MenuGroup {
  id: string;
  /** Quiet text above the run, for one that means something different from the runs above it. */
  heading?: string;
  /**
   * Its checked items switch on and off independently, as filter chips do,
   * instead of being one choice. Such a row shows a box and leaves the menu
   * open, so several can be ticked in a row.
   */
  many?: boolean;
  items: MenuItem[];
}

/** The first or the last row a menu can choose, for Home and End on a closed dropdown. */
export type MenuStart = 'first' | 'last';

const MARGIN = 8;

// How long, in ms, an open submenu and its lit parent row survive the pointer
// leaving that row. The pointer has to cross the row to reach the sibling
// panel, and entering the panel cancels the timer; much longer would make the
// highlight look stuck.
const SUBMENU_GRACE = 200;

// The button the next menu opens from, and the one whose press last closed its
// own menu. A press on that button closes the menu on mousedown, so its click
// must not open the menu again.
let nextOpener: Element | null = null;
let shutBy: { el: Element; at: number } | null = null;

/**
 * pressedShut says whether the press now clicking el has just closed the menu
 * el opened. Call it before opening a menu from a button, and leave the menu
 * closed when it says so.
 */
export function pressedShut(el: Element): boolean {
  const last = shutBy;
  shutBy = null;
  return !!last && last.el === el && performance.now() - last.at < 1000;
}

/** openingFrom names the button the menu about to open belongs to. */
export function openingFrom(el: Element): void {
  nextOpener = el;
}

/**
 * useContextMenu holds the open/closed state of one menu. A menu opened from a
 * button passes the button, so a second press on it closes the menu.
 */
export function useContextMenu() {
  const [anchor, setAnchor] = useState<MenuAnchor | null>(null);
  const openAt = useCallback((at: MenuAnchor, from?: Element) => {
    if (from) {
      if (pressedShut(from)) return;
      openingFrom(from);
    }
    setAnchor(at);
  }, []);
  const close = useCallback(() => setAnchor(null), []);
  return { anchor, openAt, close };
}

/**
 * anchorFromEvent turns a contextmenu event into a point. The Menu key and
 * Shift+F10 send no useful coordinates, so a keyboard-opened menu falls back
 * to the focused element's corner.
 */
export function anchorFromEvent(e: {
  clientX: number;
  clientY: number;
  currentTarget: EventTarget | null;
  target: EventTarget | null;
}): MenuAnchor {
  if (e.clientX > 0 || e.clientY > 0) return { x: e.clientX, y: e.clientY };
  const el = (e.target instanceof Element ? e.target : null) ?? (e.currentTarget as Element | null);
  const r = el?.getBoundingClientRect();
  return r ? { x: r.left + 12, y: r.bottom - 4 } : { x: MARGIN, y: MARGIN };
}

/**
 * anchorBelow puts a dropdown under the control that opened it, aligned on the
 * edge the text starts from, which is the right edge in RTL languages. Near
 * the window's far side it flips to end where the control ends.
 */
export function anchorBelow(el: Element | null): MenuAnchor {
  const r = el?.getBoundingClientRect();
  if (!r) return { x: MARGIN, y: MARGIN };
  const rtl = document.documentElement.dir === 'rtl';
  return rtl ? { x: r.right, y: r.bottom + 4, flipAt: r.left } : { x: r.left, y: r.bottom + 4, flipAt: r.right };
}

/**
 * anchorAbove puts a menu over the control that opened it, ending where the
 * control ends, for a control at the foot of the window with no room under it.
 */
export function anchorAbove(el: Element | null): MenuAnchor {
  const r = el?.getBoundingClientRect();
  if (!r) return { x: MARGIN, y: MARGIN };
  const rtl = document.documentElement.dir === 'rtl';
  return { x: rtl ? r.left : r.right, y: r.top - 4, above: true };
}

/**
 * Spot is where a panel wants to sit. `flipAt` is the coordinate it flips
 * around when it does not fit: the pointer for a right-click menu, the
 * control's other edge for a dropdown, the opening row's other edge for a
 * submenu, so a submenu never covers its parent row.
 */
interface Spot {
  x: number;
  y: number;
  flipAt?: number;
  above?: boolean;
}

// Every panel of one open menu, so a click in a submenu is not taken as a click
// outside. Per tree rather than global, since two menus can be open at once.
const PanelsCtx = createContext<{ current: Set<HTMLElement> } | null>(null);

/** submenuSpot places a nested panel beside the row that opens it. */
function submenuSpot(el: HTMLElement): Spot {
  const r = el.getBoundingClientRect();
  const rtl = document.documentElement.dir === 'rtl';
  // A 2px overlap, so the pointer cannot fall through a gap on the way over.
  return rtl
    ? { x: r.left + 2, y: r.top - 4, flipAt: r.right - 2 }
    : { x: r.right - 2, y: r.top - 4, flipAt: r.left + 2 };
}

interface OpenSub {
  id: string;
  spot: Spot;
  /** Whether the submenu takes the focus, as it does when a key or a press opened it. */
  focus: boolean;
}

function Panel({
  spot,
  groups,
  label,
  minWidth,
  holdFocus = false,
  start,
  onClose,
  onDismiss,
  onPointerIn,
  onPointerOut,
}: {
  spot: Spot;
  groups: MenuGroup[];
  label: string;
  minWidth?: number;
  holdFocus?: boolean;
  start?: MenuStart;
  /** Closes the whole menu. */
  onClose: () => void;
  /** Closes only this submenu and hands focus back. */
  onDismiss?: () => void;
  /**
   * Pointer arrival and departure, chained up the whole stack so every parent
   * holds its SUBMENU_GRACE timer while the pointer is in a deeper submenu.
   */
  onPointerIn?: () => void;
  onPointerOut?: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const itemRefs = useRef<(HTMLButtonElement | null)[]>([]);
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);
  const [sub, setSub] = useState<OpenSub | null>(null);
  // The id of the row that asks right now.
  const [asking, setAsking] = useState<string | null>(null);
  const panels = useContext(PanelsCtx);
  const { lang } = useT();

  // Empty groups are dropped here so callers need not check.
  const shown = groups.filter((g) => g.items.length > 0);
  const flat = shown.flatMap((g) => g.items);
  // A dropdown's or a suggestion field's list, as opposed to a menu of actions.
  const choices = flat.some((i) => i.checked !== undefined);
  // A list of choices opens on the one in force, as a native select does, so
  // the arrow keys start from where the value is.
  const inForce = shown.flatMap((g) => (g.many ? [] : g.items)).find((i) => i.checked && !i.disabled);
  const checked = inForce ? flat.indexOf(inForce) : -1;
  const first = Math.max(0, flat.findIndex((i) => !i.disabled));
  let last = flat.length - 1;
  while (last > 0 && flat[last].disabled) last--;
  const firstEnabled = start === 'first' ? first : start === 'last' ? last : checked >= 0 ? checked : first;
  const [active, setActive] = useState(firstEnabled);

  // Held by the parent panel, since dropping `sub` releases both the submenu
  // and its lit row.
  const closeTimer = useRef<number | null>(null);
  const cancelClose = useCallback(() => {
    if (closeTimer.current === null) return;
    window.clearTimeout(closeTimer.current);
    closeTimer.current = null;
  }, []);
  const scheduleClose = useCallback(() => {
    cancelClose();
    closeTimer.current = window.setTimeout(() => {
      closeTimer.current = null;
      setSub(null);
    }, SUBMENU_GRACE);
  }, [cancelClose]);
  // A panel can unmount with its timer still armed.
  useEffect(() => cancelClose, [cancelClose]);

  const pointerIn = useCallback(() => {
    cancelClose();
    onPointerIn?.();
  }, [cancelClose, onPointerIn]);
  const pointerOut = useCallback(() => {
    scheduleClose();
    onPointerOut?.();
  }, [scheduleClose, onPointerOut]);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || !panels) return;
    const set = panels.current;
    set.add(el);
    return () => {
      set.delete(el);
    };
  }, [panels]);

  // Laid out at its spot, measured, then moved to fit; transparent until then.
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const { width, height } = el.getBoundingClientRect();
    const rtl = document.documentElement.dir === 'rtl';
    const flip = spot.flipAt ?? spot.x;
    // Flipping rather than sliding keeps the first item out from under the cursor.
    let left = rtl ? spot.x - width : spot.x;
    if (spot.above) {
      left = rtl ? spot.x : spot.x - width;
    } else if (rtl ? left < MARGIN : left + width > window.innerWidth - MARGIN) {
      left = rtl ? flip : flip - width;
    }
    left = Math.max(MARGIN, Math.min(left, window.innerWidth - width - MARGIN));
    let top = spot.above ? spot.y - height : spot.y;
    if (top + height > window.innerHeight - MARGIN) top = spot.y - height;
    top = Math.max(MARGIN, Math.min(top, window.innerHeight - height - MARGIN));
    setPos({ top, left });
  }, [spot.x, spot.y, spot.flipAt, spot.above, flat.length]);

  useLayoutEffect(() => {
    if (asking === null) return;
    const row = itemRefs.current[flat.findIndex((x) => x.id === asking)];
    if (!row) return;
    row.focus();
    return watchArmed(row, () => setAsking(null));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asking]);

  // Once per open, so the arrow keys work at once; re-running on a changed
  // firstEnabled would pull focus back to the top mid-navigation. A menu the
  // pointer opened shows that focus only once a key is pressed in it.
  useEffect(() => {
    if (holdFocus) return;
    focusFirstMenuRow(ref.current!);
    if (firstEnabled !== first) itemRefs.current[firstEnabled]?.focus();
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  function step(from: number, delta: number): void {
    if (flat.length === 0) return;
    let i = from;
    for (let n = 0; n < flat.length; n++) {
      i = (i + delta + flat.length) % flat.length;
      if (!flat[i].disabled) break;
    }
    setActive(i);
    itemRefs.current[i]?.focus();
  }

  function openSub(item: MenuItem, el: HTMLElement | null, focus: boolean): void {
    if (!item.submenu || !el) return;
    cancelClose();
    // The pointer passing over the open submenu's row again leaves it as it is.
    if (sub?.id === item.id && !focus) return;
    setSub({ id: item.id, spot: submenuSpot(el), focus });
  }

  function closeSub(refocus: boolean): void {
    const id = sub?.id;
    cancelClose();
    setSub(null);
    if (!refocus || !id) return;
    const i = flat.findIndex((x) => x.id === id);
    if (i >= 0) itemRefs.current[i]?.focus();
  }

  function onKeyDown(e: React.KeyboardEvent) {
    const rtl = document.documentElement.dir === 'rtl';
    const forward = rtl ? 'ArrowLeft' : 'ArrowRight';
    const back = rtl ? 'ArrowRight' : 'ArrowLeft';
    const item = flat[active];

    if (e.key === 'Escape') {
      e.stopPropagation();
      if (onDismiss) onDismiss();
      else onClose();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      step(active, 1);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      step(active, -1);
    } else if (e.key === forward && item?.submenu) {
      e.preventDefault();
      openSub(item, itemRefs.current[active], true);
    } else if (e.key === back && onDismiss) {
      e.preventDefault();
      onDismiss();
    } else if (e.key === 'Home') {
      e.preventDefault();
      step(-1, 1);
    } else if (e.key === 'End') {
      e.preventDefault();
      step(0, -1);
    } else if (e.key === 'Tab') {
      // Tab leaves the menu, so the menu closes.
      onClose();
    } else if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey) {
      // A typed letter jumps to the next row whose name starts with it, as in
      // a native menu, and is not also a command bound to a bare key. Space
      // stays the row's own.
      e.preventDefault();
      e.stopPropagation();
      jumpTo(e.key);
    }
  }

  function jumpTo(letter: string): void {
    const wanted = letter.toLocaleLowerCase();
    for (let n = 1; n <= flat.length; n++) {
      const i = (active + n) % flat.length;
      const item = flat[i];
      if (!item.disabled && item.label.trim().toLocaleLowerCase().startsWith(wanted)) {
        setActive(i);
        itemRefs.current[i]?.focus();
        return;
      }
    }
  }

  let index = -1;
  // A menu of plain choices, such as a dropdown's, keeps no glyph room before
  // its labels: it would only push every label in from the edge.
  const gutter = flat.some((item) => item.icon);
  const subItem = sub ? flat.find((x) => x.id === sub.id) : undefined;

  return (
    <>
      {createPortal(
        <div
          ref={ref}
          role="menu"
          aria-label={label}
          tabIndex={-1}
          onKeyDown={onKeyDown}
          onMouseEnter={pointerIn}
          onMouseLeave={pointerOut}
          onContextMenu={(e) => e.preventDefault()}
          style={{
            top: pos?.top ?? spot.y,
            left: pos?.left ?? spot.x,
            // Not visibility: hidden, which would block the first item's focus.
            opacity: pos ? undefined : 0,
            // Inline, so it has to carry the class's own floor as well.
            minWidth: minWidth ? `max(16rem, ${minWidth}px)` : undefined,
          }}
          // A long list of choices scrolls in a box about the size of a native
          // select's. A menu of actions is as tall as its entries and scrolls
          // only in a window shorter than that; the placement above moves it
          // up rather than letting it run off the bottom.
          className={`glim-menu max-w-[22rem] ${choices ? 'max-h-[min(24rem,calc(100dvh-1rem))]' : ''}`}
        >
          {shown.map((g, gi) => (
            <Fragment key={g.id}>
              {gi > 0 && <div className="glim-menu-sep" role="separator" />}
              {/* The group carries the heading's name for a screen reader. */}
              <div role={g.heading ? 'group' : undefined} aria-label={g.heading} className="flex flex-none flex-col">
                {g.heading && (
                  <div aria-hidden className="glim-menu-head">
                    {g.heading}
                  </div>
                )}
                {g.items.map((item) => {
                  index++;
                  const i = index;
                  const nested = !!item.submenu;
                  const asks = asking === item.id;
                  const view = menuRowView({
                    label: item.label,
                    glyph: item.icon,
                    detail: item.detail,
                    shortcut: item.shortcut,
                    count: item.count,
                    checked: item.checked,
                    radio: !g.many,
                    sub: item.submenu && [],
                  });
                  return (
                    <button
                      key={item.id}
                      ref={(el) => {
                        itemRefs.current[i] = el;
                      }}
                      role={view.role}
                      aria-checked={view.role === 'menuitem' ? undefined : item.checked}
                      type="button"
                      tabIndex={-1}
                      disabled={item.disabled}
                      aria-haspopup={nested ? 'menu' : undefined}
                      aria-expanded={nested ? sub?.id === item.id : undefined}
                      onMouseEnter={(e) => {
                        setActive(i);
                        // A plain entry starts the grace timer on an open submenu.
                        if (nested) openSub(item, e.currentTarget, false);
                        else if (sub) scheduleClose();
                      }}
                      onClick={(e) => {
                        if (nested) {
                          openSub(item, e.currentTarget, true);
                          return;
                        }
                        if (view.staysOpen) {
                          item.onSelect?.();
                          return;
                        }
                        if (item.ask && !asks) {
                          setAsking(item.id);
                          return;
                        }
                        // Closed first, so a dialog the entry opens is not covered.
                        onClose();
                        item.onSelect?.();
                      }}
                      className={['glim-menu-item', view.current && 'glim-menu-item--current', asks && 'glim-menu-item--asking']
                        .filter(Boolean)
                        .join(' ')}
                    >
                      {view.lead === 'box' ? (
                        <span className="glim-checkbox-box" aria-hidden>
                          <IconCheck tight />
                        </span>
                      ) : (
                        gutter && (
                          <span className="glim-menu-glyph" aria-hidden>
                            {item.icon}
                          </span>
                        )
                      )}
                      <span className="glim-menu-label">
                        {asks ? menuQuestion({ label: item.label, ask: { text: componentText(lang).confirmButton, ...item.ask } }) : item.label}
                      </span>
                      {view.detail && !asks && <span className="glim-menu-detail">{item.detail}</span>}
                      {view.end === 'submenu' && (
                        <span className="glim-menu-end glim-menu-caret" aria-hidden>
                          <IconExpand tight />
                        </span>
                      )}
                      {view.end === 'tick' && (
                        <span className="glim-menu-end glim-menu-tick" aria-hidden>
                          <IconCheck tight width={14} height={14} />
                        </span>
                      )}
                      {view.end === 'shortcut' && !asks && <kbd className="glim-kbd glim-menu-end">{item.shortcut}</kbd>}
                      {view.end === 'count' && !asks && <span className="glim-menu-end glim-menu-count glim-num">{item.count}</span>}
                    </button>
                  );
                })}
              </div>
            </Fragment>
          ))}
        </div>,
        document.body,
      )}

      {sub && subItem?.submenu && (
        <Panel
          // A submenu the pointer opened takes the focus once a key asks for it.
          key={`${sub.id}:${sub.focus}`}
          spot={sub.spot}
          groups={subItem.submenu}
          label={subItem.label}
          holdFocus={!sub.focus}
          onClose={onClose}
          onDismiss={() => closeSub(true)}
          onPointerIn={pointerIn}
          onPointerOut={pointerOut}
        />
      )}
    </>
  );
}

export function ContextMenu({
  anchor,
  groups,
  label,
  minWidth,
  holdFocus,
  start,
  onClose,
}: {
  anchor: MenuAnchor;
  groups: MenuGroup[];
  /** The menu's accessible name. */
  label: string;
  /** A dropdown's menu is at least as wide as the field it opens from. */
  minWidth?: number;
  /**
   * Leaves the focus in the field that opened the menu, for a list that
   * narrows as somebody types there. The arrow keys reach it by opening it
   * again without this.
   */
  holdFocus?: boolean;
  /** The row the focus opens on, where it is not the value in force. */
  start?: MenuStart;
  onClose: () => void;
}) {
  const panels = useRef(new Set<HTMLElement>());
  const [opener] = useState(() => {
    const el = nextOpener;
    nextOpener = null;
    return el;
  });

  // Restores focus to the opener on close. It has to be a layout effect at both
  // ends: it captures the opener before the Panel's passive effect focuses the
  // first entry, and its cleanup runs before the Panel's, while the panels are
  // still registered and focus is still inside them. A dialog opened by an
  // entry still takes focus afterwards.
  useLayoutEffect(() => {
    const opener = document.activeElement as HTMLElement | null;
    const open = panels.current;
    return () => {
      const at = document.activeElement;
      // Only while focus is inside the menu, so a click elsewhere keeps its focus.
      if (!at || ![...open].some((el) => el.contains(at))) return;
      if (opener?.isConnected) opener.focus?.();
    };
  }, []);

  useEffect(() => {
    const inside = (target: Node | null) =>
      !!target && [...panels.current].some((el) => el.contains(target));
    const onDown = (e: MouseEvent) => {
      if (inside(e.target as Node)) return;
      if (e.type === 'mousedown' && opener?.contains(e.target as Node)) shutBy = { el: opener, at: performance.now() };
      onClose();
    };
    // A scroll or resize leaves the menu pointing at the wrong row. A panel
    // scrolling its own list moves nothing it is anchored to, and focusing an
    // entry below the fold scrolls it.
    const onScroll = (e: Event) => {
      if (!inside(e.target as Node)) onClose();
    };
    const onResize = () => onClose();
    document.addEventListener('mousedown', onDown, true);
    document.addEventListener('contextmenu', onDown, true);
    window.addEventListener('scroll', onScroll, true);
    window.addEventListener('resize', onResize);
    return () => {
      document.removeEventListener('mousedown', onDown, true);
      document.removeEventListener('contextmenu', onDown, true);
      window.removeEventListener('scroll', onScroll, true);
      window.removeEventListener('resize', onResize);
    };
  }, [onClose, opener]);

  if (!groups.some((g) => g.items.length > 0)) return null;

  return (
    <PanelsCtx.Provider value={panels}>
      <Panel
        spot={{ x: anchor.x, y: anchor.y, flipAt: anchor.flipAt, above: anchor.above }}
        groups={groups}
        label={label}
        minWidth={minWidth}
        holdFocus={holdFocus}
        start={start}
        onClose={onClose}
      />
    </PanelsCtx.Provider>
  );
}
