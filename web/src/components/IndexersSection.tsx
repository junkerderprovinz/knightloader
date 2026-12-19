// The Newznab indexers the link collector searches, on the accounts page. An
// indexer is a settings row plus an API key sealed on the instance
// (internal/api/routes_indexers.go), edited through its own routes like the
// Usenet servers. useIndexers holds the indexers and the window open over
// them, so the rows can stand in the page's one list of accounts.
import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  REDACTED_HEADER,
  type UsenetIndexerRow,
  type UsenetIndexerSave,
  deleteIndexer,
  fetchIndexers,
  saveIndexer,
  testIndexer,
} from '../lib/api';
import { useT } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { message } from '../lib/intake';
import { IconCheck, IconClose, IconSave, IconTrash } from '../lib/icons';
import { ADD_HUE, LIST_HUE, ServiceConnection, placeLine, switchAction } from './AccountConnection';
import type { ConnectionTest } from './ConnectionRow';
import { TestButton } from './TestButton';
import { Button, ConfirmButton, ErrorCard, LabelBadge, Modal, PasswordInput, TextInput, type ButtonVerdict } from './ui';
import { SettingRow } from '../pages/settings/controls';

type Checked = { ok: boolean; detail: string };

const BLANK: UsenetIndexerSave = { id: '', name: '', url: '', enabled: true, apiKey: '' };

/** The window open over the indexers. */
export type IndexerWindow = { kind: 'add' } | { kind: 'edit'; indexer: UsenetIndexerSave } | { kind: 'remove'; indexer: UsenetIndexerRow };

export interface Indexers {
  rows: UsenetIndexerRow[] | null;
  failed: boolean;
  checked: Record<string, Checked>;
  testing: ReadonlySet<string>;
  open: IndexerWindow | null;
  setOpen: (open: IndexerWindow | null) => void;
  load: () => Promise<void>;
  toggle: (row: UsenetIndexerRow, enabled: boolean) => Promise<void>;
  toggleAll: (enabled: boolean) => Promise<void>;
  test: (row: UsenetIndexerRow) => Promise<void>;
  save: (indexer: UsenetIndexerSave) => Promise<void>;
  remove: (row: UsenetIndexerRow) => Promise<void>;
}

