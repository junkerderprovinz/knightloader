import { useId, type ReactNode } from 'react';
import collector from './art/collector.svg?raw';
import drive from './art/drive.svg?raw';
import globe from './art/globe.svg?raw';
import router from './art/router.svg?raw';

/** The art engine's own motions; a part without one only comes in from its depth. */
export type PartMotion = 'pop' | 'turn' | 'draw' | 'burst';

/** The class a picture's svg takes so its parts come together from their depths and the whole tilts back flat. */
export const ART = 'glim-art glim-art-scene';

/**
 * Part is one layer of a picture. The higher its layer, the nearer it stands
 * and the further it travels as the picture comes together, and its own
 * motion waits for its turn after that. The motion sits on a group inside, so
 * the depth and the motion never replace each other.
 */
export function Part({ layer, motion, children }: { layer: number; motion?: PartMotion; children: ReactNode }) {
  return (
    <g data-part="" className={`glim-art-l${layer}`}>
      {motion ? <g className={`glim-art-${motion} glim-art-l${layer}`}>{children}</g> : children}
    </g>
  );
}

// The figures are drawn in GlimStone's picture palette and painted by the
// theme's art classes, each part on a layer of its own.
const FIGURES = { collector, drive, globe, router };

export type FigureName = keyof typeof FIGURES;

function unpack(svg: string) {
  const [vx, vy, vw, vh] = svg.match(/viewBox="([^"]+)"/)![1].split(' ').map(Number);
  return { vx, vy, vw, vh, inner: svg.replace(/^<svg[^>]*>/, '').replace(/<\/svg>\s*$/, '') };
}

const UNPACKED = Object.fromEntries(Object.entries(FIGURES).map(([name, svg]) => [name, unpack(svg)])) as Record<
  FigureName,
  ReturnType<typeof unpack>
>;

/**
 * Figure stands one of the drawn figures with its middle at x, y, `size` units
 * wide. Its ids get a prefix of their own, because a picture drawn twice for
 * wide and narrow cards would otherwise clip against the hidden copy.
 */
export function Figure({ name, x, y, size, dim }: { name: FigureName; x: number; y: number; size: number; dim?: boolean }) {
  const { vx, vy, vw, vh, inner } = UNPACKED[name];
  const own = `klf${useId().replace(/[^a-zA-Z0-9]/g, '')}-`;
  const scale = size / vw;
  return (
    <g
      transform={`translate(${x - size / 2} ${y - (vh * scale) / 2}) scale(${scale}) translate(${-vx} ${-vy})`}
      opacity={dim ? 0.45 : undefined}
      dangerouslySetInnerHTML={{ __html: inner.replaceAll('klf-', own) }}
    />
  );
}
