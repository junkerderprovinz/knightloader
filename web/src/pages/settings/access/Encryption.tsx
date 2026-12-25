import { useEffect, useState } from 'react';
import { componentText, type ToastSeverity } from '@glimstone/core';
import { AppPasswordCard } from '@glimstone/react/AppPasswordCard';
import { EncryptionCard } from '@glimstone/react/EncryptionCard';
import { ApiError } from '../../../lib/api';
import { fetchAppKey, newRecoveryCodes, setAppPassword, type AppKey } from '../../../lib/appKey';
import { useT } from '../../../lib/i18n';
import { signIn } from '../../../lib/signin/kit';

type Notify = (message: string, severity: ToastSeverity) => void;

/** useAppKey is how the key is kept, read again after every change on the sign-in tile. Undefined until read, null where it cannot be. */
export function useAppKey(): [AppKey | null | undefined, (key: AppKey) => void] {
  const [key, setKey] = useState<AppKey | null>();
  useEffect(() => {
    let live = true;
    const read = () =>
      void fetchAppKey().then(
        (k) => live && setKey(k),
        () => live && setKey((before) => before ?? null),
      );
    read();
    const stop = signIn.subscribe(read);
    return () => {
      live = false;
      stop();
    };
  }, []);
  return [key, setKey];
}

interface KeyCard {
  appKey: AppKey;
  onKey: (key: AppKey) => void;
  notify: Notify;
  hueIndex: number;
}

/** Encryption says whether what KnightLoader keeps is encrypted, and makes the recovery codes. */
export function Encryption({ appKey, onKey, notify, hueIndex, signedOff = false }: KeyCard & { signedOff?: boolean }) {
  const { t, lang } = useT();

  async function newCodes(password?: string) {
    try {
      const codes = await newRecoveryCodes(password);
      onKey({ ...appKey, codes: codes.length });
      return codes;
    } catch (e) {
      const code = e instanceof ApiError ? e.code : undefined;
      // The password question was closed.
      if (code === 'signInAgain') return null;
      if (code === 'passwordWrong') return 'wrongPassword' as const;
      if (code === 'throttled') return 'throttled' as const;
      throw new Error(t('signin.failed'));
    }
  }

  return (
    <EncryptionCard
      encryption={appKey}
      passwordSet={appKey.password}
      signedOff={signedOff}
      onNewCodes={newCodes}
      notify={notify}
      text={componentText(lang).encryptionCard}
      app="KnightLoader"
      hueIndex={hueIndex}
    />
  );
}

/** AppPassword is the password of the desktop app, which has no sign-in. */
export function AppPassword({ appKey, onKey, notify, hueIndex }: KeyCard) {
  const { t, lang } = useT();

  async function change(current: string, next: string) {
    try {
      onKey(await setAppPassword(current, next));
    } catch (e) {
      if (e instanceof ApiError && e.code === 'wrongPassword') return 'wrongPassword' as const;
      throw new Error(e instanceof ApiError && e.code === 'throttled' ? t('signin.errors.throttled', { retry: 5 }) : t('signin.failed'));
    }
  }

  return (
    <AppPasswordCard
      passwordSet={appKey.password}
      onPassword={change}
      notify={notify}
      text={componentText(lang).appPasswordCard}
      app="KnightLoader"
      hueIndex={hueIndex}
    />
  );
}
