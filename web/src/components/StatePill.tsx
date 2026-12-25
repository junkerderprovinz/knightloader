// The state mark of a card or a row: a word or two on the wash of their state.
import { badgeClassName } from '@glimstone/core';
import { useTooltip } from './ui';

type Tone = 'ok' | 'warn' | 'fail' | 'neutral';

/** StatePill says in a word or two where something stands. `tip` holds the
 *  sentence behind the word, which a pointer or the keyboard opens on the pill
 *  itself. */
export function StatePill({ label, tone, tip }: { label: string; tone: Tone; tip?: string }) {
  const hint = useTooltip<HTMLSpanElement>(tip);
  return (
    <span
      data-glim="Badge"
      {...(tip ? hint.triggerProps : {})}
      className={`${badgeClassName({ tone })} ${tip ? 'cursor-help' : ''}`}
    >
      {label}
      {hint.node}
    </span>
  );
}
