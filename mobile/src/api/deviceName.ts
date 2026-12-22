// The name this phone goes by on the Instances page of every instance in its
// group: the one set in Settings, or else the device model Android reports,
// such as "Pixel 8".
import { Platform } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { reintroduceRelayClients } from './relayClient';

const KEY = 'knightloader-device-name';

// Read once, so the relay hello can take the name synchronously.
let chosen = '';
let loading: Promise<void> | null = null;

/** relay.MaxNameBytes: every hello has to fit the relay's first-frame limit. */
const MAX_NAME_BYTES = 200;

/** clipName cuts name to MAX_NAME_BYTES of UTF-8 at a whole character, as
 *  relay.ClipName does. */
export function clipName(name: string): string {
  let bytes = 0;
  let out = '';
  for (const ch of name) {
    const cp = ch.codePointAt(0)!;
    const size = cp < 0x80 ? 1 : cp < 0x800 ? 2 : cp < 0x10000 ? 3 : 4;
    if (bytes + size > MAX_NAME_BYTES) break;
    bytes += size;
    out += ch;
  }
  return out;
}

export function deviceName(): string {
  return chosen || modelName();
}

/** The name set in Settings, '' while the model name is in use. */
export function chosenDeviceName(): string {
  return chosen;
}

/** loadDeviceName reads the chosen name once. A watch pass without a screen
 *  may dial before the app has, so every relay client waits for it. */
export function loadDeviceName(): Promise<void> {
  // A read that fails leaves the model name rather than every relay call
  // failing with it.
  loading ??= AsyncStorage.getItem(KEY).then(
    (v) => {
      chosen = v ?? '';
    },
    () => {},
  );
  return loading;
}

/**
 * setDeviceName stores name, or goes back to the model name for ''. The relay
 * only reads a name from a connection's hello, so every connection says hello
 * again once its calls in flight are answered.
 */
export async function setDeviceName(name: string): Promise<void> {
  await loadDeviceName();
  const next = clipName(name.trim());
  if (next === chosen) return;
  chosen = next;
  if (next) await AsyncStorage.setItem(KEY, next);
  else await AsyncStorage.removeItem(KEY);
  reintroduceRelayClients();
}

export function modelName(): string {
  const { Model, Manufacturer } = Platform.constants as { Model?: string; Manufacturer?: string };
  const model = (Model ?? '').trim();
  // Some makers put the brand into the model name, others leave it out.
  const maker = (Manufacturer ?? '').trim();
  const name = maker && model && !model.toLowerCase().startsWith(maker.toLowerCase()) ? `${maker} ${model}` : model;
  return clipName(name || 'Android');
}

/** The Android this phone runs, such as "Android 16". */
export function androidName(): string {
  return `Android ${(Platform.constants as { Release: string }).Release}`;
}
