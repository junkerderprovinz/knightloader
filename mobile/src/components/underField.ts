/** The room to the field and to every edge of the window. */
const GAP = 8;

interface Bounds {
  width: number;
  /** Where the status bar ends and the navigation bar begins. */
  top: number;
  bottom: number;
}

/**
 * underField places what a field opens, as GlimStone's UnderField does: below
 * the field and ending where it ends, above it where the window has no room
 * below, and beside it in a window too low for both.
 */
export function underField(
  field: { x: number; y: number; w: number; h: number },
  size: { w: number; h: number },
  { width, top, bottom }: Bounds,
  rtl: boolean,
): { left: number; top: number } {
  const below = field.y + field.h + GAP;
  const above = field.y - GAP - size.h;
  const fitsBelow = below + size.h <= bottom - GAP;
  const fitsAbove = above >= top + GAP;
  const beside = rtl ? field.x + field.w + GAP : field.x - GAP - size.w;
  const fitsBeside = beside >= GAP && beside + size.w <= width - GAP;
  const inside = (v: number, from: number, to: number) => Math.max(from, Math.min(to, v));
  const aligned = rtl ? field.x : field.x + field.w - size.w;
  return {
    left: inside(!fitsBelow && !fitsAbove && fitsBeside ? beside : aligned, GAP, width - GAP - size.w),
    top: inside(
      fitsBelow ? below : fitsAbove ? above : field.y + (field.h - size.h) / 2,
      top + GAP,
      bottom - GAP - size.h,
    ),
  };
}
