import { useEffect, useState } from 'react';
import { Dropdown } from '../../../components/Dropdown';
import { Button, Card, SectionTitle } from '../../../components/ui';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { IconShield } from '../../../lib/icons';
import { LOCK_AFTER_CHOICES, fetchMasterStatus, lockNow, setLockAfter, type MasterStatus } from '../../../lib/masterPassword';
import { useToast } from '../../../lib/toast';
import { SettingRow } from '../controls';

/** WindowLock locks the desktop window now or once nobody has used it for a while. It shows while a password is set. */
export function WindowLock({ hue, passwordSet }: { hue: number; passwordSet: boolean }) {
  const { t } = useT();
  const { toast } = useToast();
  const [status, setStatus] = useState<MasterStatus | null>(null);

  useEffect(() => {
    void fetchMasterStatus().then(setStatus);
  }, []);

  if (!status || !passwordSet) return null;

  return (
    <Card hue={hue} className="flex flex-col gap-5">
      <SectionTitle>{t('master.lockTitle')}</SectionTitle>
      <SettingRow control="long" label={t('master.lockAfter')} hint={t('master.lockAfterHint')}>
        <Dropdown
          label={t('master.lockAfter')}
          value={String(status.lockAfterMinutes)}
          options={LOCK_AFTER_CHOICES.map((m) => ({ value: String(m), label: t(`master.idle.${m}` as TranslationKey) }))}
          onChange={(v) => void setLockAfter(Number(v)).then(setStatus, () => toast(t('signin.failed'), 'fail'))}
        />
      </SettingRow>
      <div className="flex justify-end">
        <Button kind="secondary" icon={<IconShield />} onClick={() => void lockNow()}>
          {t('master.lockNow')}
        </Button>
      </div>
    </Card>
  );
}
