import { relayClientOf } from './client';
import { currentConnection } from './moved';
import { followGroup, type AwayInstance, type BehindDevice, type Route } from './away';
import { fetchGroupRoster, type GroupApp, type GroupRoster } from './groupApps';
import type { ServerConnection } from './types';
import { followGroupChange, listConnections, listDismissed, newConnectionId } from '../storage/connections';

/** How the phone sees an instance from another one of its group, which opens its window. */
export interface Reach {
  opener: ServerConnection;
  route: Route;
}

export interface GroupsView {
  apps: GroupApp[];
  away: AwayInstance[];
  behind: BehindDevice[];
  /** By instance id, for every instance another one of its group reaches. */
  reach: Record<string, Reach>;
  /** Whether the saved list changed. */
  changed: boolean;
}

const groupOf = (c: ServerConnection) => JSON.stringify([c.relayUrl, c.relayKey]);

/**
 * followGroups reads every group the saved connections belong to and brings
 * the saved list in line with it, the way the web UI lists the group: an
 * instance that joined later, or was away while this phone joined, appears on
 * its own, and one taken out of the group goes. `reachable` comes default
 * first, and the phones and extensions shown are those the first of it lists.
 *
 * A group whose connections left the list since the caller read it is not
 * followed: dialling it would open its relay again, under a new id if it
 * took this phone out, with no connection left to close it.
 */
export async function followGroups(read: ServerConnection[], answering: ServerConnection[]): Promise<GroupsView> {
  const still = new Set((await listConnections()).map((c) => groupOf(currentConnection(c))));
  // A group that moved while the caller read the list is followed where it went.
  const saved = read.map(currentConnection).filter((c) => still.has(groupOf(c)));
  const reachable = answering.map(currentConnection).filter((c) => still.has(groupOf(c)));
  const first = await fetchGroupRoster(reachable);
  const groups = new Map<string, ServerConnection[]>();
  for (const c of saved) {
    groups.set(groupOf(c), [...(groups.get(groupOf(c)) ?? []), c]);
  }
  const answered = reachable.map((c) => c.instanceId);
  const dismissed = await listDismissed();
  const away: AwayInstance[] = [];
  const behind: BehindDevice[] = [];
  const reach: Record<string, Reach> = {};
  const added: ServerConnection[] = [];
  const dropped: string[] = [];
  const renamed = new Map<string, string>();
  for (const [key, mine] of groups) {
    const keyed = mine.find((c) => c.relayFrameKey);
    if (!keyed?.relayFrameKey) continue;
    const peerAuthKey = mine.find((c) => c.peerAuthKey)?.peerAuthKey;
    const roster: GroupRoster =
      first.from && groupOf(first.from) === key
        ? first
        : await fetchGroupRoster(reachable.filter((c) => groupOf(c) === key));
    away.push(...(roster.away ?? []));
    behind.push(...roster.behind);
    const opener = roster.from;
    if (opener) for (const [id, route] of Object.entries(roster.routes)) reach[id] = { opener, route };
    const client = await relayClientOf(keyed, keyed.relayFrameKey);
    const change = followGroup({
      saved: mine,
      // An announce that did not open names nothing anybody can vouch for, so
      // it adds no connection and keeps none.
      live: [...client.siblings().filter((s) => s.sealed), ...(roster.members ?? [])],
      away: roster.away,
      behind: roster.behind.map((b) => b.id),
      answered,
      settled: client.settled(),
      dismissed,
    });
    for (const f of change.add) {
      added.push({
        kind: 'relay',
        id: newConnectionId(),
        name: f.name,
        relayUrl: keyed.relayUrl,
        relayKey: keyed.relayKey,
        relayFrameKey: keyed.relayFrameKey,
        ...(peerAuthKey ? { peerAuthKey } : {}),
        instanceId: f.instanceId,
      });
    }
    dropped.push(...change.drop);
    for (const r of change.rename) renamed.set(r.id, r.name);
  }
  const changed = added.length > 0 || dropped.length > 0 || renamed.size > 0;
  if (changed) await followGroupChange(added, dropped, renamed);
  return { apps: first.apps, away, behind, reach, changed };
}
