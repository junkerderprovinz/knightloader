import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { Button, Card, FieldError, PasswordInput } from '../components/ui';
import { ApiError, onDesktopLocked } from '../lib/api';
import { isDesktop, onMasterLock } from '../lib/desktop';
import { useT } from '../lib/i18n';
import { IconForward } from '../lib/icons';
import { fetchMasterStatus, noteActivity, unlock } from '../lib/masterPassword';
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
    const offRefusal = onDesktopLocked(() => setGate('locked'));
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

/** UnlockScreen asks for the desktop app's password; the small windows point to the main one. */
export function UnlockScreen() {
  const { t } = useT();
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const main = window.location.pathname !== '/tray';

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!password || busy) return;
    setBusy(true);
    setError('');
    try {
      await unlock(password);
      location.reload();
    } catch (err) {
      setBusy(false);
      setError(err instanceof ApiError && err.code === 'masterWrong' ? t('signin.errors.wrongPassword') : t('signin.failed'));
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center p-6">
      <Card hue={5} className="flex w-full max-w-sm flex-col gap-5">
        <img src={logoUrl} alt="" className="mx-auto h-16 w-16" />
        <h1 className="text-center text-lg font-semibold text-stone-text">{t('unlock.title')}</h1>
        {main ? (
          <form className="flex flex-col gap-4" onSubmit={submit}>
            <label className="flex flex-col gap-1.5 text-sm text-stone-text">
              {t('signin.password')}
              <PasswordInput
                id="kl-master-unlock"
                value={password}
                onChange={setPassword}
                autoComplete="current-password"
                showLabel={t('common.showPassword')}
                hideLabel={t('common.hidePassword')}
                autoFocus
                invalid={!!error}
                describedBy={error ? 'kl-master-unlock-error' : undefined}
              />
            </label>
            {error && (
              <FieldError id="kl-master-unlock-error" role="alert">
                {error}
              </FieldError>
            )}
            <Button type="submit" icon={<IconForward />} className="w-full" disabled={!password || busy}>
              {t('unlock.submit')}
            </Button>
          </form>
        ) : (
          <p className="text-center text-sm text-stone-textSub">{t('unlock.elsewhere')}</p>
        )}
      </Card>
    </div>
  );
}
