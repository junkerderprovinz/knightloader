// Starting links from the collector when some of them are offline or already in
// the list: the instance answers how many before anything moves, the person
// answers, and the answers go back on the same start call, as on the web
// interface's Start buttons (web/src/lib/useStartTasks.ts).

type Answer = 'include' | 'exclude';

/** The answers to the questions that were asked, as POST /api/tasks/start takes them. */
export interface StartAnswers {
  offline?: Answer;
  dupes?: Answer;
  remember: boolean;
}

export type StartChoice = { offline: 'ask'; dupes: 'ask' } | StartAnswers;

/** How many links each question is about, and how many start either way. */
export interface StartCounts {
  offline: number;
  dupes: number;
  others: number;
}

/** The part of a start's answer this file reads. */
interface Counted {
  started: number;
  askOffline?: number;
  askDupes?: number;
  others?: number;
  offlineLeft?: number;
  offlineRemoved?: number;
  dupesLeft?: number;
  dupesRemoved?: number;
}

/**
 * startWithQuestion offers to ask, puts the questions when the instance has
 * any, and starts again with the answers. It resolves to null when the
 * questions were cancelled, which started nothing. An instance too old for them
 * never sends a count, and its first answer is the result.
 */
export async function startWithQuestion<R extends Counted>(
  start: (choice: StartChoice) => Promise<R>,
  ask: (counts: StartCounts) => Promise<StartAnswers | null>,
): Promise<R | null> {
  const first = await start({ offline: 'ask', dupes: 'ask' });
  if (!first.askOffline && !first.askDupes) return first;
  const answers = await ask({ offline: first.askOffline ?? 0, dupes: first.askDupes ?? 0, others: first.others ?? 0 });
  return answers ? start(answers) : null;
}

/**
 * keptLine is the catalogue key of the line a start that moved nothing shows
 * because its links stayed behind or were thrown away, or null.
 */
export function keptLine(r: Counted): 'downloads.startLeft' | 'downloads.startRemoved' | null {
  if (r.started > 0) return null;
  if (r.offlineRemoved || r.dupesRemoved) return 'downloads.startRemoved';
  if (r.offlineLeft || r.dupesLeft) return 'downloads.startLeft';
  return null;
}
