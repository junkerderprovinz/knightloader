import type { ServerConnection } from '../api/types';
import type { NotifyPrefs } from '../watch/prefs';
import { base64Decode, base64Encode, bytesToUtf8, utf8ToBytes } from '../api/base64';
import { DEFAULT_RELAY_URL } from '../api/seedphrase';
import { DamagedAge, lockAge, openAge, readHeader } from './age';

// The settings backup as one JSON file. The keys of the connections never go
// into it in the clear: they travel locked with age to a password, or not at
// all, and a restore without them asks for each group's twelve words.

export const SETTINGS_KIND = 'knightloader-settings';
export const SETTINGS_VERSION = 1;
export const SETTINGS_NAME = 'knightloader-settings.json';

// The choices alone. Whether Android was asked for the permission belongs to
// the phone that asked.
const NOTICES = [
  'captcha',
  'finished',
  'failed',
  'unpacked',
  'unpackFailed',
  'accountPaused',
  'accountBack',
  'stay',
] as const satisfies readonly (keyof NotifyPrefs)[];

export type NotifyChoices = Partial<Pick<NotifyPrefs, (typeof NOTICES)[number]>>;

/** A saved connection without its keys, and the group whose keys it shares. */
export interface FiledConnection {
  id: string;
  name: string;
  relayUrl: string;
  instanceId: string;
  group: number;
}

/** The keys of one group, and the member key this phone uses in it where the
 *  group gave it one of its own. */
export interface GroupKeys {
  /** The relay these keys are for. A backup of an older version lacks it. */
  relayUrl?: string;
  relayKey: string;
  relayFrameKey?: string;
  peerAuthKey?: string;
  memberKey?: string;
}

/** What the password locks: every group's keys, by group number, and this
 *  phone's own member key. */
export interface Secrets {
  memberKey?: string;
  groups: GroupKeys[];
}

/** This phone's member keys as storage/relayIdentity.ts keeps them. */
export interface Identity {
  memberKey: string | null;
  /** By relay key. */
  groupKeys: Record<string, string>;
}

export interface FiledLook {
  /** The look chosen on this phone, as AppearanceContext stores it. */
  look: Record<string, unknown>;
  /** The look put away while the instance's is worn. */
  shelf: Record<string, unknown> | null;
  disco: boolean;
  oled: boolean;
  /** The picture over the locked app. */
  lockScene: string;
  motion: string;
}

export interface PhoneSettings {
  /** null follows the phone's language. */
  language: string | null;
  appearance: FiledLook;
  notifications: NotifyChoices;
  /** Empty while the phone goes by its model name. */
  deviceName: string;
  connections: FiledConnection[];
  defaultConnection: string | null;
  /** The instances somebody took off this phone's list. */
  dismissed: string[];
}

export interface SettingsBackup extends PhoneSettings {
  kind: typeof SETTINGS_KIND;
  version: number;
  /** The age file of the keys in base64, as ArrowLoop carries its own. */
  secrets?: { age: string };
}

/** splitKeys takes the keys off the connections and numbers their groups. */
export function splitKeys(list: ServerConnection[], identity: Identity): { connections: FiledConnection[]; secrets: Secrets } {
  const groups: GroupKeys[] = [];
  const connections = list.map((c) => {
    let group = groups.findIndex((g) => g.relayUrl === c.relayUrl && g.relayKey === c.relayKey);
    if (group < 0) {
      group = groups.length;
      groups.push({ relayUrl: c.relayUrl, relayKey: c.relayKey, memberKey: identity.groupKeys[c.relayKey] });
    }
    groups[group].relayFrameKey ??= c.relayFrameKey;
    groups[group].peerAuthKey ??= c.peerAuthKey;
    return { id: c.id, name: c.name, relayUrl: c.relayUrl, instanceId: c.instanceId, group };
  });
  return {
    connections,
    secrets: {
      memberKey: identity.memberKey ?? undefined,
      groups,
    },
  };
}

/** joinKeys puts the keys back on the connections, and the relay the lock names
 *  for them, which the readable part of a file could have changed. A group
 *  without keys leaves its connections out. */
export function joinKeys(connections: FiledConnection[], secrets: Secrets): ServerConnection[] {
  return connections.flatMap((c) => {
    const keys = secrets.groups[c.group];
    if (!keys) return [];
    return [
      {
        kind: 'relay' as const,
        id: c.id,
        name: c.name,
        relayUrl: keys.relayUrl ?? c.relayUrl,
        relayKey: keys.relayKey,
        relayFrameKey: keys.relayFrameKey,
        peerAuthKey: keys.peerAuthKey,
        instanceId: c.instanceId,
      },
    ];
  });
}

export function identityOf(secrets: Secrets): Identity {
  const groupKeys: Record<string, string> = {};
  for (const g of secrets.groups) if (g?.memberKey) groupKeys[g.relayKey] = g.memberKey;
  return { memberKey: secrets.memberKey ?? null, groupKeys };
}

/** groupsOf lists each group with its relay and the names of its instances,
 *  for the question that asks for its words. */
