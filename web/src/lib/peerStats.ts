import { ApiError, fetchTasks, type Task } from './api';

/**
 * How an instance answers: online, waiting while it has not approved this one,
 * locked while a desktop app's window waits for the master password, and away.
 */
export type Reach = 'online' | 'waiting' | 'locked' | 'away';

export interface PeerStats {
  reach: Reach;
  active: number;
  total: number;
  speed: number;
}

/** Asks one instance for its live figures. */
export async function askPeer(base: string): Promise<PeerStats> {
  try {
    const list: Task[] = await fetchTasks(base);
    return {
      reach: 'online',
      active: list.filter((x) => x.status === 'running' || x.status === 'extracting').length,
      total: list.length,
      speed: list.reduce((s, x) => s + (x.status === 'running' ? x.speed : 0), 0),
    };
  } catch (e) {
    const code = e instanceof ApiError ? e.code : '';
    const reach = code === 'memberPending' ? 'waiting' : code === 'desktopLocked' ? 'locked' : 'away';
    return { reach, active: 0, total: 0, speed: 0 };
  }
}
