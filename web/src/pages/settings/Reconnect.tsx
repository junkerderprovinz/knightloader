import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { EntryCard, EntryCards } from '@glimstone/react/EntryCards';
import {
  Button,
  Card,
  CardFoot,
  ConfirmButton,
  EmptyState,
  Field,
  FieldError,
  IconBadge,
  InfoBubble,
  Modal,
  NumberInput,
  SectionTitle,
  TextArea,
  TextInput,
} from '../../components/ui';
import { Dropdown } from '../../components/Dropdown';
import { ReconnectScene } from '../../components/pictures/ReconnectScene';
import { Tabs } from '../../components/Tabs';
import {
  IconAdd,
  IconApply,
  IconClose,
  IconCollector,
  IconFleet,
  IconGlobe,
  IconImport,
  IconMoveDown,
  IconMoveUp,
  IconPlay,
  IconRetry,
  IconSearch,
  IconTrash,
} from '../../lib/icons';
import { useT } from '../../lib/i18n';
import { usePhoneLayout } from '../../lib/phoneLayout';
import { useDraft, useFieldError } from './context';
import { SettingRow } from './controls';
import { ModuleCard, useModuleFold } from './ModuleToggle';

/**
 * ReconnectCards set how this box asks the router for a new public address.
 * Only the chosen method's fields are shown; hidden values stay in the draft.
 * The stored router password comes back masked, the box stays empty and the
 * draft keeps the mask, which the save merges back. The check URL has no
 * default, so no address is reported to a service nobody chose. Automatic
 * reconnects run in internal/app/app_dispatch.go; these cards only run one on
 * request.
 */

/** Mirrors reconnect.Config. */
type Method = 'none' | 'command' | 'http' | 'upnp' | 'script';

interface ReconnectRequest {
  method?: string;
  url: string;
  headers?: Record<string, string>;
  body?: string;
}

interface ReconnectConfig {
  method: Method;
  username?: string;
  password?: string;
  router?: string;
  command?: string;
  args?: string[];
  requests?: ReconnectRequest[];
  interpreter?: string;
  interpreterArgs?: string[];
  script?: string;
  upnpLocation?: string;
  checkUrl?: string;
  intervalSeconds: number;
  timeoutSeconds: number;
}

/** GET /api/reconnect. */
export interface ReconnectState {
  busy: boolean;
  configured: boolean;
  /** The server's English sentence, used when the code has no translation. */
  reason?: string;
  /** The same fact as a code, which can be translated. */
  reasonCode?: string;
  reasonN?: number;
  reasonMethod?: string;
  reasonVar?: string;
}

/**
 * useReasonText translates the reason code and falls back to the server's
 * English sentence for a code this build does not know.
 */
export function useReasonText(state: ReconnectState | null): string {
  const { t } = useT();
  if (!state) return '';
  const code = state.reasonCode;
  if (!code) return state.reason ?? '';
  const key = `settings.reconnect.reason.${code}` as never;
  const text = t(key, { n: state.reasonN ?? 0, method: state.reasonMethod ?? '', var: state.reasonVar ?? '' });
  // t() returns the key itself when there is no entry.
  return text === key ? (state.reason ?? '') : text;
}

export async function fetchReconnectState(): Promise<ReconnectState> {
  const r = await fetch('/api/reconnect');
  if (!r.ok) throw new Error(String(r.status));
  return (await r.json()) as ReconnectState;
}

/** POST /api/reconnect. */
export interface RunResult {
  oldIp: string;
  newIp: string;
  checks: number;
  tookMs: number;
}

/**
 * runReconnect runs one reconnect with the saved settings. Null means another
 * run already holds the router, which is not a failure: its result belongs to
 * whoever started it.
 */
export async function runReconnect(): Promise<RunResult | null> {
  const r = await fetch('/api/reconnect', { method: 'POST' });
  if (r.status === 409) return null;
  if (!r.ok) throw new Error((await r.text()).trim() || String(r.status));
  return (await r.json()) as RunResult;
}

/** One line the import could not map. Mirrors reconnect.Problem. */
interface Problem {
  line: number;
  text: string;
  why: string;
}

/** POST /api/reconnect/import. */
interface ImportResult {
  requests: ReconnectRequest[];
  problems?: Problem[];
  variables?: string[];
  error?: string;
}

/** GET /api/reconnect/router. */
interface RouterAddress {
  address: string;
  interface?: string;
}

/** The mask for a stored router password; a protocol value shared with reconnect.RedactedPassword. */
const REDACTED = '********';

