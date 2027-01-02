// The accounts page: a card of tiles, one for each kind of account to add,
// and under it one list of every account there is, as
// internal/accounts/catalogue.go and internal/app/app_accounts.go describe
// them. Below the list come the Allow free downloads switch, since whether a
// link may be fetched for free depends on which accounts there are, and the
// two priority cards.
import { pageLang } from '../lib/picker';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import {
  type Account,
  type AccountCredential,
  type AccountPause,
  type CatalogueService,
  type CredentialField,
  type HosterLogin,
  type OwnServer,
  type ResolverInfo,
  type ServerProtocol,
  type VerifyResult,
  fetchAccounts,
  fetchAccountCatalogue,
  fetchResolverPriority,
  forgetServerKey,
  removeAccountCredential,
  saveAccountCredential,
  saveResolverPriority,
  setAccountEnabled,
  testAccount,
  verifyAccountCredential,
} from '../lib/api';
import { openExternal } from '../lib/external';
import { useT, type TranslationKey } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { message } from '../lib/intake';
import { fmtDate } from '../lib/format';
import { isolate } from '../lib/bidi';
import { pageLocale } from '../lib/region';
import { resolverLabel } from '../lib/resolverLabels';
import { Button, Card, CardFoot, ConfirmButton, EmptyState, ErrorCard, LabelBadge, LinkBadge, LoadingCard, Modal, NumberInput, PageHeader, PasswordInput, SectionTitle, TextInput, Toggle } from '../components/ui';
import { EmptyPicture, type EmptyKind } from '../components/pictures/emptyArt';
import { ADD_HUE, ConnectionList, LIST_HUE, ServiceConnection, TrafficLine, placeLine, planLine, switchAction } from '../components/AccountConnection';
import type { ConnectionTest } from '../components/ConnectionRow';
import { Dropdown } from '../components/Dropdown';
import { AccountSwitches, type SwitchableAccount } from '../components/AccountSwitches';
import { FreeDownloadsSwitch } from '../components/FreeDownloadsSwitch';
import { HosterLoginRows, HosterLoginWindows, useHosterLogins } from '../components/HosterLoginSection';
import { UsenetServerRows, UsenetServerWindows, usenetName, useUsenetServers } from '../components/UsenetServersSection';
import { IndexerRows, IndexerWindows, useIndexers } from '../components/IndexersSection';
import { unreadableBrowsers } from '../lib/siteLogins';
import { CaptchaPriorityCard } from './settings/accounts/CaptchaPriorityCard';
import { LiveSettings } from './settings/accounts/LiveSettings';
import { SettingRow } from './settings/controls';
import {
  IconBack,
  IconCaptcha,
  IconClose,
  IconCompressAuto,
  IconExternalLink,
  IconSave,
} from '../lib/icons';
import { BrandPicker, siteOf, type Brand } from '../components/BrandPicker';
import { PriorityCard, PriorityLadder } from '../components/PriorityLadder';
import { catalogBrands, GlyphMark } from '../components/CatalogTiles';
import { hasOwnLogo, ownTile } from '../components/OwnLogos';
import { catalogEntry, type Catalog } from '../lib/catalogs/catalog';
import { CAPTCHA_PROVIDERS } from '../lib/catalogs/captchaProviders';
import { DOWNLOAD_PROVIDERS } from '../lib/catalogs/downloadProviders';
import { IconDownload, IconKeyRevoke } from '../lib/glyphs';
import { usePhoneLayout } from '../lib/phoneLayout';

// Reads what the background account-health refresher stored; expiry and
// traffic change in hours.
const HEALTH_POLL_MS = 30000;

/** The form's caption for each named credential field. */
const FIELD_LABELS: Record<CredentialField, TranslationKey> = {
  apiUser: 'accounts.field.apiUser',
  apiKey: 'accounts.field.apiKey',
  customerId: 'accounts.field.customerId',
  email: 'accounts.field.email',
};

/** The glyph GlimStone's catalogs give a debrid service or captcha solver that has no mark. */
const serviceGlyph = (solver: boolean) => (solver ? <IconCaptcha /> : <IconDownload />);

/** The catalogue groups this page adds and edits accounts of itself. */
type AccountGroup = 'debrid' | 'captchaSolver';

type DialogState =
  | { mode: 'new'; group: AccountGroup }
  | { mode: 'edit'; service: string; account: string }
  // An own server's login; account is null for a new one.
  | { mode: 'server'; service: CatalogueService; account: Account | null };

/** What an own server can speak, with the port each protocol has by default. */
const SERVER_PROTOCOLS: Record<ServerProtocol, { label: string; port: number }> = {
  sftp: { label: 'SFTP', port: 22 },
  ftps: { label: 'FTPS', port: 21 },
  ftp: { label: 'FTP', port: 21 },
  webdavs: { label: 'WebDAV (HTTPS)', port: 443 },
  webdav: { label: 'WebDAV (HTTP)', port: 80 },
};

const LINK_PROTOCOLS: Partial<Record<string, ServerProtocol>> = {
  sftp: 'sftp',
  ftps: 'ftps',
  ftp: 'ftp',
  webdavs: 'webdavs',
  webdav: 'webdav',
  https: 'webdavs',
  http: 'webdav',
};

/** serviceOf is the protocol and port a pasted link or a "host:port" names, or neither. */
function serviceOf(raw: string): { protocol?: ServerProtocol; port?: number } {
  const [, scheme, port] = /^(?:([a-z]+):\/\/)?(?:[^/@]*@)?(?:\[[^\]]*\]|[^:/]*)(?::(\d+))?(?:\/|$)/i.exec(raw.trim()) ?? [];
  const protocol = LINK_PROTOCOLS[scheme?.toLowerCase() ?? ''];
  return { protocol, port: port ? Number(port) : protocol && SERVER_PROTOCOLS[protocol].port };
}

