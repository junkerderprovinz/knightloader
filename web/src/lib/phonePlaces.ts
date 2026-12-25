import { useHidden } from './sidebarPrefs';

/** What the bottom bar has room for (GlimStone, "The bottom bar"). */
const PLACES = 4;

/**
 * usePhonePlaces is the addresses the phone's bar leads to: the rail's own
 * pages in its order, as many as there is room for. The rest open from the
 * settings, which have a page for each of them.
 */
export function usePhonePlaces(): string[] {
  const hideOverview = useHidden('overview');
  const hideInstances = useHidden('instances');
  const hideAccounts = useHidden('accounts');
  return [
    ...(hideOverview ? [] : ['/']),
    '/downloads',
    '/collector',
    ...(hideInstances ? [] : ['/instances']),
    ...(hideAccounts ? [] : ['/accounts']),
  ].slice(0, PLACES);
}

let last: string | null = null;

/** rememberPlace keeps the place of the bar that was open last, which a page opened from it leads back to. */
export function rememberPlace(path: string): void {
  last = path;
}

export const lastPlace = (places: string[]): string => (last !== null && places.includes(last) ? last : places[0]);
