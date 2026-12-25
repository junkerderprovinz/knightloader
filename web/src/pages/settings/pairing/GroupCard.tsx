// GroupCard lists who is in the group: this instance with the stage it is in
// and its key, the other instances and every phone and browser extension, each
// with the button that takes it out. The devices that wait for approval and
// those that did not follow the pairing into the fortress have cards above it.
import { useEffect, useState } from 'react';
import { Badge } from '@glimstone/react/Badge';
import { Notice } from '@glimstone/react/Notice';
import { BehindCard } from '../../../components/BehindCard';
import { RowButton } from '../../../components/ConnectionRow';
import { AwayBadge, InstanceRow, RouteBadge } from '../../../components/InstanceRow';
import { RemovalButton, type Removal } from '../../../components/InstanceRemoval';
import { Card, InfoBubble, SectionTitle } from '../../../components/ui';
import { approveDevice, fetchDeploymentInfo, pairedBetweenCalls, type ConnectInfo, type GroupMember } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { IconConfirm } from '../../../lib/icons';
import { usePhoneLayout } from '../../../lib/phoneLayout';
import { useToast } from '../../../lib/toast';
import { refusalText } from './PhraseCard';
import { STAGE_BADGE, clock, type PairStage } from './pairStage';

const routeOf = (m: GroupMember) => (m.direct ? 'lan' : m.linked ? 'yggdrasil' : 'relay');

function WaitRow({ text, seconds }: { text: string; seconds?: number }) {
  return (
    <div className="flex items-center gap-3 border-t border-stone-border/60 pt-3 text-sm text-stone-textSub">
      <span className="flex shrink-0 gap-1" aria-hidden="true">
        {[0, 1, 2].map((i) => (
          <span key={i} className="glim-live h-1.5 w-1.5 rounded-full bg-accentInk" style={{ animationDelay: `${i * 200}ms` }} />
        ))}
      </span>
      <span>{text}</span>
      {seconds !== undefined && <span className="glim-num ms-auto text-xs text-stone-textMuted">{clock(seconds)}</span>}
    </div>
  );
}

export function GroupCard({
  group,
  stage,
  joinedAgo,
  onRefresh,
  hue,
}: {
  group: ConnectInfo;
  stage: PairStage;
  /** Seconds since this instance entered its group, counted on between polls. */
  joinedAgo: number;
  /** Asks the server for the group again, after something was taken out. */
  onRefresh: () => void;
  hue?: number;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const compact = usePhoneLayout();
  const [approving, setApproving] = useState(false);
  const [ownKind, setOwnKind] = useState('');

  useEffect(() => {
    fetchDeploymentInfo()
      .then((d) => setOwnKind(d.kind || d.deployment))
      .catch(() => {});
  }, []);

  const removeButton = (r: Removal) => <RemovalButton removal={r} disabled={approving} inRow onRemoved={onRefresh} />;

  async function approve(id: string) {
    setApproving(true);
    try {
      await approveDevice(id);
      onRefresh();
    } catch (e) {
      toast(refusalText(t, e), 'fail');
    } finally {
      setApproving(false);
    }
  }

  // A device waiting for approval is listed once, under the approval.
  const waiting = new Set(group.pending.map((p) => p.id));
  const members = group.members.filter((m) => !waiting.has(m.id));
  const apps = group.apps.filter((a) => !waiting.has(a.id));
  const away = group.away.filter((m) => !members.some((there) => there.id === m.id));
  const badge = stage !== 'unpaired' && stage !== 'paired' ? STAGE_BADGE[stage] : null;

  return (
    <>
      {group.pending.length > 0 && (
        <div data-testid="pending">
          <Card hue={hue !== undefined ? hue + 1 : undefined} className="flex flex-col gap-3">
            <SectionTitle hint={t('pairing.pendingTip')}>{t('pairing.pendingTitle')}</SectionTitle>
            {group.pending.map((p) => (
              <InstanceRow
                key={p.id}
                name={p.name || p.id}
                deployment={p.kind === 'instance' ? group.members.find((m) => m.id === p.id)?.deployment : p.kind}
                note={t('pairing.fingerprint', { fingerprint: p.fingerprint })}
                buttons={
                  <>
                    {removeButton({ kind: 'refuse', id: p.id, name: p.name || p.id })}
                    <RowButton
                      compact={compact}
                      button={{
                        id: 'approve',
                        label: t('pairing.approve'),
                        icon: <IconConfirm />,
                        disabled: approving,
                        onClick: () => void approve(p.id),
                      }}
                    />
                  </>
                }
              />
            ))}
          </Card>
        </div>
      )}
      <BehindCard devices={group.behind} hue={hue !== undefined ? hue + 2 : undefined} onRemoved={onRefresh} />
      <Card hue={hue} className="flex flex-col gap-5">
        <SectionTitle hint={t('pairing.groupHint')}>{t('instances.title')}</SectionTitle>
        {group.awaiting && (
          <div role="status">
            <Notice tone="warn">{t('pairing.awaiting')}</Notice>
          </div>
        )}
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex min-w-0 flex-col gap-3" data-testid="members" data-new="pairing-group">
            <InstanceRow
              name={group.name}
              deployment={ownKind}
              badges={<Badge>{t('instances.thisInstance')}</Badge>}
              state={
                badge && (
                  <span data-testid="pair-state" className="inline-flex">
                    <Badge tone={badge.tone}>{t(badge.key)}</Badge>
                  </span>
                )
              }
              note={
                group.fingerprint && (
                  <span className="inline-flex items-center gap-1.5" data-testid="own-key">
                    <span className="glim-num">{t('pairing.ownKey', { fingerprint: group.fingerprint })}</span>
                    <InfoBubble tip={t('pairing.ownKeyTip')} />
                  </span>
                )
              }
            />
            {members.map((m) => (
              <InstanceRow
                key={m.id}
                name={m.name || m.id}
                deployment={m.deployment}
                badges={<RouteBadge route={routeOf(m)} />}
                buttons={removeButton({ kind: 'member', id: m.id, name: m.name || m.id })}
              />
            ))}
            {away.map((m) => (
              <InstanceRow
                key={m.id}
                name={m.name || m.id}
                deployment={m.deployment}
                state={<AwayBadge />}
                lastSeen={m.lastSeen}
                buttons={removeButton({ kind: 'member', id: m.id, name: m.name || m.id })}
              />
            ))}
            {apps.map((a) => {
              // An extension is there only while it makes a call.
              const gone = !a.connected && !pairedBetweenCalls(a);
              return (
                <InstanceRow
                  key={a.id}
                  name={a.name || a.id}
                  deployment={a.deployment}
                  // A phone and an extension reach the group through the relay alone.
                  badges={a.connected && <RouteBadge route="relay" />}
                  state={gone && <AwayBadge />}
                  lastSeen={gone ? a.lastSeen : undefined}
                  buttons={removeButton({ kind: 'app', id: a.id, name: a.name || a.id })}
                />
              );
            })}
          </div>
          {stage === 'new' ? (
            <WaitRow text={t('pairing.waitNext')} />
          ) : stage !== 'paired' && stage !== 'unpaired' ? (
            <WaitRow text={t('pairing.searching')} seconds={stage === 'searching' ? joinedAgo : undefined} />
          ) : null}
        </div>
      </Card>
    </>
  );
}
