import { useRef, useState } from 'react';
import { Notice } from '@glimstone/react/Notice';
import { PickerGroups, catalogBrands } from '../../../components/CatalogTiles';
import { Button, HintBubble, Modal, PasswordInput, TextArea, TextInput } from '../../../components/ui';
import {
  ApiError,
  connectVpn,
  type VpnConnectFields,
  type VpnField,
  type VpnProvider,
  type VpnState,
} from '../../../lib/api';
import { VPN_PROVIDERS, type VpnProviderId } from '../../../lib/catalogs/vpnProviders';
import { IconShieldOn } from '../../../lib/glyphs';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { IconBack, IconClose, IconFolderOpen, IconLink } from '../../../lib/icons';
import { pageLang } from '../../../lib/picker';
import { useToast } from '../../../lib/toast';
import { SettingRow } from '../controls';
import { refusalText } from '../tx';
import { VpnMark, failureOf } from './VpnMark';

const FIELDS: Record<VpnField, { label: TranslationKey; hint?: TranslationKey; secret?: boolean }> = {
  config: { label: 'settings.vpn.field.config', hint: 'settings.vpn.field.configHint' },
  privateKey: { label: 'settings.vpn.field.privateKey', hint: 'settings.vpn.field.privateKeyHint', secret: true },
  address: { label: 'settings.vpn.field.address', hint: 'settings.vpn.field.addressHint' },
  accountNumber: {
    label: 'settings.vpn.field.accountNumber',
    hint: 'settings.vpn.field.accountNumberHint',
    secret: true,
  },
  token: { label: 'settings.vpn.field.token', hint: 'settings.vpn.field.tokenHint', secret: true },
  username: { label: 'settings.vpn.field.username', hint: 'settings.vpn.field.usernameHint' },
  password: { label: 'settings.vpn.field.password', secret: true },
  location: { label: 'settings.vpn.field.location', hint: 'settings.vpn.field.locationHint' },
};

type Values = VpnConnectFields;

/** What a provider's own configuration needs said before it is pasted. */
const NOTES: Partial<Record<string, TranslationKey>> = {
  kaspersky: 'settings.vpn.note.kaspersky',
  anonine: 'settings.vpn.note.anonine',
  nordvpn: 'settings.vpn.note.nordvpn',
  pia: 'settings.vpn.note.pia',
  torguard: 'settings.vpn.note.torguard',
};

/** What each provider takes as a location, and what an empty field means there. */
const LOCATION_HINTS: Partial<Record<string, TranslationKey>> = {
  nordvpn: 'settings.vpn.field.locationHint.nordvpn',
  pia: 'settings.vpn.field.locationHint.pia',
  mullvad: 'settings.vpn.field.locationHint.mullvad',
  hideme: 'settings.vpn.field.locationHint.hideme',
  torguard: 'settings.vpn.field.locationHint.torguard',
  azirevpn: 'settings.vpn.field.locationHint.azirevpn',
  obscura: 'settings.vpn.field.locationHint.obscura',
};

/**
 * VpnPicker is the window a VPN is added in, the way an account is: every
 * provider a tile, the form of the one picked in the same window. Opened on
 * a provider already set up, it is that provider's form alone. A stored login
 * is never sent back to the page, so its fields start empty and an empty field
 * keeps what is stored.
 */
