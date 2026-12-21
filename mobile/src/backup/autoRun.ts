import AsyncStorage from '@react-native-async-storage/async-storage';
import { Directory, File } from 'expo-file-system';
import * as SecureStore from 'expo-secure-store';
import { storedLook } from '../theme/AppearanceContext';
import { storedMotion } from '../theme/MotionContext';
import { AUTO_DEFAULTS, copiesIn, copyName, nextRun, pruned, type AutoPrefs } from './autoBackup';
import { backupText } from './phoneSettings';

// The automatic settings backup runs on the watch's passes: the app's check
// while it is in front and the service's headless task while it is not. There
// is no alarm of its own, so a copy that falls due while neither runs is made
// on the next pass.

const PREFS_KEY = 'knightloader-auto-backup';
// A secret, so the keystore rather than AsyncStorage.
const PASSWORD_KEY = 'knightloader-backup-password';

export async function loadAuto(): Promise<AutoPrefs> {
  const raw = await AsyncStorage.getItem(PREFS_KEY).catch(() => null);
  return { ...AUTO_DEFAULTS, ...(raw ? (JSON.parse(raw) as Partial<AutoPrefs>) : {}) };
}

export async function saveAuto(patch: Partial<AutoPrefs>): Promise<AutoPrefs> {
  const next = { ...(await loadAuto()), ...patch };
  await AsyncStorage.setItem(PREFS_KEY, JSON.stringify(next));
  return next;
}

export async function backupPassword(): Promise<string> {
  return (await SecureStore.getItemAsync(PASSWORD_KEY)) ?? '';
}

/** setBackupPassword keeps password for backups and exports; '' removes it. */
export async function setBackupPassword(password: string): Promise<void> {
  if (password) await SecureStore.setItemAsync(PASSWORD_KEY, password);
  else await SecureStore.deleteItemAsync(PASSWORD_KEY);
}

/** The password a backup locks the keys with, '' to leave them out. */
export async function keysPassword(prefs: AutoPrefs): Promise<string> {
  return prefs.keys ? backupPassword() : '';
}

/**
 * copyNow writes a copy into the chosen folder unless the newest one already
 * holds the same, and removes the copies past the number kept.
 */
async function copyNow(prefs: AutoPrefs): Promise<Partial<AutoPrefs>> {
  const look = { ...(await storedLook()), motion: await storedMotion() };
  const { text, digest } = await backupText(look, await keysPassword(prefs));
  if (digest === prefs.digest) return {};
  const folder = new Directory(prefs.folder!);
  const now = new Date();
  folder.createFile(copyName(now), 'application/json').write(text);
  const files = folder.list().filter((f) => f instanceof File);
  const old = new Set(pruned(files.map((f) => f.name), prefs.keep));
  for (const f of files) if (old.has(f.name)) f.delete();
  return { made: now.getTime(), digest, stored: storedIn(folder) };
}

/** storedIn counts the copies a folder holds. */
export function storedIn(folder: Directory): number {
  return copiesIn(
    folder
      .list()
      .filter((f) => f instanceof File)
      .map((f) => f.name),
  );
}

let running: Promise<void> | null = null;

/** backupIfDue makes the copy on plan once it is due. Overlapping calls share one run. */
export function backupIfDue(): Promise<void> {
  running ??= (async () => {
    const prefs = await loadAuto();
    const due = nextRun(prefs);
    if (due === null || due > Date.now()) return;
    try {
      await saveAuto({ ...(await copyNow(prefs)), checked: Date.now(), failedAt: null, failed: null });
    } catch (e) {
      await saveAuto({ failedAt: Date.now(), failed: (e as Error).message });
    }
  })().finally(() => {
    running = null;
  });
  return running;
}

/** backupBeforeImport keeps a copy of what an import is about to replace,
 *  while automatic backups are on. */
export async function backupBeforeImport(): Promise<void> {
  const prefs = await loadAuto();
  if (!prefs.on || !prefs.folder) return;
  await saveAuto(await copyNow(prefs));
}
