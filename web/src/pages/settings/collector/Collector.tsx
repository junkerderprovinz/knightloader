import { Card, NumberInput, SectionTitle, ToggleRow } from '../../../components/ui';
import { Tabs } from '../../../components/Tabs';
import { fetchOptions } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { useResource } from '../../../lib/useResource';
import { useDraft } from '../context';
import { SettingRow } from '../controls';
import { choices, useTx } from '../tx';

// The collector card: what happens to a batch on its way out of the collector.
// How long it waits, what happens to a link already in the list or already
// found dead, and where the confirmed batch lands in the queue.

export function CollectorCard({ hue }: { hue: number }) {
  const { t } = useT();
  const { tx } = useTx();
  const { cfg, patch } = useDraft();

  // The ids come from GET /api/options, which withholds confirm.UseGlobal
  // because a global default cannot defer to itself. Without an answer the
  // strips stay out rather than offering a guess at the policies.
  const { data: options } = useResource(fetchOptions);
  const policies = options?.confirmPolicies ?? [];

  // The countdown's switch is `autoConfirm` in the link intake card above.
  const autoConfirming = cfg.autoConfirm;

  // An older server may not send the field.
  const delay = cfg.autoConfirmDelay ?? 0;

  return (
    <Card hue={hue} className="flex flex-col gap-5">
      <SectionTitle>{t('settings.downloads.collectorTitle')}</SectionTitle>

      {/* While no countdown runs the box gives way to a reading that points at
          the switch. */}
      {autoConfirming ? (
        <SettingRow
          control="short"
          label={t('settings.downloads.autoConfirmDelay')}
          hint={t('settings.downloads.autoConfirmDelayHint')}
        >
          <NumberInput
            value={delay}
            min={0}
            max={86400}
            step={1}
            // The bounds of sanitizeConfirm. 0 confirms the moment a batch is
            // staged; it is not off.
            onValue={(v) => patch({ autoConfirmDelay: Math.max(0, Math.min(86400, Math.round(v) || 0)) })}
          />
        </SettingRow>
      ) : (
        <SettingRow
          label={t('settings.downloads.autoConfirmDelay')}
          hint={t('settings.downloads.autoConfirmDelayHint')}
        >
          <span className="text-sm text-stone-textSub">{t('settings.downloads.autoConfirmOff')}</span>
        </SettingRow>
      )}

      {/* What becomes of a link already in the list, or one a check has found
          gone, when a batch starts, by hand or by itself. The Start buttons'
          questions keep their answers here, in the same words. */}
      {policies.length > 0 && (
        <div data-new="start-questions" className="flex flex-col gap-5">
          <SettingRow label={tx('settings.downloads.dupesOnStart')} hint={tx('settings.downloads.dupesOnStartHint')}>
            <Tabs
              variant="well"
              size="sm"
              inline
              hug
              label={tx('settings.downloads.dupesOnStart')}
              active={cfg.dupesOnStart ?? ''}
              onSelect={(dupesOnStart) => patch({ dupesOnStart })}
              items={choices(tx, 'settings.downloads.onStart.', policies)}
            />
          </SettingRow>
          <SettingRow label={tx('settings.downloads.offlineOnStart')} hint={tx('settings.downloads.offlineOnStartHint')}>
            <Tabs
              variant="well"
              size="sm"
              inline
              hug
              label={tx('settings.downloads.offlineOnStart')}
              active={cfg.offlineOnStart ?? ''}
              onSelect={(offlineOnStart) => patch({ offlineOnStart })}
              items={choices(tx, 'settings.downloads.onStart.', policies)}
            />
          </SettingRow>
        </div>
      )}

      {/* app.startTasks applies it however the batch was confirmed. */}
      <ToggleRow
        checked={cfg.addAtTop ?? false}
        onChange={(addAtTop) => patch({ addAtTop })}
        label={t('settings.downloads.addAtTop')}
        hint={t('settings.downloads.addAtTopHint')}
      />
    </Card>
  );
}
