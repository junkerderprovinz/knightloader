import type { Task } from './api';
import { goTimeMs } from './countdown';

const names = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

const groupOf = (t: Task): string => t.package || t.name;

/**
 * inQueueOrder sorts waiting links the way the server starts them within one
 * priority: by position, then the package that was started first, then by name.
 * It mirrors waitOrderLocked in internal/app/app_queue.go.
 */
export function inQueueOrder(tasks: Task[]): Task[] {
  const since = new Map<string, number>();
  for (const t of tasks) {
    const at = goTimeMs(t.queuedAt) ?? goTimeMs(t.createdAt) ?? 0;
    since.set(groupOf(t), Math.min(at, since.get(groupOf(t)) ?? at));
  }
  return [...tasks].sort(
    (a, b) =>
      a.position - b.position ||
      since.get(groupOf(a))! - since.get(groupOf(b))! ||
      names.compare(groupOf(a), groupOf(b)) ||
      names.compare(a.name, b.name) ||
      a.createdAt.localeCompare(b.createdAt),
  );
}