/**
 * The band reconnect.Sanitize folds these numbers into and the value it uses
 * when one is unset, shown so a save does not change a number unexpectedly.
 */
const INTERVAL = { lo: 1, hi: 60, fallback: 5 };
const TIMEOUT = { lo: 5, hi: 900, fallback: 120 };

const DEFAULTS: ReconnectConfig = {
  method: 'none',
  intervalSeconds: INTERVAL.fallback,
  timeoutSeconds: TIMEOUT.fallback,
};

/**
 * The methods in the order the Go constants declare them. "none" is not among
 * them: off is the module switch above, which keeps the method for later.
 */
const METHODS: { id: Exclude<Method, 'none'>; icon: ReactNode }[] = [
  { id: 'command', icon: <IconPlay width={16} height={16} /> },
  { id: 'http', icon: <IconGlobe width={16} height={16} /> },
  { id: 'upnp', icon: <IconFleet width={16} height={16} /> },
  { id: 'script', icon: <IconCollector width={16} height={16} /> },
];

/**
 * Check services offered as a shortcut, all plain-text endpoints. Host names
 * are not translated.
 */
const CHECK_PRESETS: { id: string; url: string }[] = [
  { id: 'ipify', url: 'https://api.ipify.org' },
  { id: 'icanhazip', url: 'https://icanhazip.com' },
  { id: 'ifconfig.me', url: 'https://ifconfig.me/ip' },
  { id: 'ipinfo.io', url: 'https://ipinfo.io/ip' },
  { id: 'checkip.amazonaws.com', url: 'https://checkip.amazonaws.com' },
];

/** lib/api.ts's Settings does not declare `reconnect`, hence the casts. */
function readReconnect(cfg: unknown): ReconnectConfig {
  return { ...DEFAULTS, ...((cfg as { reconnect?: ReconnectConfig }).reconnect ?? {}) };
}

