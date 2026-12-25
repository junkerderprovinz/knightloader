// The key that encrypts what the data folder holds: internal/api/routes_key.go.
import type { EncryptionKey } from '@glimstone/core';
import { json } from './api';

export interface AppKey extends EncryptionKey {
  /** The password is the desktop app's own, set on its card rather than by the sign-in. */
  ownPassword: boolean;
  /** A password is set, though it may not encrypt anything until the next sign-in. */
  password: boolean;
}

const send = (method: string, path: string, body: unknown) =>
  fetch('/api/key' + path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });

export async function fetchAppKey(): Promise<AppKey> {
  return json<AppKey>(await fetch('/api/key'));
}

/** setAppPassword sets the desktop app's password, or removes it when password is empty. */
export async function setAppPassword(current: string, password: string): Promise<AppKey> {
  return json<AppKey>(await send('PUT', '/password', { current, password }));
}

/** newRecoveryCodes makes new codes in place of the ones before. Without a sign-in to vouch for the reader it takes the password. */
export async function newRecoveryCodes(password?: string): Promise<string[]> {
  return (await json<{ codes: string[] }>(await send('POST', '/codes', { password }))).codes;
}
