// The own Usenet servers on the accounts page. A server is a settings row
// plus a sealed login (internal/api/routes_usenetservers.go), so it is edited
// through its own routes rather than the catalogue's credential dialog: it has
// a host, a port and limits that no debrid key has. useUsenetServers holds the
// servers and the window open over them, so the rows can stand in the page's
// one list of accounts while the windows stay put; a new server's window
// starts on the tiles of lib/usenetProviders.ts.
import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  REDACTED_HEADER,
  type UsenetServerRow,
  type UsenetServerSave,
  deleteUsenetServer,
  fetchUsenetServers,
  saveUsenetServer,
  testUsenetServer,
} from '../lib/api';
import { useT } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { message } from '../lib/intake';
import { IconBack, IconCheck, IconClose, IconGlobe, IconSave, IconTrash } from '../lib/icons';
import { USENET_PROVIDERS, type UsenetProvider } from '../lib/usenetProviders';
import { ADD_HUE, LIST_HUE, ServiceConnection, placeLine, switchAction } from './AccountConnection';
import type { ConnectionTest } from './ConnectionRow';
import { BrandPicker, type Brand } from './BrandPicker';
import { TestButton } from './TestButton';
import { Button, ConfirmButton, ErrorCard, LabelBadge, Modal, NumberInput, PasswordInput, TextInput, ToggleRow, type ButtonVerdict } from './ui';
import { SettingRow } from '../pages/settings/controls';

/** A server's last test on this page, kept until the page is left. */
type Checked = { ok: boolean; detail: string };

const BLANK: UsenetServerSave = {
  id: '',
  host: '',
  port: 563,
  tls: true,
  connections: 8,
  level: 0,
  retentionDays: 0,
  optional: false,
  enabled: true,
  username: '',
  password: '',
};

/** The window open over the servers. */
export type UsenetWindow = { kind: 'add' } | { kind: 'edit'; server: UsenetServerSave } | { kind: 'remove'; server: UsenetServerRow };

export interface UsenetServers {
  rows: UsenetServerRow[] | null;
  failed: boolean;
  checked: Record<string, Checked>;
  testing: ReadonlySet<string>;
  open: UsenetWindow | null;
  setOpen: (open: UsenetWindow | null) => void;
  load: () => Promise<void>;
  toggle: (row: UsenetServerRow, enabled: boolean) => Promise<void>;
  toggleAll: (enabled: boolean) => Promise<void>;
  test: (row: UsenetServerRow) => Promise<void>;
  save: (server: UsenetServerSave) => Promise<void>;
  remove: (row: UsenetServerRow) => Promise<void>;
}

