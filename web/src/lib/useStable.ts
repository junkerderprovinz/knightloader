import { useCallback, useLayoutEffect, useRef } from 'react';

/**
 * useStable returns one function for the component's life that calls the latest
 * `fn`, so a memoised child keeps its props. For event handlers only: during a
 * render it still calls the last one.
 */
export function useStable<A extends unknown[], R>(fn: (...args: A) => R): (...args: A) => R {
  const latest = useRef(fn);
  useLayoutEffect(() => {
    latest.current = fn;
  });
  return useCallback((...args: A) => latest.current(...args), []);
}