/** The setup card takes `hue`, the router, check and run cards the three after it. */
export function ReconnectCards({ hue }: { hue: number }) {
  const { t } = useT();
  const { cfg, patch } = useDraft();
  const rc = readReconnect(cfg);
  const methodRefused = useRefusal('method');
  const { open } = useModuleFold('reconnect');

  // The draft as it stands, for a write that lands after an await, such as
  // the router lookup: built from the draft it started with, it would put back
  // whatever was typed meanwhile.
  const latest = useRef(cfg);
  latest.current = cfg;
  const write = useCallback(
    (fields: Partial<ReconnectConfig>) => {
      const next = { ...readReconnect(latest.current), ...fields };
      latest.current = { ...latest.current, reconnect: next } as typeof cfg;
      patch({ reconnect: next } as unknown as Parameters<typeof patch>[0]);
    },
    [patch],
  );

  const [state, setState] = useState<ReconnectState | null>(null);
  // The last run from this page, whose two addresses the picture shows.
  const [moved, setMoved] = useState<RunResult | null>(null);

  // Polled, since a hoster limit can start a run while the page is open.
  useEffect(() => {
    let alive = true;
    const read = async () => {
      try {
        const s = await fetchReconnectState();
        if (alive) setState(s);
      } catch {
        if (alive) setState(null);
      }
    };
    void read();
    const timer = window.setInterval(read, 5000);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, []);

  const off = rc.method === 'none';
  const requests = rc.method === 'http' ? (rc.requests ?? []) : null;

  return (
    <>
      <div className="flex flex-col gap-4">
        <ModuleCard id="reconnect" hue={hue} hint={t('settings.modules.about.reconnect')}>
          <SettingRow label={t('settings.reconnect.method')} hint={t('settings.reconnect.methodHint')}>
            <Tabs
              label={t('settings.reconnect.method')}
              variant="well"
              size="sm"
              inline
              hug
              labelled
              active={off ? null : rc.method}
              onSelect={(id) => write({ method: id as Method })}
              items={METHODS.map((m) => ({
                id: m.id,
                // The ids are a literal union, so each template is a real key.
                label: t(`settings.reconnect.method.${m.id}`),
                icon: m.icon,
              }))}
            />
          </SettingRow>
          {methodRefused.line}

          {requests?.length === 0 ? (
            <EmptyState art="router" nested title={t('settings.reconnect.requestsEmpty')} />
          ) : (
            <ReconnectScene
              method={rc.method}
              glyph={METHODS.find((m) => m.id === rc.method)?.icon}
              off={off}
              from={moved?.oldIp}
              to={moved?.newIp}
            />
          )}

          {off && <StateLine tone="muted">{t('settings.reconnect.offState')}</StateLine>}
          {rc.method === 'command' && <CommandFields rc={rc} write={write} />}
          {rc.method === 'http' && <RequestFields rc={rc} write={write} />}
          {rc.method === 'upnp' && <UPnPFields rc={rc} write={write} />}
          {rc.method === 'script' && <ScriptFields rc={rc} write={write} />}
        </ModuleCard>
        {open && requests && requests.length > 0 && <RequestCards hue={hue} requests={requests} write={write} />}
      </div>

      {open && usesRouterFields(rc.method) && <RouterCard hue={hue + 1} rc={rc} write={write} />}

      {!off && (
        <Card hue={hue + 2} className="flex flex-col gap-5">
          <SectionTitle>{t('settings.reconnect.checkTitle')}</SectionTitle>
          <CheckFields rc={rc} write={write} />
        </Card>
      )}

      <Card hue={hue + 3} className="flex flex-col gap-4">
        <SectionTitle>{t('settings.reconnect.runTitle')}</SectionTitle>
        <RunPanel state={state} disabled={off} onMoved={setMoved} />
      </Card>
    </>
  );
}

/** usesRouterFields tells which methods take the router login; UPnP asks the network instead. */
function usesRouterFields(m: Method): boolean {
  return m === 'command' || m === 'http' || m === 'script';
}

function CommandFields({ rc, write }: FieldProps) {
  const { t } = useT();
  const refused = useRefusal('command');
  return (
    <>
      <SettingRow control="long" label={t('settings.reconnect.command')} hint={t('settings.reconnect.commandHint')}>
        <TextInput
          {...refused.mark}
          dir="ltr"
          spellCheck={false}
          value={rc.command ?? ''}
          placeholder="/usr/local/bin/reconnect.sh"
          onChange={(e) => write({ command: e.target.value })}
        />
        {refused.line}
      </SettingRow>
      <Field label={t('settings.reconnect.args')} hint={t('settings.reconnect.argsHint')}>
        <LinesArea rows={3} lines={rc.args} placeholder="--router%%router%%" onLines={(v) => write({ args: v })} />
      </Field>
    </>
  );
}

function UPnPFields({ rc, write }: FieldProps) {
  const { t } = useT();
  return (
    <>
      <SettingRow
        control="long"
        label={t('settings.reconnect.upnpLocation')}
        hint={[t('settings.reconnect.upnpState'), t('settings.reconnect.upnpLocationHint')]}
      >
        <TextInput
          dir="ltr"
          spellCheck={false}
          value={rc.upnpLocation ?? ''}
          placeholder="http://192.168.1.1:5000/rootDesc.xml"
          onChange={(e) => write({ upnpLocation: e.target.value })}
        />
      </SettingRow>
    </>
  );
}

function ScriptFields({ rc, write }: FieldProps) {
  const { t } = useT();
  const interpreterRefused = useRefusal('interpreter');
  const scriptRefused = useRefusal('script');
  return (
    <>
      <div className="flex flex-col gap-4">
        <SettingRow
          control="long"
          label={t('settings.reconnect.interpreter')}
          hint={t('settings.reconnect.interpreterHint')}
        >
          <TextInput
            {...interpreterRefused.mark}
            dir="ltr"
            spellCheck={false}
            value={rc.interpreter ?? ''}
            placeholder="/bin/sh"
            onChange={(e) => write({ interpreter: e.target.value })}
          />
          {interpreterRefused.line}
        </SettingRow>
        <Field
          label={t('settings.reconnect.interpreterArgs')}
          hint={t('settings.reconnect.interpreterArgsHint')}
        >
          <LinesArea
            rows={2}
            lines={rc.interpreterArgs}
            placeholder="-e"
            onLines={(v) => write({ interpreterArgs: v })}
          />
        </Field>
      </div>
      <Field label={t('settings.reconnect.script')} hint={t('settings.reconnect.scriptHint')}>
        <TextArea
          {...scriptRefused.mark}
          dir="ltr"
          rows={8}
          spellCheck={false}
          value={rc.script ?? ''}
          onChange={(e) => write({ script: e.target.value })}
        />
        {scriptRefused.line}
      </Field>
    </>
  );
}

/**
 * RouterCard holds the router login, the %%router%%, %%username%% and
 * %%password%% variables of the three methods that talk to the router.
 */
function RouterCard({ hue, rc, write }: FieldProps & { hue: number }) {
  const { t } = useT();
  const [finding, setFinding] = useState(false);
  const [found, setFound] = useState('');
  const [failed, setFailed] = useState('');

  const routerRefused = useRefusal('router');

  // An untouched draft keeps the mask, which tells the save "unchanged".
  const stored = rc.password === REDACTED;

  async function find() {
    setFinding(true);
    setFound('');
    setFailed('');
    try {
      const r = await fetch('/api/reconnect/router');
      if (!r.ok) throw new Error((await r.text()).trim() || String(r.status));
      const a = (await r.json()) as RouterAddress;
      write({ router: a.address });
      setFound(
        a.interface
          ? t('settings.reconnect.routerFoundVia', { address: a.address, iface: a.interface })
          : t('settings.reconnect.routerFound', { address: a.address }),
      );
    } catch (e) {
      // A failed lookup is named rather than silent.
      setFailed(t('settings.reconnect.routerFailed', { reason: String(e).replace(/^Error:\s*/, '') }));
    } finally {
      setFinding(false);
    }
  }

  return (
    <Card hue={hue} className="flex flex-col gap-5">
      <SectionTitle>{t('picture.reconnect.router')}</SectionTitle>
      <div className="flex flex-col gap-4">
        <SettingRow control="long" label={t('settings.reconnect.router')} hint={t('settings.reconnect.routerHint')}>
          <TextInput
            {...routerRefused.mark}
            dir="ltr"
            spellCheck={false}
            value={rc.router ?? ''}
            placeholder="192.168.1.1"
            onChange={(e) => write({ router: e.target.value })}
          />
          {routerRefused.line}
        </SettingRow>
        <SettingRow control="long" label={t('settings.reconnect.username')} hint={t('settings.reconnect.usernameHint')}>
          <TextInput
            dir="ltr"
            autoComplete="off"
            spellCheck={false}
            value={rc.username ?? ''}
            onChange={(e) => write({ username: e.target.value })}
          />
        </SettingRow>
        <SettingRow control="long" label={t('settings.reconnect.password')} hint={t('settings.reconnect.passwordHint')}>
          <TextInput
            type="password"
            dir="ltr"
            autoComplete="new-password"
            value={stored ? '' : (rc.password ?? '')}
            placeholder={stored ? t('settings.reconnect.passwordStored') : ''}
            onChange={(e) => write({ password: e.target.value })}
          />
        </SettingRow>
      </div>
      {found && <StateLine tone="muted">{found}</StateLine>}
      {failed && <StateLine tone="warn">{failed}</StateLine>}
      <CardFoot>
        <Button kind="secondary" disabled={finding} onClick={find} icon={<IconSearch width={16} height={16} />}>
          {finding ? t('settings.reconnect.routerFinding') : t('settings.reconnect.routerFind')}
        </Button>
      </CardFoot>
    </Card>
  );
}

/** RequestFields adds to the requests, which RequestCards lists. */
function RequestFields({ rc, write }: FieldProps) {
  const { t } = useT();
  const [importing, setImporting] = useState(false);
  const rows = rc.requests ?? [];
  const refused = useRefusal('requests');

  return (
    <>
      <SettingRow label={t('settings.reconnect.requests')} hint={t('settings.reconnect.requestsHint')}>
        <CardFoot>
          <Button kind="secondary" icon={<IconImport />} onClick={() => setImporting(true)}>
            {t('settings.reconnect.import')}
          </Button>
          <Button
            kind="secondary"
            icon={<IconAdd width={16} height={16} />}
            onClick={() => write({ requests: [...rows, { method: 'GET', url: '' }] })}
          >
            {t('settings.reconnect.requestAdd')}
          </Button>
        </CardFoot>
      </SettingRow>
      {refused.line}
      {importing && (
        <ImportPanel
          replaces={rows.length > 0}
          onClose={() => setImporting(false)}
          onUse={(requests) => {
            write({ requests });
            setImporting(false);
          }}
        />
      )}
    </>
  );
}

function RequestCards({
  hue,
  requests,
  write,
}: {
  hue: number;
  requests: ReconnectRequest[];
  write: FieldProps['write'];
}) {
  const move = (i: number, by: number) => {
    const to = i + by;
    if (to < 0 || to >= requests.length) return;
    const next = [...requests];
    [next[i], next[to]] = [next[to], next[i]];
    write({ requests: next });
  };

  return (
    <EntryCards>
      {requests.map((q, i) => (
        <RequestCard
          key={i}
          hue={hue}
          index={i}
          last={i === requests.length - 1}
          row={q}
          onChange={(fields) => write({ requests: requests.map((r, n) => (n === i ? { ...r, ...fields } : r)) })}
          onMove={(by) => move(i, by)}
          onRemove={() => write({ requests: requests.filter((_, n) => n !== i) })}
        />
      ))}
    </EntryCards>
  );
}

/** The verbs a router script uses; free entry would let a typo reach the router. */
const VERBS = ['GET', 'POST', 'PUT', 'DELETE', 'HEAD'];

function RequestCard({
  hue,
  index,
  last,
  row,
  onChange,
  onMove,
  onRemove,
}: {
  hue: number;
  index: number;
  last: boolean;
  row: ReconnectRequest;
  onChange: (fields: Partial<ReconnectRequest>) => void;
  onMove: (by: number) => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const compact = usePhoneLayout();
  const urlRefused = useRefusal(`requests.${index}.url`);
  const step = t('settings.reconnect.requestStep', { n: index + 1 });
  return (
    <EntryCard
      hueIndex={hue}
      label={step}
      end={
        // `labelled`, so the actions follow the Beschriftung setting.
        <>
          <IconBadge
            labelled={!compact}
            icon={<IconMoveUp width={16} height={16} />}
            hue={index}
            title={t('settings.reconnect.requestUp')}
            aria-label={t('settings.reconnect.requestUp')}
            disabled={index === 0}
            onClick={() => onMove(-1)}
          />
          <IconBadge
            labelled={!compact}
            icon={<IconMoveDown width={16} height={16} />}
            hue={index}
            title={t('settings.reconnect.requestDown')}
            aria-label={t('settings.reconnect.requestDown')}
            disabled={last}
            onClick={() => onMove(1)}
          />
          <IconBadge
            labelled={!compact}
            icon={<IconTrash width={16} height={16} />}
            hue={index}
            title={t('settings.reconnect.requestRemove')}
            aria-label={t('settings.reconnect.requestRemove')}
            onClick={onRemove}
          />
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <SettingRow control="long" label={t('settings.reconnect.requestMethod')}>
          <Dropdown
            label={t('settings.reconnect.requestMethod')}
            value={(row.method || 'GET').toUpperCase()}
            onChange={(v) => onChange({ method: v })}
            options={VERBS.map((v) => ({ value: v, label: v }))}
          />
        </SettingRow>
        <SettingRow
          control="long"
          label={t('settings.reconnect.requestUrl')}
          hint={t('settings.reconnect.requestUrlHint')}
        >
          <TextInput
            {...urlRefused.mark}
            dir="ltr"
            spellCheck={false}
            value={row.url}
            placeholder="http://%%router%%/login.cgi"
            onChange={(e) => onChange({ url: e.target.value })}
          />
          {urlRefused.line}
        </SettingRow>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field label={t('settings.reconnect.requestHeaders')} hint={t('settings.reconnect.requestHeadersHint')}>
          <HeadersArea headers={row.headers} onHeaders={(h) => onChange({ headers: h })} />
        </Field>
        <Field label={t('settings.reconnect.requestBody')} hint={t('settings.reconnect.requestBodyHint')}>
          <TextArea
            dir="ltr"
            rows={3}
            spellCheck={false}
            value={row.body ?? ''}
            placeholder="user=%%username%%&pass=%%password%%"
            onChange={(e) => onChange({ body: e.target.value })}
          />
        </Field>
      </div>
    </EntryCard>
  );
}

/**
 * ImportPanel reads a LiveHeader script in a window, showing what mapped and
 * every refused line side by side. A script with a refused line cannot be used, since
 * half a router script logs in without rebooting.
 */
function ImportPanel({
  replaces,
  onClose,
  onUse,
}: {
  /** Whether the list it would replace holds requests already. */
  replaces: boolean;
  onClose: () => void;
  onUse: (requests: ReconnectRequest[]) => void;
}) {
  const { t } = useT();
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [failed, setFailed] = useState('');

  async function read() {
    setBusy(true);
    setFailed('');
    try {
      const r = await fetch('/api/reconnect/import', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text }),
      });
      if (!r.ok) throw new Error((await r.text()).trim() || String(r.status));
      setResult((await r.json()) as ImportResult);
    } catch (e) {
      setFailed(t('settings.reconnect.importFailed', { reason: String(e).replace(/^Error:\s*/, '') }));
    } finally {
      setBusy(false);
    }
  }

  const mapped = result?.requests ?? [];
  const problems = result?.problems ?? [];
  const refused = Boolean(result?.error);

  return (
    <Modal
      title={t('settings.reconnect.import')}
      height="capped"
      wide
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <Button kind="secondary" labelled icon={<IconClose />} title={t('settings.reconnect.importClose')} onClick={onClose} />
          {/* Read or use, never both; an edit drops the result. */}
          {result && replaces ? (
            <ConfirmButton
              verb="overwrite"
              label={t('settings.reconnect.importUse', { n: mapped.length })}
              icon={<IconApply />}
              tone="accent"
              disabled={refused || mapped.length === 0}
              onConfirm={() => onUse(mapped)}
            />
          ) : result ? (
            <Button icon={<IconApply />} disabled={refused || mapped.length === 0} onClick={() => onUse(mapped)}>
              {t('settings.reconnect.importUse', { n: mapped.length })}
            </Button>
          ) : (
            <Button icon={<IconImport />} disabled={busy || text.trim() === ''} onClick={read}>
              {busy ? t('settings.reconnect.importReading') : t('settings.reconnect.importRead')}
            </Button>
          )}
        </>
      }
    >
      <Field label={t('settings.reconnect.importLabel')} hint={t('settings.reconnect.importHint')}>
        <TextArea
          dir="ltr"
          rows={8}
          spellCheck={false}
          value={text}
          placeholder={'[[[HSRC]]]\nGET /login.cgi HTTP/1.1\nHost: %%%routerip%%%\n[[[/HSRC]]]'}
          // Any edit invalidates the last reading, so Use never applies stale requests.
          onChange={(e) => {
            setText(e.target.value);
            setResult(null);
          }}
        />
      </Field>

      {failed && <StateLine tone="fail">{failed}</StateLine>}

      {result && (
        <div className="flex flex-col gap-3">
          <p className="text-xs text-stone-textSub">
            {t('settings.reconnect.importMapped', { n: mapped.length })}
            {problems.length > 0 && (
              <span className="text-statusWarn">
                {' · '}
                {t('settings.reconnect.importRefusedCount', { n: problems.length })}
              </span>
            )}
          </p>

          {mapped.length > 0 && (
            <ul className="flex flex-col gap-1">
              {mapped.map((q, i) => (
                <li key={i} className="text-xs">
                  <span className="glim-num me-2 text-stone-textMuted">{(q.method || 'GET').toUpperCase()}</span>
                  <span dir="ltr" className="break-all text-stone-textSub">
                    {q.url}
                  </span>
                </li>
              ))}
            </ul>
          )}

          {problems.length > 0 && (
            // Every refusal with its line number and the line itself.
            <ul className="flex max-h-56 flex-col gap-2 overflow-y-auto">
              {problems.map((p, i) => (
                <li key={i} className="text-xs">
                  <span className="glim-num text-stone-textMuted">
                    {t('settings.reconnect.importLine', { n: p.line })}
                  </span>
                  {/* A real space, so a screen reader does not run number and line together. */}
                  {' '}
                  <span dir="ltr" className="ms-2 break-all text-stone-textSub">
                    {p.text}
                  </span>
                  <span className="mt-0.5 block text-statusWarn">{p.why}</span>
                </li>
              ))}
            </ul>
          )}

          {refused && <StateLine tone="warn">{t('settings.reconnect.importBlocked')}</StateLine>}
        </div>
      )}
    </Modal>
  );
}