/** serverHostOf is the host of an own server's login. */
const serverHostOf = (a: Account): string => a.server?.host ?? a.account;

/** serverLine is how an own server is reached, such as "SFTP · Port 22", once it is known. */
function serverLine(t: ReturnType<typeof useT>['t'], s?: OwnServer): string | undefined {
  if (!s?.protocol || !s.port) return undefined;
  return `${SERVER_PROTOCOLS[s.protocol].label} · ${t('accounts.usenet.port')} ${s.port}`;
}

/**
 * serverHost reduces what was typed into the hostname field to the bare host,
 * lower-cased and without port or path, since remotefs looks a link's login up
 * by url.Hostname. A pasted link is cut down the same way. Anything else comes
 * back empty: Chromium lets a space or a "!" through and percent-encodes it,
 * and no link would ever carry that name.
 */
function serverHost(raw: string): string {
  const text = raw.trim();
  if (!text) return '';
  let host: string;
  try {
    host = new URL(text.includes('://') ? text : `ftp://${text}`).hostname.toLowerCase();
  } catch {
    return '';
  }
  const ipv6 = /^\[([0-9a-f:.]+)\]$/.exec(host);
  if (ipv6) return ipv6[1];
  return /^[a-z0-9.-]+$/.test(host) ? host : '';
}

