// Hoster logins for the headless JD sidecar (see internal/hosterauth). Saving
// writes the credential into JD's account config through its Remote API, and
// JD's hoster plugin performs the login; JD's own UI is never shown. Each login
// is a connection row in the accounts page's list that says what JD makes of
// it, and this file adds the host picker. The picker offers no debrid service:
// KnightLoader speaks to each of those itself. useHosterLogins holds the
// window open over the logins, so the rows and the windows can stand apart.
//
// The sites signed into through the browser (internal/sitelogin) are added
// from the same picker and stand under the logins: each says where it signs
// in, or how to sign in, tests its session, signs in again in the sign-in
// browser, and opens SiteLoginDialog rather than a password form.
import { pageLang } from '../lib/picker';
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react';
import {
  type HosterHost,
  type HosterLogin,
  type SiteLogin,
  addSiteLogin,
  checkSiteLogin,
  fetchHosterHosts,
  fetchHosterLogins,
  fetchSiteLogins,
  removeHosterLogin,
  removeSiteLogin,
  saveHosterLogin,
  setHosterLoginEnabled,
} from '../lib/api';
import { useT, type TranslationKey } from '../lib/i18n';
import { en } from '../lib/locales/en';
import { fmtDate } from '../lib/format';
import { type SignInWays, nextStep, siteForHost, signedIn, sourceNote, stateNote, readsBrowsers } from '../lib/siteLogins';
import { useToast } from '../lib/toast';
import { Button, ConfirmButton, LabelBadge, Modal, TextInput } from './ui';
import { type AccountTraffic, ADD_HUE, LIST_HUE, ServiceConnection, TrafficLine, placeLine, planLine, switchAction } from './AccountConnection';
import { IconBack, IconCheck, IconClose, IconSave, IconSignIn, IconTrash } from '../lib/icons';
import { BrandPicker, type Brand } from './BrandPicker';
import { catalogBrands } from './CatalogTiles';
import { ownLogo, ownTile } from './OwnLogos';
import { DOWNLOAD_PROVIDERS, type DownloadProviderId } from '../lib/catalogs/downloadProviders';
import { catalogEntry } from '../lib/catalogs/catalog';
import { IconCloud } from '../lib/glyphs';
import { SiteLoginDialog } from './SiteLoginDialog';
import type { ConnectionTest } from './ConnectionRow';
import { SignInBrowserWindow, SignInHereButton, useSignInBrowserAvailable } from './SignInBrowserWindow';
import { SettingRow } from '../pages/settings/controls';

// SITE_BRAND sets a site's tile in the picker apart from a hoster of the same
// name.
const SITE_BRAND = 'site:';

// Faster than the 30s account health poll, since a new login moves from queued
// to active or rejected within seconds to minutes.
const POLL_MS = 8000;

// The login window follows a login JD is still checking more closely, since
// somebody is looking at it.
const TEST_POLL_MS = 2000;

/** The window open over the logins and the sites. */
export type HosterWindow =
  | { kind: 'add' }
  | { kind: 'edit'; login: HosterLogin }
  | { kind: 'site'; site: SiteLogin }
  | { kind: 'browseSite'; site: SiteLogin }
  | { kind: 'browseLogin'; login: HosterLogin }
  | { kind: 'removeLogin'; login: HosterLogin }
  | { kind: 'removeSite'; site: SiteLogin };

/** HosterLogins is the logins, the sites signed into through the browser and the host list. */
export interface HosterLogins {
  logins: HosterLogin[] | null;
  sites: SiteLogin[];
  /** Where this instance can get a sign-in from, which the sites' rows tell. */
  ways: SignInWays;
  hosts: HosterHost[];
  load: () => Promise<void>;
  toggle: (row: HosterLogin, enabled: boolean) => Promise<void>;
  toggleAll: (enabled: boolean) => Promise<void>;
  remove: (host: string) => Promise<void>;
  putSite: (site: SiteLogin) => void;
  /** addSite gives a site its row and answers with it, or with nothing when that failed. */
  addSite: (site: SiteLogin) => Promise<SiteLogin | undefined>;
  removeSite: (site: SiteLogin) => Promise<void>;
  open: HosterWindow | null;
  setOpen: (open: HosterWindow | null) => void;
  /** openSite opens a site's window, or the sign-in browser where that is the only way in. */
  openSite: (site: SiteLogin) => void;
}

