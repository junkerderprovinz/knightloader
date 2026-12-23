import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { SignInTile } from '@glimstone/react';
import { takeSignInCode, type SignInTileCard, type SignInVia, type ToastSeverity } from '@glimstone/core';
import { IDENTITY_PROVIDERS } from '@glimstone/core/identityProviders';
import { Card, Field, SectionTitle } from '../../components/ui';
import { fetchAccess, type AccessState } from '../../lib/api';
import { withBase } from '../../lib/basePath';
import { fmtDate } from '../../lib/format';
import { useT } from '../../lib/i18n';
import { reauthClient, signIn } from '../../lib/signin/kit';
import { addressPath } from '../../lib/signin/path';
import { TOKEN_LEVELS, words } from '../../lib/signin/words';
import { useToast, type ToastTone } from '../../lib/toast';
import { unusedProxyRanges } from '../../lib/trustedProxies';
import { AppPassword, Encryption, useAppKey } from './access/Encryption';
import { WindowLock } from './access/WindowLock';
import { useDraft } from './context';
import { ListArea, RowRefusal, SettingRow } from './controls';
import { ModuleToggle } from './ModuleToggle';

const TONE: Record<ToastSeverity, ToastTone> = { success: 'ok', warn: 'info', fail: 'fail' };

// What stands under the password, the switch and the encryption. The accounts
// card stays out, since KnightLoader has one account.
const WAYS_IN: SignInTileCard[] = ['askPassword', 'twoFactor', 'passkeys', 'sessions', 'tokens'];

// GlimStone's rows take the page's size, which is a step larger than a settings row.
const TILE = 'glim-signin-tile [&_.glim-field-row]:text-body';

export function Access() {
  // An old link to the pairing section lands on the page that holds it.
  if (useLocation().hash === '#pairing') return <Navigate to="/settings/pairing" replace />;

  return (
    <div className="flex flex-col gap-10">
      <Passwords />
      <Proxies />
    </div>
  );
}

/**
 * Passwords holds what lets somebody in and what the password encrypts. The
 * desktop app has a password of its own in place of the sign-in, which shows
 * there only while an older password still closes it. With the sign-in turned
 * off the other ways in wait for it, and the password stays, since it also
 * encrypts the data.
 */
function Passwords() {
  const { t, lang } = useT();
  const { toast } = useToast();
  const [appKey, setAppKey] = useAppKey();
  const access = useSignInAccess();
  // A test sign-in comes back here with what the sign-in service said.
  const [arrived] = useState(takeSignInCode);
  const text = useMemo(() => words(t, lang).tileText(addressPath(t)), [t, lang]);
  const notify = (message: string, severity: ToastSeverity) => toast(message, TONE[severity]);

  if (appKey === undefined || access === undefined) return null;
  const { via, hasServices } = access;
  // The card shows only for a service that is set up, so that it can be turned
  // off. KnightLoader does not offer to add the first one.
  const waysIn: SignInTileCard[] = hasServices ? [...WAYS_IN, 'services'] : WAYS_IN;

  const tile = (cards: SignInTileCard[], hueStart: number, code?: typeof arrived) => (
    <SignInTile
      api={reauthClient}
      text={text}
      lang={lang}
      app="KnightLoader"
      providers={IDENTITY_PROVIDERS}
      cards={cards}
      scopes={[...TOKEN_LEVELS]}
      notify={notify}
      returnTo={withBase('/settings/access')}
      arrived={code}
      time={(iso) => fmtDate(iso)}
      hueStart={hueStart}
    />
  );
  const card = { onKey: setAppKey, notify };
  // Two changes share the card. The wrappers are boxes, since a dot needs one to stand on.
  const encryption = (drawn: ReactNode) => (
    <div data-new="encryption">
      <div data-new="recovery-codes">{drawn}</div>
    </div>
  );
  const signedOff = via === 'noSignIn';

  if (appKey?.ownPassword) {
    return (
      <div className={TILE}>
        <AppPassword appKey={appKey} hueIndex={0} {...card} />
        {encryption(<Encryption appKey={appKey} hueIndex={1} {...card} />)}
        <WindowLock hue={2} passwordSet={appKey.password} />
        {via !== 'open' && tile(['password', 'signIn', ...waysIn], 3, arrived)}
      </div>
    );
  }
  return (
    <div className={TILE}>
      {tile(['password'], 0)}
      {via !== 'open' && <div data-new="sign-in-switch">{tile(['signIn'], 1)}</div>}
      {appKey && encryption(<Encryption appKey={appKey} hueIndex={2} signedOff={signedOff} {...card} />)}
      {!signedOff && tile(waysIn, 3, arrived)}
    </div>
  );
}

/**
 * useSignInAccess is how this browser came in and whether a sign-in service is
 * set up, read again after every change on the tile. Undefined until read.
 */
function useSignInAccess(): { via: SignInVia | null; hasServices: boolean } | undefined {
  const [access, setAccess] = useState<{ via: SignInVia | null; hasServices: boolean }>();
  useEffect(() => {
    let live = true;
    const read = async () => {
      const [me, services] = await Promise.all([signIn.me(), signIn.services()]);
      if (live) setAccess({ via: me.ok ? me.value.via : null, hasServices: services.ok && services.value.length > 0 });
    };
    void read();
    const stop = signIn.subscribe(() => void read());
    return () => {
      live = false;
      stop();
    };
  }, []);
  return access;
}

/**
 * Proxies holds the reverse proxies whose addresses count, and the door Sonarr
 * and Radarr use with an API token.
 */
function Proxies() {
  const [access, setAccess] = useState<AccessState | null>(null);
  const { t } = useT();

  useEffect(() => {
    fetchAccess()
      .then(setAccess)
      .catch(() => setAccess(null));
  }, []);

  return (
    <Card hue={5} className="flex flex-col gap-5">
      <SectionTitle>{t('settings.nav.network')}</SectionTitle>
      <TrustedProxiesField behindProxy={access?.behindProxy ?? false} />
      <ModuleToggle id="downloadclient" hue={5} hint={t('settings.modules.about.downloadclient')} />
    </Card>
  );
}

/**
 * TrustedProxiesField names the reverse proxies whose X-Forwarded-For the
 * sign-in reads for the client address. It saves with the settings, and shows
 * only once a proxy is in front or the list has entries.
 */
function TrustedProxiesField({ behindProxy }: { behindProxy: boolean }) {
  const { t } = useT();
  const { cfg, patch } = useDraft();
  // Once shown, the field stays while its last line is deleted.
  const [kept, setKept] = useState(false);
  const wanted = behindProxy || cfg.trustedProxies.length > 0;
  if (wanted && !kept) setKept(true);
  const unused = unusedProxyRanges(cfg.trustedProxies);
  if (!wanted && !kept) return null;
  return (
    <div className="flex flex-col gap-1.5">
      <Field label={t('settings.access.trustedProxies')} hint={t('settings.access.trustedProxiesHint')}>
        <ListArea rows={3} dir="ltr" lines={cfg.trustedProxies} onLines={(trustedProxies) => patch({ trustedProxies })} />
      </Field>
      {unused.length > 0 && (
        <p className="text-xs text-statusWarn">
          {t('settings.access.trustedProxiesUnused', { entries: unused.join(', ') })}
        </p>
      )}
      <RowRefusal field="trustedProxies" className="pb-0" />
    </div>
  );
}