export function useIndexers(): Indexers {
  const { t } = useT();
  const { toast } = useToast();
  const [rows, setRows] = useState<UsenetIndexerRow[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [open, setOpen] = useState<IndexerWindow | null>(null);
  const [checked, setChecked] = useState<Record<string, Checked>>({});
  const [testing, setTesting] = useState<ReadonlySet<string>>(new Set());

  const load = useCallback(async () => {
    try {
      setRows(await fetchIndexers());
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function toggle(r: UsenetIndexerRow, enabled: boolean) {
    setRows((cur) => cur?.map((x) => (x.id === r.id ? { ...x, enabled } : x)) ?? cur);
    try {
      setRows(await saveIndexer({ ...asSave(r), enabled }));
    } catch {
      toast(t('common.loadFailed'), 'fail');
      await load();
    }
  }

  async function toggleAll(enabled: boolean) {
    for (const r of rows ?? []) if (r.enabled !== enabled) await toggle(r, enabled);
  }

  async function test(r: UsenetIndexerRow) {
    setTesting((s) => new Set(s).add(r.id));
    try {
      const res = await testIndexer(asSave(r));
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

  async function save(x: UsenetIndexerSave) {
    setRows(await saveIndexer(x));
    setChecked((c) => {
      const next = { ...c };
      delete next[x.id];
      return next;
    });
  }

  async function remove(r: UsenetIndexerRow) {
    setOpen(null);
    try {
      await deleteIndexer(r.id);
      toast(t('accounts.removed'), 'info');
      await load();
    } catch {
      toast(t('common.loadFailed'), 'fail');
    }
  }

  return { rows, failed, checked, testing, open, setOpen, load, toggle, toggleAll, test, save, remove };
}

/** IndexerRows is the indexers as rows of the page's list, or a way to load them again. */
export function IndexerRows({ data }: { data: Indexers }) {
  const { t } = useT();
  if (data.rows === null) {
    return data.failed ? (
      <ErrorCard nested message={t('common.loadFailed')} retry={() => void data.load()} retryLabel={t('common.retry')} />
    ) : null;
  }
  return data.rows.map((r) => (
    <IndexerConnection
      key={r.id}
      row={r}
      checked={data.checked[r.id]}
      busy={data.testing.has(r.id)}
      onTest={() => void data.test(r)}
      onToggle={(v) => void data.toggle(r, v)}
      onEdit={() => data.setOpen({ kind: 'edit', indexer: asSave(r) })}
      onRemove={() => data.setOpen({ kind: 'remove', indexer: r })}
    />
  ));
}

/** IndexerWindows is the window open over the indexers, if any. */
export function IndexerWindows({ data }: { data: Indexers }) {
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
              onConfirm={() => void data.remove(open.indexer)}
            />
          </>
        }
      >
        <p className="text-sm text-stone-text">{t('accounts.removeConfirm', { name: open.indexer.name })}</p>
      </Modal>
    );
  }
  return (
    <IndexerDialog
      hue={open.kind === 'add' ? ADD_HUE : LIST_HUE}
      initial={open.kind === 'add' ? BLANK : open.indexer}
      onClose={() => setOpen(null)}
      onSave={data.save}
    />
  );
}

function hostOf(url: string): string {
  try {
    return new URL(url).hostname;
  } catch {
    return '';
  }
}

/** asSave is a listed row as a form starts from it: the stored key stays
 *  stored unless somebody types a new one. */
function asSave(r: UsenetIndexerRow): UsenetIndexerSave {
  const { hasKey, ...rest } = r;
  return { ...rest, apiKey: hasKey ? REDACTED_HEADER : '' };
}

function IndexerConnection({
  row,
  checked,
  busy,
  onTest,
  onToggle,
  onEdit,
  onRemove,
}: {
  row: UsenetIndexerRow;
  checked?: Checked;
  busy: boolean;
  onTest: () => void;
  onToggle: (enabled: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const test = useMemo<ConnectionTest | undefined>(
    () =>
      busy
        ? { busy: true }
        : checked && (checked.ok ? { tone: 'ok', title: t('accounts.ok') } : { tone: 'danger', title: checked.detail }),
    [busy, checked, t],
  );
  const failed = checked && !checked.ok;
  const badge = !row.enabled ? (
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
      name={row.name}
      host={hostOf(row.url)}
      status={placeLine(row.name, hostOf(row.url))}
      badges={badge}
      test={test}
      text={{ test: t('indexers.test'), edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[switchAction(t, row.enabled, onToggle)]}
      onTest={onTest}
      onEdit={onEdit}
      onRemove={onRemove}
    >
      {failed && <p className="glim-connection-status">{checked.detail}</p>}
    </ServiceConnection>
  );
}

function IndexerDialog({
  hue,
  initial,
  onClose,
  onSave,
}: {
  hue: number;
  initial: UsenetIndexerSave;
  onClose: () => void;
  onSave: (x: UsenetIndexerSave) => Promise<void>;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [x, setX] = useState<UsenetIndexerSave>(initial);
  const [result, setResult] = useState<Checked | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (patch: Partial<UsenetIndexerSave>) => {
    setX((cur) => ({ ...cur, ...patch }));
    setResult(null);
  };

  async function onTest(): Promise<ButtonVerdict> {
    try {
      const answer = await testIndexer(x);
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
      await onSave(x);
      toast(t('accounts.saved'), 'ok');
      onClose();
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setSaving(false);
    }
  }

  const filled = x.url.trim() !== '';
  return (
    <Modal
      title={initial.id ? t('indexers.editTitle', { name: initial.name }) : t('indexers.addTitle')}
      hint={initial.id ? undefined : t('indexers.hint')}
      hue={hue}
      onClose={onClose}
      footer={
        <>
          <span className="flex-1" />
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          <TestButton
            icon={<IconCheck />}
            label={t('indexers.test')}
            busyLabel={t('accounts.verifying')}
            words={{ ok: t('test.connected'), fail: t('test.notConnected') }}
            disabled={!filled || saving}
            run={onTest}
            resetKey={JSON.stringify(x)}
          />
          <Button icon={<IconSave />} onClick={() => void onSaveClick()} disabled={!filled || saving}>
            {saving ? t('accounts.saving') : t('accounts.save')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <SettingRow control="long" label={t('indexers.name')}>
          <TextInput autoComplete="off" value={x.name} onChange={(e) => set({ name: e.target.value })} />
        </SettingRow>
        <SettingRow control="long" label={t('indexers.url')} hint={t('indexers.urlHint')}>
          <TextInput autoComplete="off" dir="ltr" value={x.url} onChange={(e) => set({ url: e.target.value })} />
        </SettingRow>
        <SettingRow control="long" label={t('indexers.apiKey')} hint={t('indexers.apiKeyHint')}>
          <PasswordInput
            autoComplete="new-password"
            value={x.apiKey}
            onChange={(apiKey) => set({ apiKey })}
            showLabel={t('common.showPassword')}
            hideLabel={t('common.hidePassword')}
          />
        </SettingRow>
        {result && !result.ok && <p className="text-xs text-stone-textSub">{t('accounts.verifyFailed', { detail: result.detail })}</p>}
      </div>
    </Modal>
  );
}
