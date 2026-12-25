import { useEffect, useState } from 'react';
import { RunStrip } from '@glimstone/react/RunStrip';
import { switchAction } from '../../../components/AccountConnection';
import { ConnectionRow, type ConnectionTest } from '../../../components/ConnectionRow';
import { FieldGroup, LabelBadge, NumberInput, TextInput, ToggleRow, useTooltip } from '../../../components/ui';
import { Tabs } from '../../../components/Tabs';
import { catalogEntry } from '../../../lib/catalogs/catalog';
import { NOTIFY_PROVIDERS } from '../../../lib/catalogs/notifyProviders';
import { IconLink } from '../../../lib/icons';
import { deliveryMarks, useDeliveryRunsText } from '../../../lib/deliveryRuns';
import { useT } from '../../../lib/i18n';
import {
  DEFAULT_TIMEOUT_SECONDS,
  MAX_ATTEMPTS,
  MAX_TIMEOUT_SECONDS,
  addressOf,
  hostOf,
  testEventTarget,
  type Channel,
  type ChannelOn,
  type EventTargetStatus,
  type Placeholder,
} from '../../../lib/eventtargets';
import { RowRefusal, SettingRow, Sheet } from '../controls';
import { ChannelFields } from './ChannelFields';
import { useKindName } from './kinds';
import { problemText } from './problems';
import { TargetEvents } from './TargetEvents';
import { TargetHealth } from './TargetHealth';
import { TargetProbe } from './TargetProbe';

/**
 * TargetRow shows one channel as a tile with its kind, its host and its last
 * messages, and everything about it in the window its Edit opens.
 */