/**
 * useHosterLogins polls the logins for the accounts page. onEnabledHosts hears
 * the switched-on hosts after every load, since each is a row on the priority
 * card.
 */
export function useHosterLogins(onEnabledHosts?: (hosts: string) => void): HosterLogins {
  const { t } = useT();
  const { toast } = useToast();
  const [logins, setLogins] = useState<HosterLogin[] | null>(null);
  const [sites, setSites] = useState<SiteLogin[]>([]);
  const [hosts, setHosts] = useState<HosterHost[]>([]);
  const [open, setOpen] = useState<HosterWindow | null>(null);

  const load = useCallback(async () => {
    void fetchSiteLogins().then(setSites, () => {});
    try {
      const rows = await fetchHosterLogins();
      setLogins(rows);
      onEnabledHosts?.(
        rows
          .filter((r) => r.enabled)
          .map((r) => r.host)
          .sort()
          .join(','),
      );
    } catch {
      // A missed poll keeps the previous rows.
    }
  }, [onEnabledHosts]);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [load]);

  useEffect(() => {
    void fetchHosterHosts()
      .then(setHosts)
      .catch(() => {});
  }, []);

  // Optimistic; the reload corrects the rows once JD has reconciled.
  async function switchHosts(hosts: string[], enabled: boolean) {
    const changing = new Set(hosts);
    setLogins((cur) => cur?.map((x) => (changing.has(x.host) ? { ...x, enabled } : x)) ?? cur);
    try {
      await Promise.all(hosts.map((host) => setHosterLoginEnabled(host, enabled)));
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
    await load();
  }

  const toggle = (row: HosterLogin, enabled: boolean) => switchHosts([row.host], enabled);
  const toggleAll = (enabled: boolean) =>
    switchHosts((logins ?? []).filter((l) => l.enabled !== enabled).map((l) => l.host), enabled);

  async function remove(host: string) {
    try {
      await removeHosterLogin(host);
      toast(t('accounts.hoster.removed'), 'info');
      await load();
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
  }

  const putSite = useCallback((site: SiteLogin) => setSites((cur) => cur.map((x) => (x.id === site.id ? site : x))), []);

  async function addSite(site: SiteLogin) {
    try {
      const added = await addSiteLogin(site.id);
      putSite(added);
      return added;
    } catch {
      toast(t('common.loadFailed'), 'fail');
      return undefined;
    }
  }

  async function removeSite(site: SiteLogin) {
    try {
      putSite(await removeSiteLogin(site.id));
      toast(t('accounts.hoster.removed'), 'info');
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
  }

  const ways = { readsBrowsers: readsBrowsers(sites) };
  // Where KnightLoader reads no browser, the sign-in window is the only way in,
  // so a site nobody signed in to opens it at once instead of a window that points to it.
  const openSite = (site: SiteLogin) =>
    setOpen(!ways.readsBrowsers && !signedIn(site) ? { kind: 'browseSite', site } : { kind: 'site', site });
  return { logins, sites, ways, hosts, load, toggle, toggleAll, remove, putSite, addSite, removeSite, open, setOpen, openSite };
}

/**
 * signInPageOf is a hoster login's own sign-in page as the sign-in browser
 * opens it. Only the window's title and logo read more than the id.
 */
function signInPageOf(login: HosterLogin): SiteLogin {
  return {
    id: login.signInSite ?? '',
    name: login.host,
    host: login.host,
    loginUrl: '',
    domains: [],
    state: login.status === 'active' ? 'signedIn' : 'signedOut',
    unreadable: [],
    readsBrowsers: false,
    listed: true,
  };
}

/** hosterTraffic is the allowance line for one login. A stated remainder
 *  with no total is still shown, as Keep2Share's daily traffic is; only a
 *  login the hoster said nothing about shows none. */
function hosterTraffic(row: HosterLogin): AccountTraffic | undefined {
  const max = row.trafficMax ?? 0;
  const left = row.trafficLeft ?? 0;
  const known = row.trafficKnown || left > 0 || max > 0;
  if (!known) return undefined;
  return {
    used: max > 0 ? Math.max(0, max - left) : 0,
    limit: max,
    left,
    leftKnown: max <= 0,
    resetsAt: row.quotaReset,
  };
}

/** HosterLoginRows is the logins and the sites signed into as rows of the page's list. */
export function HosterLoginRows({ data }: { data: HosterLogins }) {
  const browserHere = useSignInBrowserAvailable();
  const { setOpen } = data;
  return (
    <>
      {[...(data.logins ?? [])].sort(byHost).map((login) => (
        <HosterConnection
          key={login.host}
          login={login}
          onToggle={(v) => void data.toggle(login, v)}
          onEdit={() => setOpen({ kind: 'edit', login })}
          onRemove={() => setOpen({ kind: 'removeLogin', login })}
          onSignInHere={browserHere && login.signInSite ? () => setOpen({ kind: 'browseLogin', login }) : undefined}
        />
      ))}
      {data.sites
        .filter((s) => s.listed)
        .sort(byName)
        .map((site) => (
          <SiteConnection
            key={site.id}
            site={site}
            ways={data.ways}
            onChanged={data.putSite}
            onEdit={() => data.openSite(site)}
            onRemove={() => setOpen({ kind: 'removeSite', site })}
            onSignInHere={browserHere ? () => setOpen({ kind: 'browseSite', site }) : undefined}
          />
        ))}
    </>
  );
}

/** HosterLoginWindows is the window open over the logins and the sites, if any. */
export function HosterLoginWindows({ data }: { data: HosterLogins }) {
  const { open, setOpen } = data;
  const close = () => setOpen(null);
  switch (open?.kind) {
    case 'add':
    case 'edit':
      return (
        <HosterLoginDialog
          hosts={data.hosts}
          sites={data.sites}
          existing={data.logins ?? []}
          editing={open.kind === 'edit' ? open.login : undefined}
          onClose={close}
          onSaved={data.load}
          onPickSite={(site) => {
            close();
            void data.addSite(site).then((next) => next && data.openSite(next));
          }}
        />
      );
    case 'site':
      return <SiteLoginDialog site={open.site} ways={data.ways} hue={LIST_HUE} onChanged={data.putSite} onClose={close} />;
    case 'browseSite':
      return <SignInBrowserWindow site={open.site} hue={LIST_HUE} onChanged={data.putSite} onClose={close} />;
    case 'browseLogin':
      return <SignInBrowserWindow site={signInPageOf(open.login)} hue={LIST_HUE} onChanged={() => void data.load()} onClose={close} />;
    case 'removeLogin':
      return (
        <ConfirmRemoveLogin
          name={open.login.host}
          onCancel={close}
          onConfirm={() => {
            close();
            void data.remove(open.login.host);
          }}
        />
      );
    case 'removeSite':
      return (
        <ConfirmRemoveLogin
          name={open.site.name}
          onCancel={close}
          onConfirm={() => {
            close();
            void data.removeSite(open.site);
          }}
        />
      );
    default:
      return null;
  }
}

function byHost(a: HosterLogin, b: HosterLogin): number {
  return a.host.localeCompare(b.host, pageLang(), { sensitivity: 'base' });
}

function byName(a: SiteLogin, b: SiteLogin): number {
  return a.name.localeCompare(b.name, pageLang(), { sensitivity: 'base' });
}

/** ConfirmRemoveLogin asks first, since a stored password or session cannot be read back. */
function ConfirmRemoveLogin({
  name,
  onCancel,
  onConfirm,
}: {
  name: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useT();
  return (
    <Modal
      title={t('accounts.remove')}
      hue={LIST_HUE}
      onClose={onCancel}
      footer={
        <>
          {/* Matches the debrid card's confirmation footer. */}
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onCancel} />
          <ConfirmButton verb="remove" label={t('accounts.remove')} icon={<IconTrash width={16} height={16} />} onConfirm={onConfirm} />
        </>
      }
    >
      <p className="text-sm text-stone-text">{t('accounts.removeConfirm', { name })}</p>
    </Modal>
  );
}

/**
 * loginDetail words why a login is queued or rejected, from its code where
 * this build knows it and in the server's sentence otherwise.
 */
function loginDetail(t: (key: TranslationKey) => string, login: HosterLogin): string | undefined {
  const key = `accounts.hoster.detail.${login.code ?? ''}` as TranslationKey;
  return login.code && key in en ? t(key) : login.detail;
}

/**
 * SiteConnection is a site signed into through the browser as a connection
 * row: its badge says whether its session works, with who it signs in as and
 * where the session came from behind it, and a row without a working session
 * says the one step that signs it in. Test asks the site whether the session
 * still holds.
 */
function SiteConnection({
  site,
  ways,
  onChanged,
  onEdit,
  onRemove,
  onSignInHere,
}: {
  site: SiteLogin;
  ways: SignInWays;
  onChanged: (site: SiteLogin) => void;
  onEdit: () => void;
  onRemove: () => void;
  /** Opens the sign-in browser on the site, to refresh a session or switch accounts. */
  onSignInHere?: () => void;
}) {
  const { t } = useT();
  const [test, setTest] = useState<ConnectionTest>();
  const note = stateNote(site);
  const from = sourceNote(site);
  const step = nextStep(site, ways);
  const working = signedIn(site);

  async function runTest() {
    setTest({ busy: true });
    try {
      const next = await checkSiteLogin(site.id);
      onChanged(next);
      const found = stateNote(next);
      // A site that did not answer leaves the session in use, which is neither verdict.
      const tone = next.state === 'signedIn' ? 'ok' : next.state === 'unchecked' ? undefined : 'danger';
      setTest({ tone, title: t(found.key, found.vars) });
    } catch {
      setTest({ tone: 'danger', title: t('common.loadFailed') });
    }
  }

  const about = [
    t(note.key, note.vars),
    from && t(from.key, from.vars),
    site.expires && t('siteLogins.runsUntil', { date: fmtDate(site.expires) }),
  ].filter((line): line is string => !!line);
  return (
    <ServiceConnection
      name={site.name}
      host={site.host}
      status={placeLine(site.name, site.host)}
      badges={
        working ? (
          <LabelBadge tone="ok" label={t('siteLogins.signedIn')} tip={about.map((line) => (
              <span key={line} className="block">
                {line}
              </span>
            ))} />
        ) : (
          <LabelBadge tone="fail" label={t(note.key, note.vars)} />
        )
      }
      test={test}
      text={{ test: t('siteLogins.test'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={
        onSignInHere && [{ id: 'sign-in-here', label: t('signInBrowser.signInHere'), icon: <IconSignIn />, onClick: onSignInHere }]
      }
      onTest={site.state === 'signedOut' ? undefined : () => void runTest()}
      onEdit={onEdit}
      onRemove={onRemove}
    >
      {!working && from && <p className="glim-connection-status">{t(from.key, from.vars)}</p>}
      {step && <p className="glim-connection-status">{t(step.key, step.vars)}</p>}
    </ServiceConnection>
  );
}

/**
 * HosterConnection is one login as a connection row: once JD has signed in
 * with it, its badge says so with the plan and how long it runs behind it, and
 * a bar shows what is left of its traffic; otherwise the row says why not. A
 * login waiting for a code or a sign-in has its own word, since that names the
 * person's next step.
 */
function HosterConnection({
  login,
  onToggle,
  onEdit,
  onRemove,
  onSignInHere,
}: {
  login: HosterLogin;
  onToggle: (enabled: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
  /** Opens the sign-in browser on the hoster's own sign-in page. */
  onSignInHere?: () => void;
}) {
  const { t } = useT();
  const off = !login.enabled || login.status === 'off';
  const refused = login.signInHere
    ? 'accounts.hoster.status.needsSignIn'
    : login.askCode
      ? 'accounts.hoster.status.needsCode'
      : 'accounts.hoster.status.rejected';
  const plan = planLine(t, login.tier, login.expiry);
  const badge = off ? (
    <LabelBadge label={t('accounts.disabled')} />
  ) : login.status === 'rejected' ? (
    <span data-new="login-waits" className="inline-flex">
      <LabelBadge tone="fail" label={t(refused)} />
    </span>
  ) : login.status === 'queued' ? (
    // 'queued' covers both "not yet confirmed" and "not yet validated" by
    // JD; the line under the name says which.
    <LabelBadge label={t('accounts.hoster.status.queued')} />
  ) : (
    <LabelBadge tone="ok" label={t('accounts.connected')} tip={plan} />
  );
  const why = !off && login.status !== 'active' ? loginDetail(t, login) : undefined;
  return (
    <ServiceConnection
      name={login.host}
      catalogMark={catalogEntry(DOWNLOAD_PROVIDERS, login.host)?.mark}
      host={login.host}
      badges={badge}
      text={{ test: t('siteLogins.test'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[
        ...(onSignInHere ? [{ id: 'sign-in-here', label: t('signInBrowser.signInHere'), icon: <IconSignIn />, onClick: onSignInHere }] : []),
        switchAction(t, login.enabled, onToggle),
      ]}
      onEdit={onEdit}
      onRemove={onRemove}
    >
      {why && <p className="glim-connection-status">{why}</p>}
      {/* JD reports bytes left and max. A hoster that names only the remainder,
          Keep2Share's daily traffic, still shows that figure and when it refills. */}
      <TrafficLine traffic={hosterTraffic(login)} />
      {/* Why JD has a login KnightLoader signs in with itself. */}
      {login.handedOver && <p className="glim-connection-status">{t('accounts.hoster.handedOver', { host: login.host })}</p>}
    </ServiceConnection>
  );
}

// accounts.Redacted: sent back unchanged, it keeps the stored password.
const REDACTED = '********';

// The six digits an authenticator app shows.
const CODE = /^\d{6}$/;

// Why the code field is there, by the row's code. Rapidgator answers a
// two-factor login without its code with either of the last two at times,
// so the code is offered there as well.
const CODE_NOTES: Record<string, TranslationKey> = {
  ownCodeNeeded: 'accounts.hoster.codeNeeded',
  ownCodeWrong: 'accounts.hoster.codeWrong',
  ownCodeEnded: 'accounts.hoster.codeEnded',
  ownActivate: 'accounts.hoster.codeActivate',
  ownNewAddress: 'accounts.hoster.codeNewAddress',
};

// The same refusals once a code did not get past them either.
const CODE_REFUSED: Record<string, TranslationKey> = {
  ownActivate: 'accounts.hoster.codeDidNotHelp',
  ownNewAddress: 'accounts.hoster.codeDidNotHelpAddress',
};

/** offersCode reports whether a code could get the login in. */
const offersCode = (login?: HosterLogin | null) => !!login && (!!login.askCode || !!login.codeMayHelp);

/**
 * HosterLoginDialog stores one login and stays open to test it: it says
 * "Connected" once the hoster takes the login, or why not, and offers the code
 * of a second factor where one could help.
 */
function HosterLoginDialog({
  hosts,
  sites,
  existing,
  editing,
  onClose,
  onSaved,
  onPickSite,
}: {
  hosts: HosterHost[];
  sites: SiteLogin[];
  existing: HosterLogin[];
  editing?: HosterLogin;
  onClose: () => void;
  onSaved: () => Promise<void>;
  /** A site picked from the list, which signs in through the browser rather than this form. */
  onPickSite: (site: SiteLogin) => void;
}) {
  const { t } = useT();
  const [last, setLast] = useState<string>();
  const [picked, setPicked] = useState<HosterHost | null>(
    editing ? { id: editing.host, label: editing.host } : null,
  );
  const [username, setUsername] = useState(editing?.username ?? '');
  const [password, setPassword] = useState(editing ? REDACTED : '');
  const [saving, setSaving] = useState(false);
  // The row the last save came back with, followed while JD checks it. A
  // login opened while a code could get it in starts out on its own row.
  const [tested, setTested] = useState<HosterLogin | null>(offersCode(editing) ? editing! : null);
  // The fields as last saved, so a connected login offers Save again once
  // either changes.
  const [savedAs, setSavedAs] = useState<{ username: string; password: string } | null>(null);
  // The code is sent once and kept nowhere. withCode is whether the last
  // save sent one.
  const [code, setCode] = useState('');
  const [withCode, setWithCode] = useState(false);
  // Why the last save did not reach the hoster, said in the window itself.
  const [failure, setFailure] = useState('');
  const mounted = useRef(true);
  useEffect(
    () => () => {
      mounted.current = false;
    },
    [],
  );

  const waitingOn = tested?.status === 'queued' ? tested.host : null;
  useEffect(() => {
    if (!waitingOn) return;
    const timer = window.setInterval(() => {
      void fetchHosterLogins()
        .then((rows) => {
          const now = rows.find((r) => r.host === waitingOn);
          if (now && now.status !== 'queued' && mounted.current) setTested(now);
        })
        .catch(() => {});
    }, TEST_POLL_MS);
    return () => window.clearInterval(timer);
  }, [waitingOn]);

  // A site signed into through the browser is offered until it is added, and
  // stands in for JD's entry of the same host, whose password login the site
  // does not take.
  // GlimStone's catalog names the hosters it knows and gives their marks, by
  // the domain a login is filed under; the rest bring the logo their site has.
  const configured = new Set(existing.map((e) => e.host));
  const offered = hosts.filter((h) => !configured.has(h.id) && !siteForHost(h.id, sites));
  const known = new Set<string>(DOWNLOAD_PROVIDERS.entries.filter((e) => e.group === 'hoster').map((e) => e.id));
  // A bundled wordmark is drawn four times as wide as a mark, so its tile has to make room.
  const wide = (site: string) => !!ownLogo(site)?.info.wordmark;
  const brands: Brand[] = [
    ...catalogBrands(
      DOWNLOAD_PROVIDERS,
      {
        ids: offered.filter((h) => known.has(h.id)).map((h) => h.id as DownloadProviderId),
        titles: { debrid: '', hoster: '' },
        glyph: () => <IconCloud />,
        lang: pageLang(),
      },
      undefined,
      (id, mark) => ownTile(mark, id),
    ).flatMap((g) => g.brands),
    ...offered
      .filter((h) => !known.has(h.id))
      .map((h) => ({ id: h.id, name: h.label, host: h.id, wordmark: wide(h.id) })),
    ...sites
      .filter((s) => !s.listed)
      .map((s) => ({ id: SITE_BRAND + s.id, name: s.name, host: s.host, wordmark: wide(s.host) })),
  ].sort((a, b) => a.name.localeCompare(b.name, pageLang(), { sensitivity: 'base' }));

  const pick = (id: string) => {
    const site = id.startsWith(SITE_BRAND) ? sites.find((s) => SITE_BRAND + s.id === id) : undefined;
    if (site) onPickSite(site);
    else {
      setLast(id);
      setPicked(hosts.find((h) => h.id === id) ?? null);
    }
  };

  async function doSave() {
    if (!picked) return;
    setSaving(true);
    setFailure('');
    try {
      const row = await saveHosterLogin(picked.id, username, password, code || undefined);
      if (!mounted.current) return;
      setTested(row);
      setWithCode(code !== '');
      setCode('');
      setSavedAs({ username, password });
      await onSaved();
    } catch (e) {
      // The code stays, since the hoster never saw it.
      if (mounted.current) setFailure(e instanceof Error ? e.message : String(e));
    } finally {
      if (mounted.current) setSaving(false);
    }
  }

  // The same titles as the debrid card's window, with this card's own noun.
  const title = !picked
    ? t('accounts.hoster.pickAccount')
    : editing
      ? t('accounts.editCredentialTitle', { service: picked.label })
      : t('accounts.addAccountTitle', { service: picked.label });
  const asksCode = offersCode(tested);
  // A refusal a code only may get past can be tested again without one.
  const codeOk = tested?.askCode ? CODE.test(code) : code === '' || CODE.test(code);
  const canSave = username.trim() !== '' && password.trim() !== '' && (!asksCode || codeOk);
  const connected = tested?.status === 'active' && savedAs?.username === username && savedAs.password === password;
  // Only a code the hoster turned down, or one that did not get past its
  // refusal, reads as an error.
  const refused = withCode ? CODE_REFUSED[tested?.code ?? ''] : undefined;
  const codeWrong = tested?.code === 'ownCodeWrong' || refused !== undefined;
  const codeNote = t(refused ?? CODE_NOTES[tested?.code ?? ''] ?? 'accounts.hoster.codeNeeded');
  // Beside the code field its own note says why the hoster refused.
  const outcome =
    saving || tested?.status === 'queued' ? (
      <TestNote tone="neutral">{t('accounts.hoster.testing')}</TestNote>
    ) : failure ? (
      <TestNote tone="fail">{failure}</TestNote>
    ) : !tested || asksCode ? null : tested.status === 'active' ? (
      <TestNote tone="ok">{t('accounts.hoster.connected')}</TestNote>
    ) : (
      <TestNote tone={tested.status === 'rejected' ? 'fail' : 'neutral'}>{loginDetail(t, tested)}</TestNote>
    );

  return (
    <Modal
      title={title}
      // While adding, the window says what the card it fills is for.
      hint={editing ? undefined : t('accounts.hoster.hint')}
      hue={editing ? LIST_HUE : ADD_HUE}
      // The picker's window, which the form of the picked hoster stays in, and
      // an edit opens the same form in the same window.
      wide
      pick={!editing}
      height="capped"
      closeOnBackdrop={!picked}
      onClose={onClose}
      footer={
        picked ? (
          <>
            {/* A new login's form leads back to the list it was picked from;
                an edit stays on its host and offers the way out. */}
            {connected ? (
              <Button kind="secondary" labelled icon={<IconClose />} title={t('common.close')} onClick={onClose} />
            ) : editing ? (
              <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
            ) : (
              <Button
                kind="secondary"
                labelled
                icon={<IconBack className="rtl:-scale-x-100" />}
                title={t('onboarding.back')}
                onClick={() => setPicked(null)}
              />
            )}
            <span className="flex-1" />
            {connected ? (
              <Button icon={<IconCheck />} disabled>
                {t('accounts.hoster.connected')}
              </Button>
            ) : (
              <Button icon={<IconSave />} onClick={() => void doSave()} disabled={saving || !canSave}>
                {saving ? t('accounts.saving') : t('accounts.save')}
              </Button>
            )}
          </>
        ) : (
          <>
            <span className="flex-1" />
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          </>
        )
      }
    >
      {!picked ? (
        <div data-new="hoster-logos">
          <BrandPicker
            brands={brands}
            none={t('accounts.hoster.noHosters')}
            selected={last}
            onPick={pick}
          />
        </div>
      ) : (
        <div data-new="picker-form" className="flex flex-col gap-4">
          <SettingRow control="long" label={t('accounts.usernameField')}>
            <TextInput autoComplete="off" value={username} onChange={(e) => setUsername(e.target.value)} />
          </SettingRow>
          <SettingRow control="long" label={t('accounts.passwordField')} hint={t('accounts.hoster.passwordCustody')}>
            <TextInput type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
          </SettingRow>
          {outcome && <div data-new="login-test">{outcome}</div>}
          {asksCode && (
            <div data-new="hoster-code" className="flex flex-col gap-1.5">
              <p
                id="hoster-code-note"
                role={codeWrong ? 'alert' : undefined}
                className={`text-meta ${codeWrong ? 'text-statusFail' : 'text-stone-textMuted'}`}
              >
                {codeNote}
              </p>
              <SettingRow control="long" label={t('accounts.hoster.codeField')} hint={t('accounts.hoster.codeHint')}>
                <TextInput
                  autoFocus
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  pattern="[0-9]{6}"
                  maxLength={6}
                  aria-invalid={codeWrong && code === ''}
                  aria-describedby="hoster-code-note"
                  className="tabular-nums tracking-[0.2em]"
                  value={code}
                  onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && canSave && !saving) void doSave();
                  }}
                />
              </SettingRow>
            </div>
          )}
          {editing?.signInSite && (
            <div className="flex flex-wrap items-center justify-end gap-x-4 gap-y-2">
              <p className="min-w-0 flex-[1_1_12.5rem] text-sm text-stone-textMuted">{t('accounts.hoster.signInHereHint')}</p>
              <SignInHereButton
                site={signInPageOf(editing)}
                hue={LIST_HUE}
                disabled={saving}
                onChanged={(s) => {
                  if (s.state === 'signedIn') void onSaved();
                }}
              />
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

const TONES = {
  ok: ['text-statusOk', 'bg-statusOkSolid'],
  fail: ['text-statusFail', 'bg-statusFailSolid'],
  neutral: ['text-statusNeutral', 'bg-statusNeutralSolid'],
} as const;

/** TestNote is what testing a login came to, in the colours of the row's states. */
function TestNote({ tone, children }: { tone: keyof typeof TONES; children: ReactNode }) {
  const [text, dot] = TONES[tone];
  return (
    <p role="status" className={`flex items-start gap-2 text-sm font-medium ${text}`}>
      <span className={`mt-[0.5em] h-1.5 w-1.5 shrink-0 rounded-[var(--radius-pill)] ${dot}`} />
      <span>{children}</span>
    </p>
  );
}
