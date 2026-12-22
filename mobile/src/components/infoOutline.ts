/** The grid the (i) is drawn on. */
export const INFO_GRID = 16;

/**
 * The outline of the (i) as an SVG path. `inset` moves it inwards by half a
 * ring's width, and `leaf` rounds only the top left and bottom right corners.
 */
export function infoOutline(corner: number, { inset = 0, leaf = false }: { inset?: number; leaf?: boolean } = {}): string {
  const near = inset;
  const far = INFO_GRID - inset;
  const r = Math.max(0, Math.min(corner, INFO_GRID / 2) - inset);
  const other = leaf ? 0 : r;
  const arc = (radius: number, x: number, y: number) => (radius ? `A${radius} ${radius} 0 0 1 ${x} ${y}` : '');
  return [
    `M${near + r} ${near}`,
    `H${far - other}`,
    arc(other, far, near + other),
    `V${far - r}`,
    arc(r, far - r, far),
    `H${near + other}`,
    arc(other, near, far - other),
    r ? `V${near + r}` : '',
    arc(r, near + r, near),
    'Z',
  ].join('');
}
