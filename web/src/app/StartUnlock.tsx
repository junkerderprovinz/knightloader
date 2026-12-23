import { SignInCard } from '@glimstone/react';
import { useMemo } from 'react';
import { ApiError, openStart } from '../lib/api';
import { useT } from '../lib/i18n';
import { signIn } from '../lib/signin/kit';
import { words } from '../lib/signin/words';
import logoUrl from '../assets/logo.svg';

/**
 * StartUnlock is the page of a server that cannot open its data folder, as
 * after a move to another machine. It is drawn as the sign-in page, which
 * comes after it where the app asks for one.
 */
export function StartUnlock({ onOpen }: { onOpen: () => void }) {
  const { t, lang } = useT();
  const w = useMemo(() => words(t, lang), [t, lang]);

  async function open({ password }: { password: string }) {
    try {
      await openStart(password);
    } catch (e) {
      const code = e instanceof ApiError ? e.code : undefined;
      if (code === 'startSecret') return { error: t('startLock.wrong') };
      return { error: code === 'throttled' ? t('auth.tooMany') : t('signin.failed') };
    }
    if (!(await started())) return { error: t('signin.failed') };
    onOpen();
    return { ok: true };
  }

  return (
    <SignInCard
      logo={logoUrl}
      appName="KnightLoader"
      text={{ ...w.card(), password: t('startLock.secret'), signIn: t('startLock.open'), signingIn: t('startLock.opening') }}
      labelKeys={{ signIn: 'startLock.open' }}
      note={t('startLock.waiting')}
      idPrefix="kl-start"
      autoFocus
      onSignIn={open}
    />
  );
}

/** started waits until the app behind the page answers. */
async function started(): Promise<boolean> {
  for (let i = 0; i < 120; i++) {
    const r = await signIn.options();
    if (r.ok && !waitsForKey(r.value)) return true;
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  return false;
}

/** waitsForKey reports whether an answer to the sign-in's options comes from a server whose data is locked. */
export function waitsForKey(offer: object): boolean {
  return 'waitsFor' in offer && offer.waitsFor === 'key';
}
