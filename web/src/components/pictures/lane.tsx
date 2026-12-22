// The form the pictures of an order share: one lane down the left edge, a
// station per entry and its name beside it. The priority order, the captcha
// chain and the rule list are drawn from these parts, so they read alike.
import { useId, type ReactNode } from 'react';
import { Kit, Lit, fitWidth, type KitName } from './art';
import { Answer, Hop, litFrom, type Loop } from './station';

export const WIDTH = 320;
export const LANE = 22;
/** Where whatever travels comes in, above the first station. */
export const ENTRY = 20;
export const FIRST = 64;
export const PITCH = 36;
export const RADIUS = 11;

/** How far down the picture station `i` stands. */
export const stopAt = (i: number) => FIRST + i * PITCH;

/** Track is a way something can take, drawn before anything takes it. */
export function Track({ d }: { d: string }) {
  return <path d={d} className="kl-art-track" />;
}

/** BelowEntry hides what it holds across the entry's square, so a track never shows through the open rings of the link. */
export function BelowEntry({ children }: { children: ReactNode }) {
  const id = `entry${useId().replace(/[^\w-]/g, '')}`;
  const half = RADIUS * 1.1;
  return (
    <>
      <mask id={id} maskUnits="userSpaceOnUse" x={-WIDTH} y={-WIDTH} width={WIDTH * 3} height={WIDTH * 20}>
        <rect x={-WIDTH} y={-WIDTH} width={WIDTH * 3} height={WIDTH * 20} fill="#fff" />
        <rect x={LANE - half} y={ENTRY - half} width={half * 2} height={half * 2} fill="#000" />
      </mask>
      <g mask={`url(#${id})`}>{children}</g>
    </>
  );
}

/** Entry is the place the traveller comes from: the thing that comes in, a link unless it says otherwise. */
export function Entry({ thing = 'link' }: { thing?: KitName }) {
  return <Kit name={thing} x={LANE} y={ENTRY} width={fitWidth(thing, RADIUS * 2.2)} />;
}

/** numbered is a station's face that says its place in the order, in the colour role it is handed. */
export const numbered = (n: number) => (role: string) => (
  <text y="4" textAnchor="middle" fontSize="11" fontWeight="700" className={`glim-num glim-art-fill-${role}`}>
    {n}
  </text>
);

/**
 * Stop is one station, a flat disc with its shade band. One that takes the
 * traveller waits in stone and takes the accent in one step at `at`, with a
 * ring and a small hop; in a still frame it stands in the accent. One that is
 * passed stays stone, and one that is switched off is an empty, dashed place.
 */
export function Stop({
  x = LANE,
  y,
  state,
  face,
  tone = 'accent',
  at,
  loop,
  still,
}: {
  x?: number;
  y: number;
  state: 'takes' | 'passed' | 'off';
  /** What stands in the station, drawn in the colour role it is handed. */
  face: (role: string) => ReactNode;
  /** What a station that takes the traveller turns, the accent unless it says a verdict. */
  tone?: 'accent' | 'ok' | 'fail';
  /** When the traveller arrives, as a share of the loop. */
  at: number;
  loop: Loop;
  still: boolean;
}) {
  const answers = state === 'takes' && !still;
  return (
    <g transform={`translate(${x} ${y})`}>
      {answers && <Answer radius={RADIUS} at={at} loop={loop} />}
      <g>
        {answers && <Hop at={at} loop={loop} />}
        {state === 'off' ? (
          <circle r={RADIUS} fill="none" className="kl-art-place" />
        ) : (
          <Lit tone="stone" shape={{ cx: 0, cy: 0, r: RADIUS }} />
        )}
        <g opacity={state === 'off' ? 0.6 : undefined}>{face('detail')}</g>
        {state === 'takes' && (
          <g opacity={still ? undefined : 0}>
            {!still && <animate attributeName="opacity" {...litFrom(at, loop)} {...loop.smil} />}
            {tone === 'fail' ? <FailDisc /> : <Lit tone={tone} shape={{ cx: 0, cy: 0, r: RADIUS }} />}
            {face('cut')}
          </g>
        )}
      </g>
    </g>
  );
}

/** A station that turns a link away, in the failing state's colour with its shade band. */
function FailDisc() {
  const k = RADIUS / Math.SQRT2;
  return (
    <>
      <circle r={RADIUS} className="kl-art-fill-fail-shade" />
      <path d={`M${-k} ${k}A${RADIUS} ${RADIUS} 0 0 1 ${k} ${-k}Z`} className="kl-art-fill-fail" />
    </>
  );
}

/**
 * Name is the words beside a station: what it is and, under it, a note such as
 * why it is passed. `quiet` sets the name back for a station nothing reaches,
 * `onOpen` makes the words the button that opens what the station stands for,
 * and `actions` are the row's own buttons just after the words.
 */
export function Name({
  x = LANE + 22,
  y,
  quiet = false,
  note,
  onOpen,
  actions,
  children,
}: {
  x?: number;
  y: number;
  quiet?: boolean;
  note?: ReactNode;
  onOpen?: () => void;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const words = (
    <>
      {/* dir="auto": a hoster login's row is a host name. */}
      <span dir="auto" className={`block truncate text-[13px] leading-[15px] ${quiet ? 'text-stone-textMuted' : 'text-stone-text'}`}>
        {children}
      </span>
      {note && <span className="block truncate text-meta leading-[14px] text-stone-textMuted">{note}</span>}
    </>
  );
  const named = onOpen ? (
    <button
      type="button"
      onClick={onOpen}
      aria-haspopup="dialog"
      className="flex h-full w-full min-w-0 flex-col justify-center rounded-[var(--radius-control)] text-start
        transition-colors hover:bg-hover"
    >
      {words}
    </button>
  ) : (
    <div className="flex h-full min-w-0 flex-col justify-center">{words}</div>
  );
  // A row's badge is 2rem high, a little more than the words need.
  const height = actions ? 32 : 30;
  return (
    <foreignObject x={x} y={y - height / 2} width={WIDTH - x - 2} height={height}>
      {actions ? (
        <div className="flex h-full min-w-0 items-center gap-1.5">
          <div className="h-full min-w-0">{named}</div>
          <div className="glim-row-actions flex shrink-0 items-center gap-0.5">{actions}</div>
        </div>
      ) : (
        named
      )}
    </foreignObject>
  );
}