function CheckFields({ rc, write }: FieldProps) {
  const { t } = useT();
  const url = (rc.checkUrl ?? '').trim();
  const preset = CHECK_PRESETS.find((p) => p.url === url);

  const interval = rc.intervalSeconds;
  const timeout = rc.timeoutSeconds;
  const refused = useRefusal('checkUrl');

  return (
    <>
      <SettingRow control="long" label={t('settings.reconnect.checkUrl')} hint={t('settings.reconnect.checkUrlHint')}>
        <TextInput
          {...refused.mark}
          dir="ltr"
          spellCheck={false}
          value={rc.checkUrl ?? ''}
          placeholder="https://api.ipify.org"
          onChange={(e) => write({ checkUrl: e.target.value })}
        />
        {refused.line}
      </SettingRow>

      {/* No preset is selected while the URL is somebody's own. */}
      <SettingRow label={t('settings.reconnect.checkPresets')} hint={t('settings.reconnect.checkPresetsHint')}>
        <Tabs
          label={t('settings.reconnect.checkPresets')}
          size="sm"
          inline
          active={preset?.id ?? null}
          onSelect={(id) => write({ checkUrl: CHECK_PRESETS.find((p) => p.id === id)?.url ?? '' })}
          items={CHECK_PRESETS.map((p) => ({ id: p.id, label: p.id, title: p.url }))}
        />
      </SettingRow>

      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1.5">
          <SettingRow
            control="long"
            label={t('settings.reconnect.interval')}
            hint={t('settings.reconnect.intervalHint')}
          >
            <NumberInput
              value={interval}
              unit={t('fieldUnit.seconds', { n: interval })}
              min={INTERVAL.lo}
              max={INTERVAL.hi}
              onValue={(v) => write({ intervalSeconds: v })}
            />
          </SettingRow>
          <Clamped value={interval} band={INTERVAL} />
        </div>
        <div className="flex flex-col gap-1.5">
          <SettingRow
            control="long"
            label={t('settings.reconnect.timeout')}
            hint={t('settings.reconnect.timeoutHint')}
          >
            <NumberInput
              value={timeout}
              unit={t('fieldUnit.seconds', { n: timeout })}
              min={TIMEOUT.lo}
              max={TIMEOUT.hi}
              onValue={(v) => write({ timeoutSeconds: v })}
            />
          </SettingRow>
          <Clamped value={timeout} band={TIMEOUT} />
        </div>
      </div>
    </>
  );
}