export function Accounts() {
  const { t, lang } = useT();
  const { toast } = useToast();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [catalogue, setCatalogue] = useState<CatalogueService[]>([]);
  const [loadError, setLoadError] = useState(false);
  const [dialog, setDialog] = useState<DialogState | null>(null);
  // The row awaiting confirmation; the only path to removeAccountCredential.
  const [loginHosts, setLoginHosts] = useState('');
  // Bumped on every change to the Usenet servers, whose row on the priority
  // card comes and goes with them.
  const [usenetSaves, setUsenetSaves] = useState(0);
  const hoster = useHosterLogins(setLoginHosts);
  const usenet = useUsenetServers(() => setUsenetSaves((n) => n + 1));
  const indexers = useIndexers();

  const load = useCallback(async () => {
    try {
      const [a, c] = await Promise.all([fetchAccounts(), fetchAccountCatalogue()]);
      setAccounts(a);
      setCatalogue(c);
      setLoadError(false);
    } catch {
      setLoadError(true);
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => void load(), HEALTH_POLL_MS);
    return () => window.clearInterval(timer);
  }, [load]);

  // The row's Test button shows how it came out, so a failure needs no toast.
  async function onRefresh(a: Account): Promise<Account | undefined> {
    try {
      const updated = await testAccount(a.service, a.account);
      setAccounts((cur) => cur?.map((x) => (x.id === a.id ? updated : x)) ?? cur);
      return updated;
    } catch {
      return undefined;
    }
  }

  // Optimistic: a spinner over a switch reads as broken. Only the accounts
  // not already in that state are sent.
  async function onToggle(rows: Account[], enabled: boolean) {
    const changing = rows.filter((a) => a.enabled !== enabled);
    const ids = new Set(changing.map((a) => a.id));
    setAccounts((cur) => cur?.map((x) => (ids.has(x.id) ? { ...x, enabled } : x)) ?? cur);
    try {
      await Promise.all(changing.map((a) => setAccountEnabled(a.service, a.account, enabled)));
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
      await load();
    }
  }

  async function doRemove(a: Account) {
    try {
      await removeAccountCredential(a.service, a.account);
      toast(t('accounts.removed'), 'info');
      await load();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    }
  }

  async function doForgetKey(a: Account) {
    try {
      await forgetServerKey(a.account);
      toast(t('accounts.server.keyForgotten'), 'ok');
      await load();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    }
  }

  function onEdit(a: Account) {
    const svc = catalogue.find((s) => s.id === a.service);
    if (svc?.group === 'remoteServer') {
      setDialog({ mode: 'server', service: svc, account: a });
      return;
    }
    setDialog({ mode: 'edit', service: a.service, account: a.account });
  }

  if (accounts === null) {
    return loadError ? (
      <ErrorCard message={t('common.loadFailed')} retry={() => void load()} retryLabel={t('common.retry')} />
    ) : (
      <LoadingCard label={t('common.loading')} />
    );
  }

  const byId = new Map(catalogue.map((s) => [s.id, s]));
  // Hoster logins come from internal/hosterauth (HosterLoginSection), not the
  // catalogue, since they belong to KnightLoader's own hoster clients.
  const inGroup = (group: string) => {
    const ids = new Set(catalogue.filter((s) => s.group === group).map((s) => s.id));
    return accounts.filter((a) => ids.has(a.service));
  };
  const debridRows = inGroup('debrid');
  const solverRows = inGroup('captchaSolver');
  const serverService = catalogue.find((s) => s.group === 'remoteServer');
  const serverRows = inGroup('remoteServer');
  const ownRows = [...debridRows, ...serverRows, ...solverRows];
  const sites = hoster.sites.filter((s) => s.listed);
  const unreadable = unreadableBrowsers(sites);

  const labelOf = (a: Account) => byId.get(a.service)?.label ?? a.service;

  const rowProps = {
    catalogue: byId,
    onRefresh,
    onToggle: (a: Account, enabled: boolean) => void onToggle([a], enabled),
    onRemove: (a: Account) => void doRemove(a),
    onForgetKey: (a: Account) => void doForgetKey(a),
    onEdit,
  };

  // An own server is named by its hostname, with how it is reached where two
  // logins share one; two accounts of one service by their ids, as their rows
  // name them.
  const serverName = (a: Account): string => {
    const host = serverHostOf(a);
    const line = serverLine(t, a.server);
    return line && serverRows.some((o) => o.id !== a.id && serverHostOf(o) === host) ? `${host} · ${line}` : host;
  };
  const switchable = (rows: Account[]): SwitchableAccount[] =>
    rows.map((a) => {
      const svc = byId.get(a.service);
      const server = svc?.group === 'remoteServer';
      return {
        key: a.id,
        label: server ? serverName(a) : a.account ? `${labelOf(a)} · ${a.account}` : labelOf(a),
        iconHost: server ? serverHostOf(a) : (svc?.whereUrl ?? ''),
        enabled: a.enabled,
        onToggle: (enabled) => void onToggle([a], enabled),
      };
    });
  // The gear lists the accounts kind by kind, as the rows stand; a site
  // signed into through the browser has no switch.
  const switches: SwitchableAccount[] = [
    ...switchable(debridRows),
    ...(hoster.logins ?? []).map((l) => ({
      key: `login:${l.host}`,
      label: l.label,
      iconHost: l.host,
      enabled: l.enabled,
      onToggle: (enabled: boolean) => void hoster.toggle(l, enabled),
    })),
    ...(usenet.rows ?? []).map((r) => ({
      key: `usenet:${r.id}`,
      label: usenetName(t, r),
      iconHost: r.host,
      enabled: r.enabled,
      onToggle: (enabled: boolean) => void usenet.toggle(r, enabled),
    })),
    ...(indexers.rows ?? []).map((r) => ({
      key: `indexer:${r.id}`,
      label: r.name,
      iconHost: r.url,
      enabled: r.enabled,
      onToggle: (enabled: boolean) => void indexers.toggle(r, enabled),
    })),
    ...switchable([...serverRows, ...solverRows]),
  ];
  const switchAll = (enabled: boolean) => {
    void onToggle(ownRows, enabled);
    void hoster.toggleAll(enabled);
    void usenet.toggleAll(enabled);
    void indexers.toggleAll(enabled);
  };

  // The list shows once there is a row in it, or a list that did not load
  // and offers to load again.
  const listed =
    ownRows.length > 0 ||
    (hoster.logins?.length ?? 0) > 0 ||
    sites.length > 0 ||
    !!usenet.rows?.length ||
    !!indexers.rows?.length ||
    (usenet.rows === null && usenet.failed) ||
    (indexers.rows === null && indexers.failed);

  const yours = t('accounts.page.yours');
  return (
    <div className="flex flex-col gap-10">
      <PageHeader title={t('accounts.title')} />

      {/* Each tile opens the picker of its kind, which says what that kind is for. */}
      <Card hue={ADD_HUE} data-new="accounts-card-add" className="flex flex-col gap-3">
        <SectionTitle>{t('accounts.newAccount')}</SectionTitle>
        <div className="glim-choice-grid">
          <AddTile
            art="account"
            title={t('accounts.page.debrid')}
            sub={t('accounts.page.debridSub')}
            data-new="import-gone"
            onClick={() => setDialog({ mode: 'new', group: 'debrid' })}
          />
          <AddTile
            art="account"
            title={t('accounts.page.hoster')}
            sub={t('accounts.page.hosterSub')}
            data-new="site-logins"
            onClick={() => hoster.setOpen({ kind: 'add' })}
          />
          <AddTile
            art="server"
            title={t('accounts.page.usenet')}
            sub={t('accounts.page.usenetSub')}
            data-new="usenet-tiles"
            onClick={() => usenet.setOpen({ kind: 'add' })}
          />
          <AddTile
            art="search"
            title={t('accounts.page.indexer')}
            sub={t('accounts.page.indexerSub')}
            data-new="indexer-search"
            onClick={() => indexers.setOpen({ kind: 'add' })}
          />
          {serverService && (
            <AddTile
              art="server"
              title={t('accounts.page.server')}
              sub={t('accounts.page.serverSub')}
              onClick={() => setDialog({ mode: 'server', service: serverService, account: null })}
            />
          )}
          <AddTile
            art="captcha"
            title={t('accounts.page.captcha')}
            sub={t('accounts.page.captchaSub')}
            onClick={() => setDialog({ mode: 'new', group: 'captchaSolver' })}
          />
        </div>
      </Card>

      {listed && (
        <Card hue={LIST_HUE} className="flex flex-col gap-3">
          <SectionTitle>{yours}</SectionTitle>
          <ConnectionList label={yours} data-new="account-rows">
            {debridRows.map((a) => (
              <AccountRow key={a.id} account={a} {...rowProps} />
            ))}
            <HosterLoginRows data={hoster} />
            <UsenetServerRows data={usenet} />
            <IndexerRows data={indexers} />
            {[...serverRows, ...solverRows].map((a) => (
              <AccountRow key={a.id} account={a} {...rowProps} />
            ))}
          </ConnectionList>
          {unreadable.length > 0 && (
            <p className="text-xs text-stone-textMuted">
              {t('siteLogins.unreadable', { browsers: new Intl.ListFormat(lang, { type: 'conjunction' }).format(unreadable) })}
            </p>
          )}
          {switches.length > 0 && (
            <CardFoot>
              <AccountSwitches hue={LIST_HUE} accounts={switches} onAll={switchAll} />
            </CardFoot>
          )}
        </Card>
      )}

      {/* The signature, so RoutingSection looks again only when the set of
          services or switched-on logins changes, not on every poll. The
          captcha card stands outside the settings shell, so it saves as it
          goes. */}
      <RoutingSection
        accounts={accounts}
        logins={hoster.logins ?? []}
        catalogue={catalogue}
        signature={`${(accounts ?? []).map((a) => a.service).sort().join(',')}|${loginHosts}|${usenetSaves}`}
        captcha={
          <LiveSettings>
            <CaptchaPriorityCard hue={4} accounts={accounts} catalogue={catalogue} />
          </LiveSettings>
        }
      />

      <HosterLoginWindows data={hoster} />
      <UsenetServerWindows data={usenet} />
      <IndexerWindows data={indexers} />
      {dialog?.mode === 'server' && (
        <ServerDialog
          service={dialog.service}
          account={dialog.account}
          onClose={() => setDialog(null)}
          onSaved={load}
        />
      )}
      {dialog && dialog.mode !== 'server' && (
        <CredentialDialog
          mode={dialog.mode}
          group={
            dialog.mode === 'new'
              ? dialog.group
              : byId.get(dialog.service)?.group === 'captchaSolver'
                ? 'captchaSolver'
                : 'debrid'
          }
          initial={dialog.mode === 'edit' ? { service: dialog.service, account: dialog.account } : undefined}
          catalogue={catalogue}
          accounts={accounts}
          onClose={() => setDialog(null)}
          onSaved={load}
        />
      )}

    </div>
  );
}