export function groupsOf(connections: FiledConnection[]): { group: number; relayUrl: string; names: string[] }[] {
  const groups = new Map<number, { group: number; relayUrl: string; names: string[] }>();
  for (const c of connections) {
    const g = groups.get(c.group) ?? { group: c.group, relayUrl: c.relayUrl, names: [] };
    g.names.push(c.name);
    groups.set(c.group, g);
  }
  return [...groups.values()].sort((a, b) => a.group - b.group);
}

/** foreignRelays lists the relays of a backup other than the project's, which
 *  the question before the import names. */
export function foreignRelays(connections: FiledConnection[]): string[] {
  return [...new Set(connections.map((c) => c.relayUrl))].filter((url) => url !== DEFAULT_RELAY_URL);
}

export async function lockSecrets(
  secrets: Secrets,
  password: string,
  random: (n: number) => Uint8Array,
  workFactor?: number,
): Promise<string> {
  const locked = await lockAge(Uint8Array.from(utf8ToBytes(JSON.stringify(secrets))), password, random, workFactor);
  return base64Encode(Array.from(locked));
}

export const hasLockedKeys = (backup: SettingsBackup): boolean => !!backup.secrets?.age;

/** openSecrets opens the keys of a locked backup, or throws WrongPassword or
 *  DamagedAge. */
export async function openSecrets(backup: SettingsBackup, password: string): Promise<Secrets> {
  const opened = await openAge(Uint8Array.from(base64Decode(backup.secrets?.age ?? '')), password);
  try {
    const secrets = JSON.parse(bytesToUtf8(Array.from(opened))) as Secrets;
    if (!Array.isArray(secrets.groups)) throw new Error('no groups');
    return secrets;
  } catch {
    throw new DamagedAge('the keys inside do not read');
  }
}

export function settingsFile(settings: PhoneSettings, lockedSecrets?: string): string {
  const { look, shelf, disco, oled, lockScene, motion } = settings.appearance;
  const file: SettingsBackup = {
    kind: SETTINGS_KIND,
    version: SETTINGS_VERSION,
    language: settings.language,
    appearance: { look, shelf, disco, oled, lockScene, motion },
    notifications: choices(settings.notifications),
    deviceName: settings.deviceName,
    connections: settings.connections,
    defaultConnection: settings.defaultConnection,
    dismissed: settings.dismissed,
    secrets: lockedSecrets ? { age: lockedSecrets } : undefined,
  };
  return JSON.stringify(file, null, 2);
}

export type ReadFile = { backup: SettingsBackup } | { refused: 'kind' | 'version' | 'damaged' };

/** readSettingsFile reads a backup this app wrote, and refuses any other file,
 *  any other version and a lock it could not open with any password. A value
 *  of the wrong type is left out. */
export function readSettingsFile(text: string): ReadFile {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return { refused: 'kind' };
  }
  if (!isRecord(raw) || raw.kind !== SETTINGS_KIND) return { refused: 'kind' };
  if (raw.version !== SETTINGS_VERSION) return { refused: 'version' };
  const look = isRecord(raw.appearance) ? raw.appearance : {};
  const backup: SettingsBackup = {
    kind: SETTINGS_KIND,
    version: SETTINGS_VERSION,
    language: typeof raw.language === 'string' ? raw.language : null,
    appearance: {
      look: isRecord(look.look) ? look.look : {},
      shelf: isRecord(look.shelf) ? look.shelf : null,
      disco: look.disco === true,
      oled: look.oled === true,
      lockScene: typeof look.lockScene === 'string' ? look.lockScene : '',
      motion: typeof look.motion === 'string' ? look.motion : '',
    },
    notifications: choices(isRecord(raw.notifications) ? raw.notifications : {}),
    deviceName: typeof raw.deviceName === 'string' ? raw.deviceName : '',
    connections: Array.isArray(raw.connections) ? raw.connections.filter(isFiled) : [],
    defaultConnection: typeof raw.defaultConnection === 'string' ? raw.defaultConnection : null,
    dismissed: Array.isArray(raw.dismissed) ? raw.dismissed.filter((id): id is string => typeof id === 'string') : [],
  };
  if (isRecord(raw.secrets) && typeof raw.secrets.age === 'string') {
    try {
      readHeader(Uint8Array.from(base64Decode(raw.secrets.age)));
    } catch {
      return { refused: 'damaged' };
    }
    backup.secrets = { age: raw.secrets.age };
  }
  return { backup };
}

function choices(from: Record<string, unknown>): NotifyChoices {
  const out: NotifyChoices = {};
  for (const k of NOTICES) if (typeof from[k] === 'boolean') out[k] = from[k];
  return out;
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

function isFiled(v: unknown): v is FiledConnection {
  return (
    isRecord(v) &&
    typeof v.id === 'string' &&
    typeof v.name === 'string' &&
    typeof v.relayUrl === 'string' &&
    typeof v.instanceId === 'string' &&
    Number.isInteger(v.group) &&
    (v.group as number) >= 0
  );
}