/**
 * Clamped shows what a number outside the band will be stored as, mirroring
 * Sanitize: zero means unset and comes back as the default, not the floor.
 */
function Clamped({ value, band }: { value: number; band: { lo: number; hi: number; fallback: number } }) {
  const { t } = useT();
  const folded =
    value <= 0 ? band.fallback : value < band.lo ? band.lo : value > band.hi ? band.hi : 0;
  if (!folded) return null;
  return <StateLine tone="warn">{t('settings.reconnect.clamped', { n: folded })}</StateLine>;
}

/** RunPanel shows the state, the run button and when reconnects happen on their own. */
function RunPanel({
  state,
  disabled,
  onMoved,
}: {
  state: ReconnectState | null;
  disabled: boolean;
  onMoved: (result: RunResult) => void;
}) {
  const { t } = useT();
  // The state and the run use the saved configuration, which differs while
  // the form is dirty.
  const { dirty } = useDraft();
  const reasonText = useReasonText(state);
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<RunResult | null>(null);
  const [note, setNote] = useState<{ tone: Tone; text: string } | null>(null);

  const busy = running || Boolean(state?.busy);

  async function run() {
    setRunning(true);
    setResult(null);
    setNote(null);
    try {
      const res = await runReconnect();
      if (res) {
        setResult(res);
        onMoved(res);
      } else {
        setNote({ tone: 'muted', text: t('settings.reconnect.runBusy') });
      }
    } catch (e) {
      setNote({ tone: 'fail', text: t('settings.reconnect.runFailed', { reason: String(e).replace(/^Error:\s*/, '') }) });
    } finally {
      setRunning(false);
    }
  }

  return (
    <>
      <div className="flex flex-wrap items-center gap-4">
        <Fact
          label={state?.configured ? t('settings.reconnect.stateConfigured') : t('settings.reconnect.stateNotConfigured')}
          tone={state === null ? 'muted' : state.configured ? 'ok' : 'muted'}
        />
        {/* Only once something could run, or "not configured" and "ready" read
            as one sentence. */}
        {state?.configured && (
          <Fact
            label={busy ? t('settings.reconnect.stateBusy') : t('settings.reconnect.stateIdle')}
            tone={busy ? 'live' : 'muted'}
          />
        )}
        <span className="flex-1" />
        <Button kind="secondary" onClick={run} disabled={busy || disabled} icon={<IconRetry width={16} height={16} />}>
          {running ? t('settings.reconnect.running') : t('settings.reconnect.runNow')}
        </Button>
      </div>

      {/* While dirty this replaces the readiness line, which describes the saved
          configuration. */}
      {dirty && <StateLine tone="warn">{t('settings.reconnect.runUsesSaved')}</StateLine>}

      {/* Validate's own words, pointing at the missing field. */}
      {!dirty && state && !state.configured && !disabled && reasonText && (
        <StateLine tone="warn">{t('settings.reconnect.notReady', { reason: reasonText })}</StateLine>
      )}
      {state === null && <StateLine tone="muted">{t('settings.reconnect.stateUnreadable')}</StateLine>}

      {result && (
        <p className="text-xs text-statusOk">
          <span dir="ltr">
            {t('settings.reconnect.runMoved', { from: result.oldIp, to: result.newIp })}
          </span>
          <span className="glim-num text-stone-textMuted">
            {' · '}
            {t('settings.reconnect.runDetail', {
              n: result.checks,
              secs: (result.tookMs / 1000).toFixed(1),
            })}
          </span>
        </p>
      )}
      {note && <StateLine tone={note.tone}>{note.text}</StateLine>}

      <div className="flex items-center pt-1 text-xs text-stone-textSub">
        {t('settings.reconnect.policy')}
        <InfoBubble tip={t('settings.reconnect.policyHint')} />
      </div>
    </>
  );
}

