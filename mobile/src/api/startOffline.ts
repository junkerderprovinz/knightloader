// Starting links from the collector when a check has found some of them
// offline: the instance answers how many before anything moves, the person
// answers, and the answer goes back on the same start call, as on the web
// interface's Start buttons (web/src/lib/useStartTasks.ts).

/** An answer to the question, as POST /api/tasks/start takes it. */
export interface OfflineAnswer {
  offline: 'include' | 'exclude';
  remember: boolean;
}

export type OfflineChoice = { offline: 'ask' } | OfflineAnswer;

/** The part of a start's answer this file reads. */
interface Counted {
  started: number;
  ask?: number;
  others?: number;
  offlineLeft?: number;
  offlineRemoved?: number;
}

/**
 * startWithQuestion offers to ask, puts the question when the instance has one,
 * and starts again with the answer. It resolves to null when the question was
 * cancelled, which started nothing. An instance too old for the question never
 * sends a count, and its first answer is the result.
 */
export async function startWithQuestion<R extends Counted>(
  start: (choice: OfflineChoice) => Promise<R>,
  ask: (offline: number, others: number) => Promise<OfflineAnswer | null>,
): Promise<R | null> {
  const first = await start({ offline: 'ask' });
  if (!first.ask) return first;
  const answer = await ask(first.ask, first.others ?? 0);
  return answer ? start(answer) : null;
}

/**
 * offlineLine is the catalogue key of the line a start that moved nothing shows
 * because its offline links stayed behind or were thrown away, or null.
 */
export function offlineLine(r: Counted): 'downloads.startOfflineLeft' | 'downloads.startOfflineRemoved' | null {
  if (r.started > 0) return null;
  if (r.offlineRemoved) return 'downloads.startOfflineRemoved';
  if (r.offlineLeft) return 'downloads.startOfflineLeft';
  return null;
}
