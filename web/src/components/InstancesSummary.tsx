import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { StatusSummary } from '@glimstone/react/StatusSummary';
import type { Instance } from '../lib/api';
import { inRemoteWindow } from '../lib/basePath';
import { useT, type TranslationKey } from '../lib/i18n';
import { IconFleet } from '../lib/icons';
import { askPeer, type Reach } from '../lib/peerStats';
import { StatePill } from './StatePill';
import { Button, Card, CardFoot, SectionTitle } from './ui';

const REFRESH_MS = 10_000;

const STATE: Record<Exclude<Reach, 'online'>, TranslationKey> = {
  waiting: 'instances.notApproved',
  locked: 'instances.locked',
  away: 'instances.notReachable',
};

/** How each instance answers, by its name, null until all were asked once. */
function useReach(instances: Instance[]): Record<string, Reach> | null {
  const [reach, setReach] = useState<Record<string, Reach> | null>(null);
  const names = instances.map((i) => i.name).join('\n');
  useEffect(() => {
    if (names === '' || inRemoteWindow()) return;
    let alive = true;
    const ask = async () => {
      const answered = await Promise.all(
        names.split('\n').map(async (name) => [name, (await askPeer(`/api/instances/${encodeURIComponent(name)}`)).reach] as const),
      );
      if (alive) setReach(Object.fromEntries(answered));
    };
    void ask();
    const timer = setInterval(ask, REFRESH_MS);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [names]);
  return reach;
}

/**
 * The paired instances on the overview in one line, naming only those that are
 * not connected and why. Their cards stand on the Instances page, where the
 * button leads.
 */
export function InstancesSummary({ instances, hue }: { instances: Instance[]; hue?: number }) {
  const { t } = useT();
  const navigate = useNavigate();
  const reach = useReach(instances);
  if (instances.length === 0) return null;
  // A remote window may not ask another instance, and its list names only
  // those within reach.
  const known = reach !== null || inRemoteWindow();
  const others = instances.flatMap((i) => {
    const state = reach?.[i.name] ?? 'online';
    return state === 'online' ? [] : [{ name: i.displayName ?? i.name, state }];
  });
  const connected = t('overview.instancesConnected', { count: instances.length - others.length, total: instances.length });
  return (
    <Card hue={hue} className="flex flex-col gap-4">
      <SectionTitle>{t('overview.instances')}</SectionTitle>
      {/* An instance that is only closed is no fault. */}
      <StatusSummary
        tone={others.every((o) => o.state === 'away') ? 'ok' : 'warn'}
        title={known ? connected : t('instances.checking')}
      />
      {others.length > 0 && (
        <ul className="flex flex-col gap-3">
          {others.map(({ name, state }) => (
            <li key={name} className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
              <span className="min-w-0 text-sm text-stone-text [overflow-wrap:anywhere]">{name}</span>
              <StatePill label={t(STATE[state])} tone={state === 'away' ? 'neutral' : 'warn'} />
            </li>
          ))}
        </ul>
      )}
      <CardFoot>
        <Button kind="secondary" icon={<IconFleet />} onClick={() => navigate('/instances')}>
          {t('overview.instancesAll')}
        </Button>
      </CardFoot>
    </Card>
  );
}