/** Fact is one word of state behind a coloured dot. */
function Fact({ label, tone }: { label: string; tone: 'ok' | 'muted' | 'live' }) {
  const dot =
    tone === 'ok' ? 'bg-statusOkSolid' : tone === 'live' ? 'bg-accent glim-live' : 'bg-stone-surface3';
  return (
    <span className="flex items-center gap-2 text-xs text-stone-textSub">
      <span className={`h-2 w-2 shrink-0 rounded-[var(--radius-pill)] ${dot}`} />
      {label}
    </span>
  );
}

type Tone = 'muted' | 'warn' | 'fail';

/** StateLine is a fact in a state hue; explanations sit behind the (i). */
function StateLine({ tone, children }: { tone: Tone; children: ReactNode }) {
  const cls = tone === 'fail' ? 'text-statusFail' : tone === 'warn' ? 'text-statusWarn' : 'text-stone-textMuted';
  return <p className={`text-xs ${cls}`}>{children}</p>;
}

interface FieldProps {
  rc: ReconnectConfig;
  write: (fields: Partial<ReconnectConfig>) => void;
}

/**
 * useRefusal is the server's refusal of one reconnect field, named by its
 * path inside reconnect.Config such as "checkUrl", with the props that mark
 * its input and the line that goes beneath it.
 */