/**
 * AddTile is one kind of account to add, as a tile with the picture its empty
 * card used to show. A What's new mark that waits on the picker it opens
 * stands on the tile.
 */
function AddTile({
  art,
  title,
  sub,
  onClick,
  'data-new': mark,
}: {
  art: EmptyKind;
  title: string;
  sub: string;
  onClick: () => void;
  'data-new'?: string;
}) {
  return (
    <button
      type="button"
      data-new={mark}
      onClick={onClick}
      className="glim-choice glim-choice--stacked"
    >
      <span className="glim-choice-art">
        <EmptyPicture kind={art} />
      </span>
      <span>
        <span className="glim-choice-title">{title}</span>
        <span className="glim-choice-sub">{sub}</span>
      </span>
    </button>
  );
}

interface RowActions {
  catalogue: Map<string, CatalogueService>;
  onRefresh: (a: Account) => Promise<Account | undefined>;
  onToggle: (a: Account, enabled: boolean) => void;
  onRemove: (a: Account) => void;
  onForgetKey: (a: Account) => void;
  onEdit: (a: Account) => void;
}

/**
 * AccountRow is one stored account as a connection row, with the site of its
 * service, or an own server's protocol and port, as where it leads. A debrid account's
 * badge carries its plan and how long it runs, and a bar shows what is left of
 * its allowance, with a line under it for each hoster whose own volume is
 * spent; a failed check says why under the name. An own server's
 * login is only tried by a download, so its row has no test, but a button that
 * forgets the server's SSH key where one is remembered. A solver's key has no
 * plan to renew.
 */
