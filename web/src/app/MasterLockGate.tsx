import { SignInCard } from '@glimstone/react';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { Card } from '../components/ui';
import { ApiError, onDesktopLocked } from '../lib/api';
import { isDesktop, onMasterLock } from '../lib/desktop';
import { useT } from '../lib/i18n';
import { fetchMasterStatus, noteActivity, unlock } from '../lib/masterPassword';
import { words } from '../lib/signin/words';
import logoUrl from '../assets/logo.svg';

// How often a window in use tells the app so, which keeps the idle lock away.
const ACTIVITY_EVERY_MS = 30_000;

type Gate = 'loading' | 'open' | 'locked';

/**
 * MasterLockGate shows the unlock screen while the desktop app's window
 * is locked. Anywhere else, and on a desktop without a password, it shows the
 * app at once.
 */
export function MasterLockGate({ children }: { children: ReactNode }) {
  const [gate, setGate] = useState<Gate>(isDesktop() ? 'loading' : 'open');

  useEffect(() => {
    if (!isDesktop()) return;
    void fetchMasterStatus().then((s) => setGate(s?.locked ? 'locked' : 'open'));
    const offEvent = onMasterLock((locked) => {
      // A page let in again starts over, so nothing from before the lock stays.
      if (locked) setGate('locked');
      else location.reload();
    });
    // Another instance and a start that waits for its key refuse with the same status.
    const offRefusal = onDesktopLocked(() => {
      void fetchMasterStatus().then((s) => {
        if (s?.locked) setGate('locked');
      });
    });
    return () => {
      offEvent();
      offRefusal();
    };
  }, []);

  useEffect(() => {
    if (gate !== 'open' || !isDesktop()) return;
    let last = 0;
    const note = () => {
      const now = Date.now();
      if (now - last < ACTIVITY_EVERY_MS) return;
      last = now;
      void noteActivity();
    };
    const kinds = ['pointerdown', 'keydown', 'wheel'] as const;
    for (const k of kinds) window.addEventListener(k, note, { passive: true });
    return () => {
      for (const k of kinds) window.removeEventListener(k, note);
    };
  }, [gate]);

  if (gate === 'loading') return null;
  if (gate === 'locked') return <UnlockScreen />;
  return <>{children}</>;
}

/** UnlockScreen asks for the desktop app's password on the sign-in page's card; the small windows point to the main one. */
export function UnlockScreen() {
  const { t, lang } = useT();
  const w = useMemo(() => words(t, lang), [t, lang]);

  if (window.location.pathname === '/tray') {
    return (
      <div className="flex min-h-screen items-center justify-center p-6">
        <Card hue={5} className="flex w-full max-w-sm flex-col gap-5">
          <img src={logoUrl} alt="" className="mx-auto h-16 w-16" />
          <h1 className="text-center text-lg font-semibold text-stone-text">{t('unlock.title')}</h1>
          <p className="text-center text-sm text-stone-textSub">{t('unlock.elsewhere')}</p>
        </Card>
      </div>
    );
  }

  async function open({ password }: { password: string }) {
    try {
      await unlock(password);
    } catch (e) {
      return { error: e instanceof ApiError && e.code === 'masterWrong' ? t('signin.errors.wrongPassword') : t('signin.failed') };
    }
    location.reload();
    return { ok: true };
  }

  return (
    <SignInCard
      logo={logoUrl}
      appName="KnightLoader"
      text={{ ...w.card(), password: t('signin.password'), signIn: t('unlock.submit'), signingIn: t('unlock.submit') }}
      labelKeys={{ signIn: 'startLock.open' }}
      note={t('unlock.title')}
      idPrefix="kl-master"
      autoFocus
      onSignIn={open}
    />
  );
}