export function TargetRow({
  row,
  index,
  open,
  triggers,
  placeholders,
  status,
  onToggle,
  onChange,
  onRemove,
}: {
  row: Channel;
  index: number;
  open: boolean;
  /** From GET /api/scripts/triggers. */
  triggers: string[];
  /** From GET /api/eventtargets/placeholders. */
  placeholders: Placeholder[];
  status?: EventTargetStatus;
  onToggle: () => void;
  onChange: (next: Channel) => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const runsText = useDeliveryRunsText();
  const kindName = useKindName();
  // Only the host, since ntfy and Gotify can take their credential in the query.
  const host = hostOf(addressOf(row)) || addressOf(row);
  const ticked = row.events?.length ?? 0;
  const on: ChannelOn = row.on || 'failure';
  const title = row.name?.trim() || kindName(row.kind);
  const [test, setTest] = useState<ConnectionTest>();
  const written = JSON.stringify(row);
  // A verdict is about the channel it tested, so an edit drops it.
  useEffect(() => setTest(undefined), [written]);

  async function sendTest() {
    setTest({ busy: true });
    try {
      const answer = await testEventTarget(row);
      setTest(
        answer.ok
          ? { tone: 'ok', title: t('test.sent') }
          : { tone: 'danger', title: [problemText(t, answer.code ?? 'invalid'), answer.error].filter(Boolean).join(' ') },
      );
    } catch (e) {
      setTest({ tone: 'danger', title: e instanceof Error ? e.message : String(e) });
    }
  }

  return (
    <div className="flex flex-col">
      <ConnectionRow
        name={title}
        mark={catalogEntry(NOTIFY_PROVIDERS, row.kind)?.mark ?? <IconLink />}
        status={host ? `${kindName(row.kind)} · ${host}` : kindName(row.kind)}
        badges={
          <>
            {!row.enabled && <LabelBadge label={t('settings.modules.off')} />}
            {ticked > 0 && <LabelBadge label={String(ticked)} tip={t('settings.eventTargets.events')} />}
          </>
        }
        text={{ test: t('settings.eventTargets.test'), edit: t('siteLogins.edit'), remove: t('settings.eventTargets.remove') }}
        test={test}
        actions={[switchAction(t, row.enabled, (enabled) => onChange({ ...row, enabled }))]}
        onTest={() => void sendTest()}
        onEdit={onToggle}
        onRemove={onRemove}
      >
        <RunStrip runs={deliveryMarks(status?.recent ?? [])} text={runsText} />
      </ConnectionRow>
      <RowRefusal field={`notifyChannels.${index}`} />

      {open && (
        <Sheet title={title} hue={index} wide onClose={onToggle}>
          <ToggleRow
            label={t('settings.eventTargets.enabled')}
            hint={t('settings.eventTargets.enabledHint')}
            checked={row.enabled}
            onChange={(v) => onChange({ ...row, enabled: v })}
            hue={index}
          />
          <SettingRow control="long" label={t('settings.eventTargets.name')} hint={t('settings.eventTargets.nameHint')}>
            <TextInput value={row.name ?? ''} onChange={(e) => onChange({ ...row, name: e.target.value })} />
          </SettingRow>

          <ChannelFields row={row} onChange={onChange} />
          {host !== '' && <p className="text-xs text-stone-textMuted">{t('settings.eventTargets.leavesTheBox', { host })}</p>}

          <SettingRow label={t('settings.eventTargets.on')} hint={t('settings.eventTargets.onHint')}>
            <Tabs
              variant="well"
              size="sm"
              inline
              hug
              label={t('settings.eventTargets.on')}
              active={on === 'never' ? 'failure' : on}
              onSelect={(id) => onChange({ ...row, on: id as ChannelOn })}
              items={[
                { id: 'failure', label: t('settings.eventTargets.on.failure') },
                { id: 'always', label: t('settings.eventTargets.on.always') },
              ]}
            />
          </SettingRow>

          <TargetEvents
            triggers={triggers}
            picked={row.events ?? []}
            hue={index}
            noneText={t('settings.eventTargets.eventsAll')}
            noneQuiet
            onChange={(next) => {
              const out = { ...row };
              if (next.length === 0) delete out.events;
              else out.events = next;
              onChange(out);
            }}
          />

          {row.kind === 'webhook' && <Placeholders list={placeholders} picked={row.events ?? []} />}

          <div className="flex flex-col gap-4">
            <SettingRow control="short" label={t('settings.eventTargets.attempts')} hint={t('settings.eventTargets.attemptsHint')}>
              <div className="flex items-center gap-2">
                <NumberInput
                  dir="ltr"
                  value={row.attempts ?? 0}
                  min={0}
                  max={MAX_ATTEMPTS}
                  step={1}
                  onValue={(v) => onChange({ ...row, attempts: clamp(v, MAX_ATTEMPTS) })}
                />
                <span className="shrink-0 text-meta text-stone-textMuted">
                  {(row.attempts ?? 0) === 0 ? t('settings.eventTargets.attemptsDefault') : String(row.attempts)}
                </span>
              </div>
            </SettingRow>
            <SettingRow control="short" label={t('settings.eventTargets.timeout')} hint={t('settings.eventTargets.timeoutHint')}>
              <div className="flex items-center gap-2">
                <NumberInput
                  dir="ltr"
                  value={row.timeoutSeconds ?? 0}
                  unit={t('fieldUnit.seconds', { n: row.timeoutSeconds ?? 0 })}
                  min={0}
                  max={MAX_TIMEOUT_SECONDS}
                  step={1}
                  onValue={(v) => onChange({ ...row, timeoutSeconds: clamp(v, MAX_TIMEOUT_SECONDS) })}
                />
                <span className="glim-num shrink-0 text-meta text-stone-textMuted">
                  {(row.timeoutSeconds ?? 0) === 0 ? DEFAULT_TIMEOUT_SECONDS : row.timeoutSeconds}
                </span>
              </div>
            </SettingRow>
          </div>

          <TargetHealth status={status} />
          <TargetProbe row={row} />
        </Sheet>
      )}
    </div>
  );
}

/** clamp keeps 0, which means the default, and the kit's ceiling. */
function clamp(v: number, max: number): number {
  if (!Number.isFinite(v)) return 0;
  const whole = Math.round(v);
  if (whole <= 0) return 0;
  return Math.min(whole, max);
}

/** PlaceholderChip is its own component because the tooltip is a hook. */
function PlaceholderChip({ name, tip: tipText, unused }: { name: string; tip: string; unused: boolean }) {
  const tip = useTooltip<HTMLElement>(tipText);
  return (
    <>
      <code
        dir="ltr"
        {...tip.triggerProps}
        className={`rounded-[var(--radius-pill)] bg-stone-surface2 px-1.5 py-0.5 text-meta ${
          unused ? 'text-stone-textMuted line-through' : 'text-stone-textSub'
        }`}
      >
        {name}
      </code>
      {tip.node}
    </>
  );
}

/**
 * Placeholders lists the names the server fills into a webhook's address,
 * headers and body, and marks the ones no ticked event carries. The event
 * programs show their own list with it.
 */
export function Placeholders({ list, picked, hint }: { list: Placeholder[]; picked: string[]; hint?: string }) {
  const { t } = useT();
  if (list.length === 0) return null;
  return (
    <FieldGroup label={t('settings.eventTargets.placeholders')} hint={hint ?? t('settings.eventTargets.placeholdersHint')}>
      <div className="flex flex-wrap gap-1.5">
        {list.map((p) => {
          const unused =
            picked.length > 0 && p.triggers !== undefined && p.triggers.length > 0 && !p.triggers.some((tr) => picked.includes(tr));
          const name = `%%${p.name}%%`;
          return (
            <PlaceholderChip
              key={p.name}
              name={name}
              unused={unused}
              tip={unused ? t('settings.eventTargets.placeholderUnused', { name }) : p.scope}
            />
          );
        })}
      </div>
    </FieldGroup>
  );
}
