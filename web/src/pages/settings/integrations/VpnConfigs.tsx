import { useState } from 'react';
import { Button, CardFoot, ConfirmButton, IconBadge, LabelBadge, Modal, TextInput } from '../../../components/ui';
import {
  ApiError,
  addVpnConfig,
  pickVpnConfig,
  removeVpnConfig,
  renameVpnConfig,
  type VpnConfig,
  type VpnProvider,
  type VpnState,
} from '../../../lib/api';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { IconAdd, IconClose, IconConfirm, IconPencil, IconTrash } from '../../../lib/icons';
import { usePhoneLayout } from '../../../lib/phoneLayout';
import { useToast } from '../../../lib/toast';
import { SubCard } from '../controls';
import { refusalText } from '../tx';
import { ConfigField, ConfigNameField } from './VpnPicker';

/** How the engine refuses a file, in the reader's language. */
const REFUSED: Partial<Record<string, TranslationKey>> = {
  'vpn-config-invalid': 'settings.vpn.error.config',
  'vpn-config-no-dns': 'settings.vpn.error.noDns',
};

const pickClass = (on: boolean) =>
  `rounded-[var(--radius-control)] ring-inset transition-colors ${on ? 'bg-accentSoft ring-[1.5px] ring-accent' : 'ring-1 ring-transparent hover:bg-hover'}`;

/**
 * VpnConfigs is the list of WireGuard files a provider keeps, one per server:
 * the one picked connects, and when it does not come up or drops, the engine
 * moves on to the next. Each can be renamed and removed here, and the last one
 * removed takes the provider with it.
 */
export function VpnConfigs({
  provider: p,
  inUse,
  hue,
  act,
  onState,
}: {
  provider: VpnProvider;
  /** Whether the provider is the one the VPN uses. */
  inUse: boolean;
  hue: number;
  act: (call: () => Promise<VpnState>) => Promise<void>;
  onState: (next: VpnState) => void;
}) {
  const { t } = useT();
  // On a phone the buttons show their glyphs alone, so a row keeps to one line.
  const compact = usePhoneLayout();
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<string | null>(null);
  const title = t('settings.vpn.configs.title', { name: p.name });

  return (
    <div data-new="vpn-configs" className="mt-3 max-sm:mt-6">
      <SubCard label={title} hint={t('settings.vpn.configs.hint', { name: p.name })}>
        <div role="radiogroup" aria-label={title} className="flex flex-col gap-1 max-sm:pt-3">
          {(p.configs ?? []).map((c) =>
            renaming === c.id ? (
              <RenameRow
                key={c.id}
                config={c}
                hue={hue}
                onDone={() => setRenaming(null)}
                onRename={(name) => act(() => renameVpnConfig(p.id, c.id, name))}
              />
            ) : (
              <div key={c.id} className="flex items-center gap-x-3">
                <button
                  type="button"
                  role="radio"
                  aria-checked={c.id === p.configInUse}
                  onClick={() => {
                    if (c.id !== p.configInUse) void act(() => pickVpnConfig(p.id, c.id));
                  }}
                  className={`${pickClass(c.id === p.configInUse)} flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-start text-sm text-stone-text`}
                >
                  <span className="truncate">{c.name}</span>
                </button>
                {c.id === p.configInUse && (
                  <LabelBadge
                    label={t('settings.vpn.configs.inUse')}
                    tone={inUse && p.state === 'connected' ? 'ok' : undefined}
                  />
                )}
                <span className="ms-auto inline-flex items-center gap-2">
                  <Button
                    kind="secondary"
                    icon={<IconPencil width={16} height={16} />}
                    onClick={() => setRenaming(c.id)}
                    {...(compact ? { title: t('settings.vpn.configs.rename') } : { children: t('settings.vpn.configs.rename') })}
                  />
                  <ConfirmButton
                    verb="remove"
                    label={t('accounts.remove')}
                    icon={<IconTrash width={16} height={16} />}
                    hue={hue}
                    compact={compact}
                    onConfirm={() => void act(() => removeVpnConfig(p.id, c.id))}
                  />
                </span>
              </div>
            ),
          )}
        </div>
        <CardFoot>
          <Button kind="secondary" icon={<IconAdd width={16} height={16} />} onClick={() => setAdding(true)}>
            {t('settings.vpn.configs.add')}
          </Button>
        </CardFoot>
      </SubCard>
      {adding && <AddConfigWindow provider={p} hue={hue} onClose={() => setAdding(false)} onState={onState} />}
    </div>
  );
}

function RenameRow({
  config,
  hue,
  onRename,
  onDone,
}: {
  config: VpnConfig;
  hue: number;
  onRename: (name: string) => Promise<void>;
  onDone: () => void;
}) {
  const { t } = useT();
  const [name, setName] = useState(config.name);
  const save = async () => {
    if (name.trim() !== '' && name.trim() !== config.name) await onRename(name.trim());
    onDone();
  };
  return (
    <div className="flex items-center gap-2 px-1.5 py-1">
      <TextInput
        autoFocus
        aria-label={t('settings.vpn.configs.name')}
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') void save();
          if (e.key === 'Escape') onDone();
        }}
        className="min-w-0 flex-1"
      />
      <IconBadge
        labelled
        hue={hue}
        icon={<IconConfirm width={16} height={16} />}
        title={t('settings.vpn.configs.rename')}
        aria-label={t('settings.vpn.configs.rename')}
        onClick={() => void save()}
      />
      <IconBadge
        labelled
        hue={hue}
        icon={<IconClose width={16} height={16} />}
        title={t('common.cancel')}
        aria-label={t('common.cancel')}
        onClick={onDone}
      />
    </div>
  );
}

/** AddConfigWindow keeps another file for a provider; the tunnel stays on the one in use. */
function AddConfigWindow({
  provider: p,
  hue,
  onClose,
  onState,
}: {
  provider: VpnProvider;
  hue: number;
  onClose: () => void;
  onState: (next: VpnState) => void;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [name, setName] = useState('');
  const [config, setConfig] = useState('');
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);

  async function add() {
    setBusy(true);
    try {
      onState(await addVpnConfig(p.id, name, config));
      onClose();
    } catch (e) {
      const key = e instanceof ApiError && e.code ? REFUSED[e.code] : undefined;
      toast(key ? t(key, { name: p.name }) : refusalText(t, e), 'fail');
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={t('settings.vpn.configs.addTitle', { name: p.name })}
      hue={hue}
      wide
      onClose={onClose}
      footer={
        <>
          <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          <span className="flex-1" />
          <Button
            icon={<IconAdd />}
            disabled={busy || config.trim() === ''}
            shake={shake}
            onClick={() => void add()}
          >
            {t('settings.vpn.configs.add')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <ConfigNameField value={name} onValue={setName} />
        <div className="flex flex-col gap-1.5">
          <ConfigField
            hint={t(p.id === 'custom' ? 'settings.vpn.field.configHintOwn' : 'settings.vpn.field.configHint', { name: p.name })}
            value={config}
            onValue={setConfig}
          />
        </div>
      </div>
    </Modal>
  );
}
