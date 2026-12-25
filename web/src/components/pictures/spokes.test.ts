import { expect, it } from 'vitest';

import { spokeLayout, type Spoke } from './spokes';

const sizes = { pitch: 50, hub: 34, node: 18 };

/** How close the line of one spoke comes to the middle of another node. */
function clearance(line: Spoke, node: Spoke): number {
  const [ax, ay] = line.from;
  const [dx, dy] = [line.to[0] - ax, line.to[1] - ay];
  const along = ((node.x - ax) * dx + (node.y - ay) * dy) / (dx * dx + dy * dy);
  const at = Math.min(1, Math.max(0, along));
  return Math.hypot(ax + at * dx - node.x, ay + at * dy - node.y);
}

it.each(['wide', 'narrow'] as const)('keeps every line of a %s picture clear of the other nodes', (shape) => {
  const { spokes } = spokeLayout(shape, 12, sizes);
  for (const line of spokes)
    for (const node of spokes) if (node !== line) expect(clearance(line, node)).toBeGreaterThan(sizes.node);
});
