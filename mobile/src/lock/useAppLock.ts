import { useCallback, useEffect, useRef, useState } from 'react';
import { AppState } from 'react-native';
import { KnightAppLock } from '../../modules/app-lock';
import { AWAY_MS, shouldLockOnReturn } from './lockDecision';
import { useAppLockSetting } from './lockSetting';

// The time since the phone started, which setting its clock does not change.
const elapsed = () => KnightAppLock?.elapsed() ?? 0;

// Android times the absence a little shorter than AppState does, and a return
// it misses would show the app for a moment before the lock closes.
const COVER_MS = AWAY_MS - 2000;

export interface AppLock {
  locked: boolean;
  /** Whether the lock is switched on, false until the stored switch is read. */
  on: boolean;
  /** Counts the locks, so each gets a screen of its own. */
  turn: number;
  unlock: () => void;
}

/**
 * useAppLock keeps the app locked until the phone's own screen lock has been
 * given. It starts locked, so nothing shows before the stored switch is read,
 * and asks again after a long stay in the background. ground is the colour the
 * windows wear on such a return until the lock is up. worded says that title
 * and detail are in the app's language, which the phone's dialog waits for.
 */
export function useAppLock(title: string, detail: string, ground: string, worded: boolean): AppLock {
  const { ready, enabled } = useAppLockSetting();
  const [{ locked, turn }, setLock] = useState({ locked: true, turn: 0 });
  const asking = useRef(false);
  const leftAt = useRef<number | null>(null);
  const open = useCallback(() => setLock((l) => (l.locked ? { ...l, locked: false } : l)), []);

  const unlock = useCallback(() => {
    if (asking.current || !KnightAppLock) return;
    asking.current = true;
    KnightAppLock.confirm(title, detail)
      .then((ok) => ok && open())
      .catch(() => {})
      .finally(() => {
        asking.current = false;
      });
  }, [title, detail, open]);

  useEffect(() => {
    if (ready && !enabled) open();
  }, [ready, enabled, open]);

  useEffect(() => {
    if (ready) KnightAppLock?.hideContent(enabled);
  }, [ready, enabled]);

  useEffect(() => {
    KnightAppLock?.coverAfter(enabled && !locked ? COVER_MS : 0, ground);
    if (!locked) KnightAppLock?.uncover();
  }, [enabled, locked, ground]);

  useEffect(() => {
    const sub = AppState.addEventListener('change', (next) => {
      if (next === 'background') {
        leftAt.current = elapsed();
      } else if (next === 'active') {
        if (shouldLockOnReturn({ enabled, asking: asking.current, leftAt: leftAt.current, now: elapsed() })) {
          setLock((l) => ({ locked: true, turn: l.turn + 1 }));
        } else {
          KnightAppLock?.uncover();
        }
        leftAt.current = null;
      }
    });
    return () => sub.remove();
  }, [enabled]);

  useEffect(() => {
    if (locked && ready && enabled && worded) unlock();
  }, [locked, turn, ready, enabled, worded, unlock]);

  return { locked, on: ready && enabled, turn, unlock };
}