function AccountRow({
  account: a,
  catalogue,
  onRefresh,
  onToggle,
  onRemove,
  onForgetKey,
  onEdit,
}: RowActions & { account: Account }) {
  const { t } = useT();
  const compact = usePhoneLayout();
  const [test, setTest] = useState<ConnectionTest>();
  const svc = catalogue.get(a.service);
  const server = svc?.group === 'remoteServer';
  const solver = svc?.group === 'captchaSolver';
  const label = svc?.label ?? a.service;
  // The account id tells two accounts of one service apart.
  const name = server ? serverHostOf(a) : a.account ? `${label} · ${a.account}` : label;
  const failed = !server && !!a.detail && !a.ok;

  async function runTest() {
    setTest({ busy: true });
    const next = await onRefresh(a);
    if (!next) setTest({ tone: 'danger', title: t('common.loadFailed') });
    else setTest(next.ok ? { tone: 'ok', title: t('accounts.ok') } : { tone: 'danger', title: next.detail });
  }

  const badge = !a.enabled ? (
    <LabelBadge label={t('accounts.disabled')} />
  ) : a.paused?.length ? (
    <PausedBadge pauses={a.paused} />
  ) : failed ? (
    <LabelBadge tone="fail" label={t('accounts.failed')} />
  ) : server ? (
    <LabelBadge label={t('accounts.unchecked')} tip={t('accounts.server.uncheckedHint')} />
  ) : a.detail ? (
    <LabelBadge tone="ok" label={t('accounts.connected')} tip={planLine(t, a.tier, a.expiry)} />
  ) : (
    <LabelBadge label={t('accounts.unchecked')} />
  );
  const renew =
    !server && !solver && a.expiry && svc?.whereUrl
      ? [{ id: 'renew', label: t('accounts.renew'), icon: <IconExternalLink />, onClick: () => openExternal(svc.whereUrl) }]
      : [];

  return (
    <ServiceConnection
      name={name}
      catalogMark={catalogEntry(solver ? CAPTCHA_PROVIDERS : DOWNLOAD_PROVIDERS, a.service)?.mark}
      glyph={server || hasOwnLogo(svc?.whereUrl ?? '') ? undefined : serviceGlyph(solver)}
      // An own server shows its own icon, any other service the one of the
      // site its "where do I get a key" link points to.
      host={server ? serverHostOf(a) : (svc?.whereUrl ?? '')}
      status={server ? serverLine(t, a.server) : placeLine(name, siteOf(svc?.whereUrl ?? ''))}
      badges={badge}
      test={test}
      text={{ test: t('accounts.refresh'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[...renew, switchAction(t, a.enabled, (on) => onToggle(a, on))]}
      onTest={server ? undefined : () => void runTest()}
      onEdit={() => onEdit(a)}
      buttons={
        a.server?.keyKnown && (
          <span data-connection="forget-key" className="contents">
            <ConfirmButton
              label={t('accounts.server.forgetKey')}
              question={t('accounts.server.forgetKeyAsk')}
              icon={<IconKeyRevoke />}
              compact={compact}
              onConfirm={() => onForgetKey(a)}
            />
          </span>
        )
      }
      // A credential from the container's environment cannot be removed here.
      onRemove={a.fromEnv ? undefined : () => onRemove(a)}
    >
      {failed && <p className="glim-connection-status">{a.detail}</p>}
      {!server && !solver && <TrafficLine traffic={a.traffic} />}
      <SpentHosters pauses={a.paused} />
      {a.fromEnv && <p className="glim-connection-status">{t('accounts.credentialFromEnv', { env: a.envVar ?? '' })}</p>}
    </ServiceConnection>
  );
}

/**
 * PausedBadge is an account routing passes over for now. The word names the
 * cause, the bubble says for which hoster and until when, and how to try the
 * account again before then.
 */
export function PausedBadge({ pauses }: { pauses: AccountPause[] }) {
  const { t } = useT();
  const whole = pauses.find((p) => !p.host);
  const word = whole
    ? t(whole.volume ? 'accounts.paused.volume' : 'accounts.paused.other')
    : t('accounts.paused.someHosts');
  const lines = pauses.map((p) => {
    const vars = { host: p.host ? hosterName(p.host) : '', until: fmtDate(p.until) };
    if (p.volume) return t(p.host ? 'accounts.paused.volumeHostUntil' : 'accounts.paused.volumeUntil', vars);
    const line = t(p.host ? 'accounts.paused.otherHostUntil' : 'accounts.paused.otherUntil', vars);
    return p.detail ? `${line} ${p.detail}` : line;
  });
  lines.push(t('accounts.paused.retry'));
  return (
    <span data-new="volume-used" className="inline-flex">
      <LabelBadge
        tone="warn"
        label={word}
        tip={lines.map((line) => (
          <span key={line} className="block">
            {line}
          </span>
        ))}
      />
    </span>
  );
}

/**
 * SpentHosters is a line under the allowance for each hoster whose own volume
 * the account has used up, with the time it comes back. The list is as old as
 * the page's last load, so a bench that has run out since is left out. A
 * hoster the service switched off stays in the badge alone.
 */
function SpentHosters({ pauses }: { pauses?: AccountPause[] }) {
  const { t } = useT();
  const now = Date.now();
  return (pauses ?? [])
    .filter((p) => p.volume && p.host && Date.parse(p.until) > now)
    .map((p) => (
      <p key={p.host} className="glim-connection-status">
        {t('accounts.hosterSpent', { host: hosterName(p.host!), until: backAt(p.until) })}
      </p>
    ));
}

/** hosterName is how the download catalog names a hoster's site, or the site itself. */
function hosterName(site: string): string {
  return catalogEntry(DOWNLOAD_PROVIDERS, site)?.name ?? site;
}

/** backAt is the time of day a hoster comes back, with the date as well when that is not today. */
function backAt(iso: string): string {
  const d = new Date(iso);
  if (d.toDateString() !== new Date().toDateString()) return fmtDate(iso);
  return isolate(new Intl.DateTimeFormat(pageLocale() || undefined, { timeStyle: 'short' }).format(d));
}

/**
 * ServerDialog adds or changes the login for one of the user's own servers.
 * The protocol, host and port are the account id, and they cannot change once
 * stored: a login under another id is for a different service.
 */
function ServerDialog({
  service,
  account,
  onClose,
  onSaved,
}: {
  service: CatalogueService;
  account: Account | null;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [hostInput, setHostInput] = useState('');
  const [protocol, setProtocol] = useState<ServerProtocol>('sftp');
  const [port, setPort] = useState(SERVER_PROTOCOLS.sftp.port);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [saving, setSaving] = useState(false);

  const host = account ? serverHostOf(account) : serverHost(hostInput);
  const target = account?.account ?? `${protocol}://${host.includes(':') ? `[${host}]` : host}:${port}`;
  const filled = host !== '' && port >= 1 && port <= 65535 && username.trim() !== '' && password.trim() !== '';

  function typeHost(text: string) {
    setHostInput(text);
    const link = serviceOf(text);
    if (link.protocol) setProtocol(link.protocol);
    if (link.port) setPort(link.port);
  }

  // A port the server was given on purpose stays.
  function pickProtocol(next: ServerProtocol) {
    if (port === SERVER_PROTOCOLS[protocol].port) setPort(SERVER_PROTOCOLS[next].port);
    setProtocol(next);
  }

  // Saved without a check: checking would mean a login on the server, which
  // only a download does.
  async function save() {
    setSaving(true);
    try {
      await saveAccountCredential(service.id, target, { username, password });
      toast(t('accounts.saved'), 'ok');
      await onSaved();
      onClose();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      art="server"
      title={account ? t('accounts.editCredentialTitle', { service: host }) : t('accounts.server.add')}
      hint={account ? undefined : t('accounts.server.hint')}
      hue={account ? LIST_HUE : ADD_HUE}
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          <Button icon={<IconSave />} onClick={() => void save()} disabled={saving || !filled}>
            {saving ? t('accounts.saving') : t('accounts.save')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {account === null && (
          <>
            <SettingRow control="long" label={t('accounts.server.hostField')} hint={t('accounts.server.hostHint')}>
              <TextInput autoComplete="off" spellCheck={false} value={hostInput} onChange={(e) => typeHost(e.target.value)} />
            </SettingRow>
            <SettingRow control="short" label={t('accounts.server.protocol')} hint={t('accounts.server.protocolHint')}>
              <Dropdown
                label={t('accounts.server.protocol')}
                value={protocol}
                onChange={pickProtocol}
                options={(Object.keys(SERVER_PROTOCOLS) as ServerProtocol[]).map((value) => ({
                  value,
                  label: SERVER_PROTOCOLS[value].label,
                }))}
              />
            </SettingRow>
            <SettingRow control="short" label={t('accounts.usenet.port')}>
              <NumberInput value={port} min={1} max={65535} onValue={setPort} />
            </SettingRow>
          </>
        )}
        <SettingRow control="long" label={t('accounts.usernameField')}>
          <TextInput autoComplete="off" value={username} onChange={(e) => setUsername(e.target.value)} />
        </SettingRow>
        <SettingRow control="long" label={t('accounts.passwordField')}>
          <PasswordInput
            autoComplete="new-password"
            value={password}
            onChange={setPassword}
            showLabel={t('common.showPassword')}
            hideLabel={t('common.hidePassword')}
          />
        </SettingRow>
      </div>
    </Modal>
  );
}

function CredentialDialog({
  mode,
  group,
  initial,
  catalogue,
  accounts,
  onClose,
  onSaved,
}: {
  mode: 'new' | 'edit';
  /** The card the dialog was opened from, which decides what it offers. */
  group: AccountGroup;
  initial?: { service: string; account: string };
  catalogue: CatalogueService[];
  accounts: Account[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const { t } = useT();
  const { toast } = useToast();

  const editingRow = initial ? accounts.find((a) => a.service === initial.service && a.account === initial.account) : undefined;

  const [picked, setPicked] = useState<CatalogueService | null>(() =>
    initial ? (catalogue.find((s) => s.id === initial.service) ?? null) : null,
  );
  const [accountId, setAccountId] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [verifyResult, setVerifyResult] = useState<VerifyResult | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [saving, setSaving] = useState(false);
  const [last, setLast] = useState<string>();

  const fromEnv = editingRow?.fromEnv ?? false;
  const hasDefault = (id: string) => accounts.some((a) => a.service === id && a.account === '');
  const services = catalogue.filter((s) => s.group === group);
  // A solver has one key, the one the captcha page's order reads, so picking a
  // solver that has one already changes that key rather than adding a second.
  const solver = group === 'captchaSolver';
  const replacing = solver && mode === 'new' && picked !== null && hasDefault(picked.id);
  const editing = mode === 'edit' || replacing;

  function credential(): AccountCredential {
    if (!picked) return {};
    return picked.kind === 'apiKey' ? { apiKey } : { username, password };
  }

  function credentialFilled(): boolean {
    if (!picked) return false;
    return picked.kind === 'apiKey' ? apiKey.trim() !== '' : username.trim() !== '' && password.trim() !== '';
  }

  async function doSave(force: boolean) {
    if (!picked) return;
    const account = editing ? (initial?.account ?? '') : accountId.trim();
    setSaving(true);
    try {
      if (!force) {
        setVerifying(true);
        const result = await verifyAccountCredential(picked.id, account, credential());
        setVerifying(false);
        setVerifyResult(result);
        // A failed check stops here; "save anyway" takes a second click.
        if (!result.ok) {
          setSaving(false);
          return;
        }
      }
      await saveAccountCredential(picked.id, account, credential());
      // The row then opens with its plan instead of waiting for the next check.
      if (!force) await testAccount(picked.id, account).catch(() => undefined);
      toast(t('accounts.saved'), 'ok');
      await onSaved();
      onClose();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setSaving(false);
      setVerifying(false);
    }
  }

  const accountIdRequired = !editing && picked !== null && hasDefault(picked.id) && accountId.trim() === '';

  // Named after the card, its add button and the row's edit action, so every
  // step of the way reads as the same thing.
  const title = !picked
    ? t(solver ? 'accounts.captcha.pick' : 'accounts.pickDebridAccount')
    : editing
      ? t('accounts.editCredentialTitle', { service: picked.label })
      : t('accounts.addAccountTitle', { service: picked.label });

  // A tile's second line says only that it has a key already, and stays in
  // view; a tile without one shows its name alone, also under the pointer.
  // GlimStone's catalog names the services and gives their marks; a service
  // it does not know wears the picture bundled for its site, or the catalog's
  // glyph.
  const where = (s: CatalogueService): Partial<Brand> =>
    hasDefault(s.id) ? { sub: t('accounts.connected'), held: true } : { sub: undefined, held: false };
  const byService = new Map(services.map((s) => [s.id, s]));
  const catalog: Catalog<string, string> = solver ? CAPTCHA_PROVIDERS : DOWNLOAD_PROVIDERS;
  const known = new Set(catalog.entries.map((e) => e.id));
  const brands: Brand[] = [
    ...catalogBrands(
      catalog,
      {
        ids: services.map((s) => s.id),
        titles: { solver: '', debrid: '', hoster: '' },
        glyph: () => serviceGlyph(solver),
        lang: pageLang(),
      },
      (id) => where(byService.get(id)!),
      (id, mark) => ownTile(mark, byService.get(id)!.whereUrl),
    ).flatMap((g) => g.brands),
    ...services
      .filter((s) => !known.has(s.id))
      .map((s) => ({
        id: s.id,
        name: s.label,
        ...(hasOwnLogo(s.whereUrl)
          ? { host: s.whereUrl }
          : { mark: <GlyphMark>{serviceGlyph(solver)}</GlyphMark>, tile: 'glim-tile-house' }),
        ...where(s),
      })),
  ].sort((x, y) => x.name.localeCompare(y.name, pageLang(), { sensitivity: 'base' }));

  return (
    <Modal
      logo={picked ? brands.find((b) => b.id === picked.id) : undefined}
      title={title}
      // While adding, the window says what the card it fills is for.
      hint={
        mode === 'new'
          ? solver
            ? t('accounts.captcha.hint', { order: t('settings.captcha.orderTitle') })
            : t('accounts.debrid.hint')
          : undefined
      }
      hue={mode === 'new' ? ADD_HUE : LIST_HUE}
      pick={!picked}
      height="capped"
      closeOnBackdrop={!picked}
      onClose={onClose}
      footer={
        picked && !fromEnv ? (
          <>
            {/* A new account's form leads back to the list it was picked from;
                an edit has no list behind it and offers the way out. */}
            {mode === 'new' ? (
              <Button
                kind="secondary"
                labelled
                icon={<IconBack className="rtl:-scale-x-100" />}
                title={t('onboarding.back')}
                onClick={() => setPicked(null)}
              />
            ) : (
              <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
            )}
            <span className="flex-1" />
            {verifyResult && !verifyResult.ok && (
              <Button kind="secondary" icon={<IconSave />} onClick={() => void doSave(true)} disabled={saving}>
                {t('accounts.saveAnyway')}
              </Button>
            )}
            <Button
              icon={<IconSave />}
              onClick={() => void doSave(false)}
              disabled={saving || !credentialFilled() || accountIdRequired}
            >
              {verifying ? t('accounts.verifying') : saving ? t('accounts.saving') : t('accounts.save')}
            </Button>
          </>
        ) : (
          // The service picker and an account set by the environment have
          // nothing to save, so the way out stands alone.
          <>
            <span className="flex-1" />
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          </>
        )
      }
    >
      {!picked ? (
        <div data-new="brand-hover-logos">
          <BrandPicker
            brands={brands}
            none={t('accounts.noServices')}
            selected={last}
            onPick={(id) => {
              setLast(id);
              setPicked(services.find((s) => s.id === id) ?? null);
              setAccountId('');
              setVerifyResult(null);
            }}
          />
        </div>
      ) : (
        <div data-new="picker-form" className="flex flex-col gap-4">
          {fromEnv ? (
            <p className="text-sm text-stone-textSub">{t('accounts.credentialFromEnv', { env: editingRow?.envVar ?? '' })}</p>
          ) : (
            <>
              {!editing && hasDefault(picked.id) && (
                <SettingRow control="long" label={t('accounts.accountLabel')} hint={t('accounts.accountLabelHint')}>
                  <TextInput
                    value={accountId}
                    onChange={(e) => setAccountId(e.target.value)}
                    placeholder={t('accounts.accountLabelPlaceholder')}
                  />
                </SettingRow>
              )}

              {/* PasswordInput, so a pasted key can be revealed and read back. */}
              {picked.kind === 'apiKey' ? (
                <SettingRow
                  control="long"
                  label={t('accounts.keyLabel', { service: picked.label })}
                  hint={t('accounts.keyHint')}
                >
                  <PasswordInput
                    autoComplete="off"
                    value={apiKey}
                    onChange={setApiKey}
                    showLabel={t('common.showPassword')}
                    hideLabel={t('common.hidePassword')}
                  />
                </SettingRow>
              ) : (
                <>
                  <SettingRow
                    control="long"
                    label={t(picked.userLabel ? FIELD_LABELS[picked.userLabel] : 'accounts.usernameField')}
                  >
                    <TextInput autoComplete="off" value={username} onChange={(e) => setUsername(e.target.value)} />
                  </SettingRow>
                  <SettingRow
                    control="long"
                    label={t(picked.passLabel ? FIELD_LABELS[picked.passLabel] : 'accounts.passwordField')}
                  >
                    <PasswordInput
                      autoComplete="new-password"
                      value={password}
                      onChange={setPassword}
                      showLabel={t('common.showPassword')}
                      hideLabel={t('common.hidePassword')}
                    />
                  </SettingRow>
                </>
              )}

              {picked.whereUrl && (
                <LinkBadge href={picked.whereUrl} title={t('accounts.whereToFind')} className="self-start" />
              )}

              {verifyResult && (
                <p className={`text-xs ${verifyResult.ok ? 'text-statusOk' : 'text-statusFail'}`} role="status">
                  {/* A solver unlocks no hoster, so it has no count to add. */}
                  {verifyResult.ok
                    ? solver
                      ? t('accounts.ok')
                      : `${t('accounts.ok')} · ${verifyResult.hosts} ${t('accounts.hosts')}`
                    : t('accounts.verifyFailed', { detail: verifyResult.detail })}
                </p>
              )}
            </>
          )}
        </div>
      )}
    </Modal>
  );
}

// Routing: the resolver priority order, which is no account: it belongs to the
// registry (internal/resolver).

/** The id prefix of a hoster login's row (app.loginRowID). */
const LOGIN_ROW = 'login:';
/** The rows of backends that come with KnightLoader rather than with an account. */
const BUILT_IN = ['ytdlp', 'direct', 'torrent', 'mega'];

/**
 * connectedDebrid maps each debrid service with a connected, switched-on
 * account to why its accounts do not work, '' while one of them does. A
 * failed check leaves the account in the order, since it is still asked.
 */
function connectedDebrid(accounts: Account[], catalogue: Map<string, CatalogueService>): Map<string, string> {
  const out = new Map<string, string>();
  for (const a of accounts) {
    if (catalogue.get(a.service)?.group !== 'debrid' || !a.configured || !a.enabled) continue;
    const failed = !!a.detail && !a.ok;
    const before = out.get(a.service);
    if (!failed) out.set(a.service, '');
    else if (before === undefined) out.set(a.service, a.detail);
  }
  return out;
}

/**
 * ladderOf is the order the instance reports with every connected debrid
 * service in it. One the instance has not wired yet goes last, so the picture
 * never leaves out an account the cards above it list.
 */
function ladderOf(priority: ResolverInfo[], debrid: Map<string, string>): string[] {
  const ids = priority.map((r) => r.id);
  return [...ids, ...[...debrid.keys()].filter((id) => !ids.includes(id))];
}

/**
 * withHidden is the order to store after the shown rows were arranged as
 * `shown`: every row the card leaves out keeps its place in `full`, and the
 * shown rows fill the other places in their new order. Dropping the hidden
 * ones would move them below every stored row.
 */
function withHidden(full: string[], hidden: ReadonlySet<string>, shown: string[]): string[] {
  const rest = [...shown];
  const out = full.flatMap((id) => (hidden.has(id) ? [id] : rest.splice(0, 1)));
  return [...out, ...rest];
}

/**
 * What a row takes. A debrid service's row shares one sentence with its name
 * in it. The torrent row says that the debrid services above it may take its
 * links.
 */
const ROW_TIPS: Partial<Record<string, TranslationKey>> = {
  ytdlp: 'accounts.routing.tip.ytdlp',
  direct: 'accounts.routing.tip.direct',
  torrent: 'accounts.routing.tip.torrent',
  nntp: 'accounts.routing.tip.nntp',
};

function RoutingSection({
  accounts,
  logins,
  catalogue,
  signature,
  captcha,
}: {
  accounts: Account[];
  logins: HosterLogin[];
  catalogue: CatalogueService[];
  signature: string;
  /** The captcha priority card, which stands beside the download one. */
  captcha: ReactNode;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [priority, setPriority] = useState<ResolverInfo[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [reload, setReload] = useState(0);
  const [busy, setBusy] = useState(false);

  // Re-read whenever the configured services or the switched-on hoster logins
  // change: saving a debrid key registers a resolver at once, and each login
  // is a row of its own.
  useEffect(() => {
    let live = true;
    setFailed(false);
    fetchResolverPriority().then(
      (p) => live && setPriority(p),
      () => live && setFailed(true),
    );
    return () => {
      live = false;
    };
  }, [signature, reload]);

  const byId = new Map(catalogue.map((s) => [s.id, s]));
  const labelFor = (id: string) => {
    if (id.startsWith(LOGIN_ROW)) {
      const site = id.slice(LOGIN_ROW.length);
      return logins.find((l) => l.host === site)?.label ?? site;
    }
    return byId.get(id)?.label ?? resolverLabel(id, t);
  };
  const tipFor = (id: string) => {
    if (byId.get(id)?.group === 'debrid') return t('accounts.routing.tip.debrid', { name: labelFor(id) });
    const tip = id.startsWith(LOGIN_ROW) ? 'accounts.routing.tip.login' : ROW_TIPS[id];
    return tip && t(tip);
  };

  const debrid = connectedDebrid(accounts, byId);
  // A hoster shows up once a login for it is connected, as a row of its own.
  // KnightLoader's own clients for it are no row: without a login there is
  // nothing to arrange.
  const hidden = new Set(priority?.filter((r) => r.ownHoster).map((r) => r.id));
  const ids = priority && ladderOf(priority, debrid).filter((id) => !hidden.has(id));
  const troubleFor = (id: string) => {
    const failed = debrid.get(id);
    return failed && t('accounts.routing.checkFailed', { reason: failed });
  };

  // "Automatisch" stores an empty order, which clears the stored one, so the
  // order follows the ladder as it changes instead of freezing today's.
  async function store(next: string[]) {
    setBusy(true);
    try {
      const order = next.length && priority ? withHidden(ladderOf(priority, debrid), hidden, next) : [];
      setPriority(await saveResolverPriority(order));
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setBusy(false);
    }
  }

  const title = t('accounts.routing.priorityTitle');
  return (
    // The gap the page keeps between its cards, side by side as well.
    <div className="grid grid-cols-1 gap-10 sm:grid-cols-2">
      <PriorityCard
        hue={3}
        data-new="priority-flow"
        title={title}
        hint={t('accounts.routing.orderHint')}
      >
        {failed && ids === null ? (
          <ErrorCard
            nested
            message={t('common.loadFailed')}
            retry={() => setReload((n) => n + 1)}
            retryLabel={t('common.retry')}
          />
        ) : ids === null ? (
          <p className="text-sm text-stone-textMuted">{t('common.loading')}</p>
        ) : (
          <div data-new="priority-accounts" className="flex flex-col gap-3">
            {ids.every((id) => BUILT_IN.includes(id)) ? (
              // The built-in backends alone are no order worth setting.
              <EmptyState art="account"
                nested
                title={t('accounts.routing.priorityNone')}
              />
            ) : (
              <>
                <div data-new="priority-tips">
                  <PriorityLadder
                    ids={ids}
                    title={title}
                    entry={t('accounts.routing.priorityEntry')}
                    labelFor={labelFor}
                    tipFor={tipFor}
                    troubleFor={troubleFor}
                    busy={busy}
                    onReorder={store}
                  />
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    icon={<IconCompressAuto />}
                    kind="secondary"
                    disabled={busy}
                    hint={t('accounts.routing.priorityAutoHint')}
                    onClick={() => void store([])}
                  >
                    {t('accounts.routing.priorityAuto')}
                  </Button>
                </div>
              </>
            )}
          </div>
        )}
        <div data-new="free-in-order" className="-mt-2 pt-5">
          <FreeDownloadsSwitch />
        </div>
      </PriorityCard>

      {captcha}
    </div>
  );
}