export function VpnPicker({
  vpn,
  editing,
  hue,
  onClose,
  onState,
}: {
  vpn: VpnState;
  /** The provider to edit, instead of the list to add one from. */
  editing?: string;
  hue: number;
  onClose: () => void;
  onState: (next: VpnState) => void;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const [picked, setPicked] = useState(editing ?? '');
  const [last, setLast] = useState<string>();
  const [values, setValues] = useState<Values>({});
  const [missing, setMissing] = useState<VpnField | ''>('');
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);
  const p = vpn.providers.find((x) => x.id === picked);
  const current = vpn.providers.find((x) => x.id === vpn.active);

  // The providers that keep WireGuard to their own app stay in view, greyed
  // out, so nobody looks for them in vain.
  const offered = new Set<string>(vpn.providers.map((x) => x.id));
  const appOnly = VPN_PROVIDERS.entries.filter((e) => e.group === 'appOnly').map((e) => e.id);
  const groups = catalogBrands(
    VPN_PROVIDERS,
    {
      ids: [...vpn.providers.map((x) => x.id as VpnProviderId), ...appOnly],
      titles: { provider: '', appOnly: t('settings.vpn.appOnlyTitle') },
      glyph: () => <IconShieldOn />,
      lang: pageLang(),
      own: (e) => (offered.has(e.id) ? undefined : { status: t('settings.vpn.appOnlyTitle'), hint: t('settings.vpn.appOnlyHint') }),
    },
    (id) => {
      const configured = vpn.providers.find((x) => x.id === id)?.configured;
      return configured ? { sub: t('settings.vpn.state.saved'), held: true } : undefined;
    },
  );

  async function connect() {
    if (!p) return;
    setBusy(true);
    try {
      onState(await connectVpn(p.id, values));
      onClose();
    } catch (e) {
      const field = e instanceof ApiError ? e.field : undefined;
      if (field && p.fields.includes(field as VpnField)) setMissing(field as VpnField);
      else toast(refusalText(t, e), 'fail');
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  const set = (f: VpnField | 'name', v: string) => {
    setValues((prev) => ({ ...prev, [f]: v }));
    if (missing === f) setMissing('');
  };

  const name = p ? p.name : '';
  const filled = !!p && (p.configured || p.fields.every((f) => f === 'location' || values[f]?.trim()));

  return (
    <Modal
      title={p ? name : t('settings.vpn.pick')}
      hint={p ? undefined : t('settings.vpn.pickHint')}
      hue={hue}
      wide
      height="capped"
      closeOnBackdrop={!p}
      onClose={onClose}
      footer={
        p ? (
          <>
            {/* A new VPN's form leads back to the list it was picked from; an
                edit has no list behind it and offers the way out. */}
            {editing ? (
              <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
            ) : (
              <Button
                kind="secondary"
                labelled
                icon={<IconBack className="rtl:-scale-x-100" />}
                title={t('onboarding.back')}
                onClick={() => {
                  setPicked('');
                  setValues({});
                  setMissing('');
                }}
              />
            )}
            <span className="flex-1" />
            <Button icon={<IconLink />} disabled={busy || !filled} shake={shake} onClick={() => void connect()}>
              {t('settings.vpn.connect')}
            </Button>
          </>
        ) : (
          <>
            <span className="flex-1" />
            <Button kind="secondary" labelled icon={<IconClose />} title={t('common.cancel')} onClick={onClose} />
          </>
        )
      }
    >
      {!p ? (
        <PickerGroups
          groups={groups}
          selected={last}
          onPick={(id) => {
            setLast(id);
            setPicked(id);
          }}
        />
      ) : (
        <ConnectForm
          provider={p}
          current={current}
          values={values}
          missing={missing}
          onValue={set}
        />
      )}
    </Modal>
  );
}

function ConnectForm({
  provider: p,
  current,
  values,
  missing,
  onValue,
}: {
  provider: VpnProvider;
  current?: VpnProvider;
  values: Values;
  missing: VpnField | '';
  onValue: (f: VpnField | 'name', v: string) => void;
}) {
  const { t } = useT();
  const name = p.name;
  // An own configuration has no provider account to request a port in.
  const manual = p.portManual && p.id !== 'custom' ? 'settings.vpn.manualPortNote' : undefined;
  const note = NOTES[p.id] ?? manual;
  const hintOf = (f: VpnField) => {
    const key = (f === 'location' && LOCATION_HINTS[p.id]) || FIELDS[f].hint;
    return key && t(key, { name });
  };
  return (
    <div data-new="picker-form" className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <VpnMark id={p.id} size={36} />
        <p className="text-sm text-stone-textSub">
          {t(p.portForwarding ? 'settings.vpn.portForwardingHint' : 'settings.vpn.noPortForwardingHint', { name })}
        </p>
      </div>
      {note && <p className="text-sm text-stone-textSub">{t(note, { name })}</p>}
      {p.state === 'failed' && (
        <p role="status" className="text-sm text-statusFail">
          {failureOf(t, p)}
        </p>
      )}
      {current && current.id !== p.id && (
        <Notice tone="warn">{t('settings.vpn.replaces', { name, current: current.name })}</Notice>
      )}
      {p.configured && <p className="text-meta text-stone-textSub">{t('settings.vpn.keepSaved')}</p>}
      {p.fields.map((f) => (
        <div key={f} className="flex flex-col gap-1.5">
          {f === 'config' && <ConfigNameField value={values.name ?? ''} onValue={(v) => onValue('name', v)} />}
          {f === 'config' ? (
            <ConfigField
              hint={t(p.id === 'custom' ? 'settings.vpn.field.configHintOwn' : 'settings.vpn.field.configHint', { name })}
              value={values.config ?? ''}
              onValue={(v) => onValue('config', v)}
            />
          ) : (
            <SettingRow
              control="long"
              label={t(FIELDS[f].label)}
              hint={hintOf(f)}
            >
              {FIELDS[f].secret ? (
                <PasswordInput
                  autoComplete="off"
                  value={values[f] ?? ''}
                  onChange={(v) => onValue(f, v)}
                  showLabel={t('common.showPassword')}
                  hideLabel={t('common.hidePassword')}
                />
              ) : (
                <TextInput
                  dir="ltr"
                  autoComplete="off"
                  spellCheck={false}
                  value={values[f] ?? (f === 'location' ? (p.location ?? '') : '')}
                  onChange={(e) => onValue(f, e.target.value)}
                />
              )}
            </SettingRow>
          )}
          {missing === f && <p className="text-xs text-statusFail">{t('settings.vpn.field.missing')}</p>}
        </div>
      ))}
    </div>
  );
}

/** ConfigField takes a .conf file, picked or pasted. Its name stands above it, as for any text area. */
export function ConfigField({ hint, value, onValue }: { hint: string; value: string; onValue: (v: string) => void }) {
  const { t } = useT();
  const file = useRef<HTMLInputElement>(null);
  const label = t('settings.vpn.field.config');
  return (
    <>
      <span className="flex flex-wrap items-center justify-between gap-2">
        <span data-glim-label={label} className="flex items-center gap-1.5 text-sm text-stone-text">
          {label}
          <HintBubble hint={hint} />
        </span>
        <Button kind="secondary" icon={<IconFolderOpen width={16} height={16} />} onClick={() => file.current?.click()}>
          {t('settings.vpn.field.chooseFile')}
        </Button>
      </span>
      <TextArea
        dir="ltr"
        rows={6}
        spellCheck={false}
        aria-label={label}
        value={value}
        onChange={(e) => onValue(e.target.value)}
        className="font-mono text-meta"
      />
      <input
        ref={file}
        type="file"
        accept=".conf,text/plain"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          // Cleared so picking the same file again fires a change event.
          e.target.value = '';
          if (f) void f.text().then(onValue);
        }}
      />
    </>
  );
}

/** ConfigNameField is the name a file is kept under, such as its server or country. */
export function ConfigNameField({ value, onValue }: { value: string; onValue: (v: string) => void }) {
  const { t } = useT();
  return (
    <SettingRow control="long" label={t('settings.vpn.configs.name')} hint={t('settings.vpn.configs.nameHint')}>
      <TextInput autoComplete="off" spellCheck={false} value={value} onChange={(e) => onValue(e.target.value)} />
    </SettingRow>
  );
}
