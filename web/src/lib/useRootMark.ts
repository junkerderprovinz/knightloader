import { useInsertionEffect } from 'react';

const holders = new Map<string, number>();

/**
 * useRootMark keeps an attribute on the document's root while the component is
 * mounted, for styles that reach across the page. A `:root:has(…)` rule with a
 * target below the root would do the same, but WebKit then styles the whole
 * page again whenever a node comes or goes, as in a long list.
 */
export function useRootMark(name: `data-${string}`, on = true): void {
  // Before any layout effect, so a list that measures its rows already sees it.
  useInsertionEffect(() => {
    if (!on) return;
    holders.set(name, (holders.get(name) ?? 0) + 1);
    document.documentElement.setAttribute(name, '');
    return () => {
      const left = (holders.get(name) ?? 1) - 1;
      holders.set(name, left);
      if (left === 0) document.documentElement.removeAttribute(name);
    };
  }, [name, on]);
}