function useRefusal(field: string) {
  const text = useFieldError(`reconnect.${field}`);
  const id = useId();
  return {
    text,
    id,
    mark: text ? { 'aria-invalid': true, 'aria-describedby': id } : {},
    line: text ? <FieldError id={id}>{text}</FieldError> : null,
  };
}

/**
 * LinesArea edits a list one line at a time. It keeps its own text, because a
 * value joined from the array drops the empty line Enter makes; it re-seeds only
 * when the array disagrees with the text.
 */
function LinesArea({
  lines,
  rows,
  placeholder,
  onLines,
}: {
  lines?: string[];
  rows: number;
  placeholder?: string;
  onLines: (v: string[]) => void;
}) {
  const [text, setText] = useState(() => (lines ?? []).join('\n'));

  useEffect(() => {
    const incoming = lines ?? [];
    if (splitLines(text).join('\n') !== incoming.join('\n')) setText(incoming.join('\n'));
    // Follows the array arriving from elsewhere, not the typing that made it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lines]);

  return (
    <TextArea
      dir="ltr"
      rows={rows}
      spellCheck={false}
      value={text}
      placeholder={placeholder}
      onChange={(e) => {
        setText(e.target.value);
        onLines(splitLines(e.target.value));
      }}
    />
  );
}

/**
 * HeadersArea edits a request's headers as "Name: value" lines, keeping its own
 * text like LinesArea, since a name typed without its colon yet would vanish.
 */
function HeadersArea({
  headers,
  onHeaders,
}: {
  headers?: Record<string, string>;
  onHeaders: (h?: Record<string, string>) => void;
}) {
  const [text, setText] = useState(() => headersToText(headers));

  useEffect(() => {
    if (headersToText(textToHeaders(text)) !== headersToText(headers)) setText(headersToText(headers));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [headers]);

  return (
    <TextArea
      dir="ltr"
      rows={3}
      spellCheck={false}
      value={text}
      placeholder="Host: %%router%%"
      onChange={(e) => {
        setText(e.target.value);
        onHeaders(textToHeaders(e.target.value));
      }}
    />
  );
}

function splitLines(s: string): string[] {
  return s
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean);
}

/** headersToText writes "Name: value" lines, sorted so the text does not reshuffle. */
function headersToText(h?: Record<string, string>): string {
  if (!h) return '';
  return Object.keys(h)
    .sort()
    .map((k) => `${k}: ${h[k]}`)
    .join('\n');
}

function textToHeaders(s: string): Record<string, string> | undefined {
  const out: Record<string, string> = {};
  for (const line of s.split('\n')) {
    const at = line.indexOf(':');
    if (at <= 0) continue; // a line with no name is not a header; the server drops it too
    const name = line.slice(0, at).trim();
    if (name) out[name] = line.slice(at + 1).trim();
  }
  return Object.keys(out).length > 0 ? out : undefined;
}
