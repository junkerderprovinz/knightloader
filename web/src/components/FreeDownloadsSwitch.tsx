import { useEffect, useState } from 'react';
import { connectWS, fetchSettings, patchSettings } from '../lib/api';
import { useT } from '../lib/i18n';
import { useToast } from '../lib/toast';
import { ToggleRow } from './ui';

/**
 * FreeDownloadsSwitch shows the stored premiumOnly setting the other way
 * round. It reads and saves the setting itself, because the sidebar's Accounts
 * page has no settings draft. A change saved anywhere else arrives with the
 * settings broadcast.
 */
export function FreeDownloadsSwitch() {
  const { t } = useT();
  const { toast } = useToast();
  const [premiumOnly, setPremiumOnly] = useState<boolean | null>(null);

  useEffect(() => {
    let live = true;
    const load = () =>
      fetchSettings().then(
        (s) => {
          if (live) setPremiumOnly(s.premiumOnly);
        },
        () => {
          /* no switch rather than a guess at its state */
        },
      );
    void load();
    const close = connectWS((type) => type === 'settings' && void load(), ['settings']);
    return () => {
      live = false;
      close();
    };
  }, []);

  async function onChange(next: boolean) {
    setPremiumOnly(next);
    try {
      setPremiumOnly((await patchSettings({ premiumOnly: next })).premiumOnly);
    } catch (e) {
      setPremiumOnly(!next);
      toast(t('list.failed', { error: e instanceof Error ? e.message : String(e) }), 'fail');
    }
  }

  if (premiumOnly === null) return null;
  return (
    <ToggleRow
      label={t('settings.accounts.allowFree')}
      hint={t('settings.accounts.allowFreeHint')}
      checked={!premiumOnly}
      onChange={(allow) => void onChange(!allow)}
    />
  );
}