/** useUsenetServers loads the servers. onChanged hears every saved change, which the priority card follows. */
export function useUsenetServers(onChanged?: () => void): UsenetServers {
  const { t } = useT();
  const { toast } = useToast();
  const [rows, setRows] = useState<UsenetServerRow[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [open, setOpen] = useState<UsenetWindow | null>(null);
  const [checked, setChecked] = useState<Record<string, Checked>>({});
  const [testing, setTesting] = useState<ReadonlySet<string>>(new Set());

  const load = useCallback(async () => {
    try {
      setRows(await fetchUsenetServers());
      setFailed(false);
    } catch {
      // The rows already shown stay; an empty list would read as no servers.
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function store(s: UsenetServerSave, enabled = s.enabled) {
    setRows(await saveUsenetServer({ ...s, enabled }));
    onChanged?.();
  }

  async function toggle(r: UsenetServerRow, enabled: boolean) {
    setRows((cur) => cur?.map((x) => (x.id === r.id ? { ...x, enabled } : x)) ?? cur);
    try {
      await store(asSave(r), enabled);
    } catch {
      toast(t('common.loadFailed'), 'fail');
      await load();
    }
  }

  // One after another, since every save answers with the whole list.
  async function toggleAll(enabled: boolean) {
    for (const r of rows ?? []) if (r.enabled !== enabled) await toggle(r, enabled);
  }

  // A test that could not run at all reads as a failure on the row's button.
  async function test(r: UsenetServerRow) {
    setTesting((s) => new Set(s).add(r.id));
    try {
      const res = await testUsenetServer(asSave(r));
      setChecked((c) => ({ ...c, [r.id]: res }));
    } catch {
      setChecked((c) => ({ ...c, [r.id]: { ok: false, detail: t('common.loadFailed') } }));
    } finally {
      setTesting((s) => {
        const next = new Set(s);
        next.delete(r.id);
        return next;
      });
    }
  }

  async function save(s: UsenetServerSave) {
    await store(s);
    setChecked((c) => {
      const next = { ...c };
      delete next[s.id];
      return next;
    });
  }

  async function remove(r: UsenetServerRow) {
    setOpen(null);
    try {
      await deleteUsenetServer(r.id);
      toast(t('accounts.removed'), 'info');
      await load();
      onChanged?.();
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
  }

  return { rows, failed, checked, testing, open, setOpen, load, toggle, toggleAll, test, save, remove };
}

/** usenetName is a server's name: its provider's, or its address, with its level where it has one. */
export function usenetName(t: ReturnType<typeof useT>['t'], r: UsenetServerRow): string {
  const name = USENET_PROVIDERS.find((p) => p.host === r.host)?.name ?? r.host;
  return r.level > 0 ? `${name} · ${t('accounts.usenet.levelShort', { n: r.level })}` : name;
}

/** UsenetServerRows is the servers as rows of the page's list, or a way to load them again. */
export function UsenetServerRows({ data }: { data: UsenetServers }) {
  const { t } = useT();
  if (data.rows === null) {
    return data.failed ? (
      <ErrorCard nested message={t('common.loadFailed')} retry={() => void data.load()} retryLabel={t('common.retry')} />
    ) : null;
  }
  return data.rows.map((r) => (
    <UsenetConnection
      key={r.id}
      server={r}
      name={usenetName(t, r)}
      checked={data.checked[r.id]}
      busy={data.testing.has(r.id)}
      onTest={() => void data.test(r)}
      onToggle={(v) => void data.toggle(r, v)}
      onEdit={() => data.setOpen({ kind: 'edit', server: asSave(r) })}
      onRemove={() => data.setOpen({ kind: 'remove', server: r })}
    />
  ));
}

/** UsenetServerWindows is the window open over the servers, if any. */
export function UsenetServerWindows({ data }: { data: UsenetServers }) {
  const { t } = useT();
  const { open, setOpen } = data;
  if (!open) return null;
  if (open.kind === 'remove') {
    return (
      <Modal
        title={t('accounts.remove')}
        hue={LIST_HUE}
        onClose={() => setOpen(null)}
        footer={
          <>
            <span className="flex-1" />
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={() => setOpen(null)} />
            <ConfirmButton
              verb="remove"
              label={t('accounts.remove')}
              icon={<IconTrash width={16} height={16} />}
              onConfirm={() => void data.remove(open.server)}
            />
          </>
        }
      >
        <p className="text-sm text-stone-text">{t('accounts.removeConfirm', { name: open.server.host })}</p>
      </Modal>
    );
  }
  return (
    <ServerDialog
      hue={open.kind === 'add' ? ADD_HUE : LIST_HUE}
      initial={open.kind === 'add' ? BLANK : open.server}
      onClose={() => setOpen(null)}
      onSave={data.save}
    />
  );
}

/** asSave is a listed row as a form starts from it: the stored password stays
 *  stored unless somebody types a new one. */
function asSave(r: UsenetServerRow): UsenetServerSave {
  const { hasPassword, ...rest } = r;
  return { ...rest, password: hasPassword ? REDACTED_HEADER : '' };
}

/**
 * UsenetConnection is one server as a connection row. A server is checked only
 * when its Test button asks, so its badge says how the last test on this page
 * came out, and the button turns with it.
 */
function UsenetConnection({
  server,
  name,
  checked,
  busy,
  onTest,
  onToggle,
  onEdit,
  onRemove,
}: {
  server: UsenetServerRow;
  name: string;
  checked?: Checked;
  busy: boolean;
  onTest: () => void;
  onToggle: (enabled: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  // Held while nothing changes, since every new test object shakes a failed button once more.
  const test = useMemo<ConnectionTest | undefined>(
    () =>
      busy
        ? { busy: true }
        : checked && (checked.ok ? { tone: 'ok', title: t('accounts.ok') } : { tone: 'danger', title: checked.detail }),
    [busy, checked, t],
  );
  const provider = USENET_PROVIDERS.find((p) => p.host === server.host);
  const failed = checked && !checked.ok;
  const badge = !server.enabled ? (
    <LabelBadge label={t('accounts.disabled')} />
  ) : !checked ? (
    <LabelBadge label={t('accounts.unchecked')} />
  ) : checked.ok ? (
    <LabelBadge tone="ok" label={t('accounts.connected')} />
  ) : (
    <LabelBadge tone="fail" label={t('accounts.failed')} />
  );
  return (
    <ServiceConnection
      name={name}
      host={provider?.site ?? server.host}
      status={placeLine(name, server.host)}
      badges={badge}
      test={test}
      text={{ test: t('accounts.usenet.test'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[switchAction(t, server.enabled, onToggle)]}
      onTest={onTest}
      onEdit={onEdit}
      onRemove={onRemove}
    >
      {failed && <p className="glim-connection-status">{checked.detail}</p>}
    </ServiceConnection>
  );
}

/** The tile for a server of a provider the catalogue does not know. */
const OTHER = 'other';

/**
 * ServerDialog is the window a server is added in, the way an account is:
 * every well-known provider a tile, and the form of the one picked in the same
 * window with its server, port and encryption filled in. Opened on a stored
 * server, it is that server's form alone.
 */
function ServerDialog({
  hue,
  initial,
  onClose,
  onSave,
}: {
  hue: number;
  initial: UsenetServerSave;
  onClose: () => void;
  onSave: (s: UsenetServerSave) => Promise<void>;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [s, setS] = useState<UsenetServerSave>(initial);
  const [result, setResult] = useState<Checked | null>(null);
  const [saving, setSaving] = useState(false);
  const [picking, setPicking] = useState(!initial.id);
  const [provider, setProvider] = useState<UsenetProvider | null>(null);
  const [last, setLast] = useState<string>();
  const set = (patch: Partial<UsenetServerSave>) => {
    setS((cur) => ({ ...cur, ...patch }));
    setResult(null);
  };

  function pick(id: string) {
    const p = USENET_PROVIDERS.find((x) => x.id === id) ?? null;
    setLast(id);
    setProvider(p);
    setS(p ? { ...BLANK, host: p.host, port: p.port, connections: p.connections ?? BLANK.connections } : BLANK);
    setResult(null);
    setPicking(false);
  }

  // A handful of tiles is read at a glance, so the window has no search.
  const brands: Brand[] = [
    ...USENET_PROVIDERS.map((p) => ({ id: p.id, name: p.name, host: p.site })),
    {
      id: OTHER,
      name: t('accounts.usenet.other'),
      mark: (
        <span className="glim-house-mark flex h-full w-full items-center justify-center">
          <IconGlobe width={18} height={18} />
        </span>
      ),
      paint: { tile: '#000000', ink: '#ffffff' },
    },
  ];

  // The button says whether the server took the login; a test that could not
  // run at all says why in a toast.
  async function onTest(): Promise<ButtonVerdict> {
    try {
      const answer = await testUsenetServer(s);
      setResult(answer);
      return answer.ok ? 'ok' : 'fail';
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
      return 'fail';
    }
  }

  async function onSaveClick() {
    setSaving(true);
    try {
      await onSave(s);
      toast(t('accounts.saved'), 'ok');
      onClose();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setSaving(false);
    }
  }

  const filled = s.host.trim() !== '';
  let title = t('accounts.usenet.addTitle');
  if (picking) title = t('accounts.usenet.pick');
  else if (initial.id) title = t('accounts.usenet.editTitle', { host: initial.host });
  else if (provider) title = t('accounts.addAccountTitle', { service: provider.name });

  const cancel = <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />;
  return (
    <Modal
      title={title}
      hint={initial.id ? undefined : t('accounts.usenet.hint')}
      hue={hue}
      // The picker's window, which the form of the picked provider stays in.
      pick={!initial.id}
      height={initial.id ? 'content' : 'capped'}
      closeOnBackdrop={picking}
      onClose={onClose}
      footer={
        picking ? (
          <>
            <span className="flex-1" />
            {cancel}
          </>
        ) : (
          <>
            {/* A new server's form leads back to the tiles it was picked from;
                an edit has no tiles behind it and offers the way out. */}
            {!initial.id && (
              <Button
                kind="secondary"
                labelled
                icon={<IconBack className="rtl:-scale-x-100" />}
                title={t('onboarding.back')}
                onClick={() => setPicking(true)}
              />
            )}
            <span className="flex-1" />
            {initial.id && cancel}
            <TestButton
              icon={<IconCheck />}
              label={t('accounts.usenet.test')}
              busyLabel={t('accounts.verifying')}
              words={{ ok: t('test.connected'), fail: t('test.notConnected') }}
              disabled={!filled || saving}
              run={onTest}
              resetKey={JSON.stringify(s)}
            />
            <Button icon={<IconSave />} onClick={() => void onSaveClick()} disabled={!filled || saving}>
              {saving ? t('accounts.saving') : t('accounts.save')}
            </Button>
          </>
        )
      }
    >
      {picking ? (
        <BrandPicker brands={brands} none="" selected={last} onPick={pick} />
      ) : (
        <div className="flex flex-col gap-4">
          <SettingRow control="long" label={t('accounts.usenet.host')} hint={t('accounts.usenet.hostHint')}>
            <TextInput autoComplete="off" value={s.host} onChange={(e) => set({ host: e.target.value })} />
          </SettingRow>
          <SettingRow control="short" label={t('accounts.usenet.port')} hint={t('accounts.usenet.portHint')}>
            <NumberInput value={s.port} min={0} max={65535} onValue={(n) => set({ port: n })} />
          </SettingRow>
          <SettingRow control="short" label={t('accounts.usenet.connections')} hint={t('accounts.usenet.connectionsHint')}>
            <NumberInput value={s.connections} min={1} max={100} onValue={(n) => set({ connections: n })} />
          </SettingRow>
          <ToggleRow
            label={t('accounts.usenet.tls')}
            hint={t('accounts.usenet.tlsHint')}
            checked={s.tls}
            onChange={(tls) => set({ tls, port: s.port === (s.tls ? 563 : 119) ? (tls ? 563 : 119) : s.port })}
          />
          <SettingRow control="long" label={t('accounts.usernameField')} hint={t('accounts.usenet.loginHint')}>
            <TextInput autoComplete="off" value={s.username} onChange={(e) => set({ username: e.target.value })} />
          </SettingRow>
          <SettingRow control="long" label={t('accounts.passwordField')} hint={t('accounts.usenet.loginHint')}>
            <PasswordInput
              autoComplete="new-password"
              value={s.password}
              onChange={(password) => set({ password })}
              showLabel={t('common.showPassword')}
              hideLabel={t('common.hidePassword')}
            />
          </SettingRow>
          <SettingRow control="short" label={t('accounts.usenet.level')} hint={t('accounts.usenet.levelHint')}>
            <NumberInput value={s.level} min={0} max={9} onValue={(n) => set({ level: n })} />
          </SettingRow>
          <SettingRow control="short" label={t('accounts.usenet.retention')} hint={t('accounts.usenet.retentionHint')}>
            <NumberInput
              value={s.retentionDays}
              unit={t('fieldUnit.days', { n: s.retentionDays })}
              min={0}
              onValue={(n) => set({ retentionDays: n })}
            />
          </SettingRow>
          <ToggleRow
            label={t('accounts.usenet.optional')}
            hint={t('accounts.usenet.optionalHint')}
            checked={s.optional}
            onChange={(optional) => set({ optional })}
          />
          {/* Why the server refused, above the buttons until the next test. */}
          {result && !result.ok && (
            <p className="text-xs text-stone-textSub">{t('accounts.verifyFailed', { detail: result.detail })}</p>
          )}
        </div>
      )}
    </Modal>
  );
}
