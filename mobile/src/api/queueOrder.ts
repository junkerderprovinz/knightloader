import type { Task } from './types';

const names = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

const SETTLED_OR_COLLECTED = ['collected', 'done', 'error'];

const groupOf = (t: Task): string => t.package || t.name;

/**
 * inQueueOrder puts the waiting links first, in the order of
 * web/src/lib/queueOrder.ts, and leaves the rest by position.
 */
export function inQueueOrder(tasks: Task[]): Task[] {
  const waiting = tasks.filter((t) => !SETTLED_OR_COLLECTED.includes(t.status));
  const rest = tasks.filter((t) => SETTLED_OR_COLLECTED.includes(t.status));
  const since = new Map<string, number>();
  for (const t of waiting) {
    const at = Date.parse(t.queuedAt ?? t.createdAt);
    since.set(groupOf(t), Math.min(at, since.get(groupOf(t)) ?? at));
  }
  waiting.sort(
    (a, b) =>
      a.position - b.position ||
      since.get(groupOf(a))! - since.get(groupOf(b))! ||
      names.compare(groupOf(a), groupOf(b)) ||
      names.compare(a.name, b.name) ||
      a.createdAt.localeCompare(b.createdAt),
  );
  return [...waiting, ...rest.sort((a, b) => a.position - b.position)];
}
