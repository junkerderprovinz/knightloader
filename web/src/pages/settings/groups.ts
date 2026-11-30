import type { FeaturePage } from './features';

export type SettingsGroupId = 'app' | 'downloading' | 'services' | 'connection' | 'system';

/** The settings pages in the groups the navigation shows them in, in their order. */
export const SETTINGS_GROUPS: readonly { id: SettingsGroupId; pages: readonly string[] }[] = [
  { id: 'app', pages: ['look', 'appearance', 'shortcuts'] },
  {
    id: 'downloading',
    pages: ['downloads', 'collector', 'archives', 'rules', 'torrents', 'resolvers', 'automation'],
  },
  { id: 'services', pages: ['accounts', 'integrations', 'browsertools'] },
  { id: 'connection', pages: ['network', 'pairing', 'instances', 'access'] },
  { id: 'system', pages: ['advanced', 'health', 'help'] },
];

const groupOf = new Map(SETTINGS_GROUPS.flatMap((g) => g.pages.map((id) => [id, g.id] as const)));

/**
 * groupPages sorts the pages the server lists into their groups. A page no
 * group names, which a newer server may send, joins the group of the page the
 * server lists before it, so it still shows up near its neighbours.
 */
export function groupPages(pages: readonly FeaturePage[]): { id: SettingsGroupId; pages: FeaturePage[] }[] {
  const placed = new Map<SettingsGroupId, FeaturePage[]>();
  let last: SettingsGroupId = SETTINGS_GROUPS[0].id;
  for (const page of pages) {
    last = groupOf.get(page.id) ?? last;
    placed.set(last, [...(placed.get(last) ?? []), page]);
  }
  const rank = (p: FeaturePage) => {
    const at = SETTINGS_GROUPS.find((g) => g.id === groupOf.get(p.id))?.pages.indexOf(p.id) ?? -1;
    return at === -1 ? Infinity : at;
  };
  return SETTINGS_GROUPS.filter((g) => placed.has(g.id)).map((g) => ({
    id: g.id,
    pages: placeAfterNeighbours(placed.get(g.id)!, rank),
  }));
}

/** The group's named pages in the group's order, each unnamed one behind the page it followed. */
function placeAfterNeighbours(pages: FeaturePage[], rank: (p: FeaturePage) => number): FeaturePage[] {
  const named = pages.filter((p) => rank(p) !== Infinity).sort((a, b) => rank(a) - rank(b));
  const out = [...named];
  pages.forEach((page, i) => {
    if (rank(page) !== Infinity) return;
    const before = pages.slice(0, i).reverse().find((p) => out.includes(p));
    out.splice(before ? out.indexOf(before) + 1 : 0, 0, page);
  });
  return out;
}
