// Instances shows the group as a net and every instance of it as a card, this
// one first and the phones of the group last. The cards stand on the page
// itself. Pairing happens on the Pairing page in
// Settings, which the floating Pairing action opens, group or none.
//
// The server says when links go from this instance to another or come in from
// a member of the group, and the net sends a parcel along that line. An
// instance that hands links over through the relay is not named by its call,
// so only its outgoing line and the lines of phones, extensions and members on
// this network carry parcels both ways.
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { InstanceGroup } from '@glimstone/react/InstanceGroup';
import {
  type ConnectInfo,
  type Instance,
  type Settings,
  connectWS,
  fetchConnect,
  fetchDeploymentInfo,
  fetchInstances,
  fetchSettings,
  pairedBetweenCalls,
  putAwayDroppedInstances,
} from '../lib/api';
import { useT } from '../lib/i18n';
import { openExternal, webAddress } from '../lib/external';
import { inRemoteWindow } from '../lib/basePath';
import { IconConfirm, IconLink } from '../lib/icons';
import { PageAction, PageActions } from '../components/PageActions';
import { fetchFeatures, type Feature } from './settings/features';
import { Button, Card, EmptyState, PageHeader } from '../components/ui';
import { GroupNet, SELF_KEY, useNetHover, type NetNode, type NetParcel } from '../components/GroupNet';
import { AppCard, AwayCard, InstanceCard } from '../components/InstanceCard';
import { BehindList } from '../components/BehindList';

/** How often the page asks who is there. The answer is this instance's own
 *  view of the group, so asking costs nothing on the network; each card reads
 *  its own figures. */
export const INSTANCES_REFRESH_MS = 20_000;

export function Instances({
  firstHue = 0,
}: {
  /** The palette position of the grid's first card, which follows the cards above it. */
  firstHue?: number;
}) {
  const { t } = useT();
  const navigate = useNavigate();
  const [peers, setPeers] = useState<Instance[] | null>(null);
  const [group, setGroup] = useState<ConnectInfo | null>(null);
  // The name set in settings/Access.tsx, so this instance shows like a peer,
  // and which build it is, for the glyph before that name.
  const [ownName, setOwnName] = useState('');
  const [ownKind, setOwnKind] = useState('');
  // The module's row while it is switched off. The server then lists no peers,
  // and the page says why instead of looking as if they were gone.
  const [off, setOff] = useState<Feature | null>(null);
  const net = useNetHover<HTMLDivElement>();
  // Whether each instance answered its card, by the card's key, so the net can
  // dim the node of one that does not.
  const [answers, setAnswers] = useState<Record<string, boolean>>({});
  const [parcels, setParcels] = useState<NetParcel[]>([]);
  const parcelId = useRef(0);
  // The socket is opened once, and whom a handover names is looked up in the
  // lists as they stand when it arrives.
  const entryNamed = useRef<(peer: string) => string | null>(() => null);

  const load = () => {
    fetchInstances()
      .then(setPeers)
      .catch(() => {});
    fetchConnect()
      .then(setGroup)
      .catch(() => {});
  };
  const loadOff = () =>
    fetchFeatures()
      .then((f) => setOff(f.modules.find((m) => m.id === 'federation' && m.verdict === 'shipped' && !m.enabled) ?? null))
      .catch(() => {});
  useEffect(() => {
    load();
    loadOff();
    fetchSettings()
      .then((s: Settings) => setOwnName(s.instanceName))
      .catch(() => {});
    fetchDeploymentInfo()
      .then((d) => setOwnKind(d.kind || d.deployment))
      .catch(() => {});
    const refresh = () => {
      if (document.visibilityState === 'visible') load();
    };
    const every20 = window.setInterval(refresh, INSTANCES_REFRESH_MS);
    document.addEventListener('visibilitychange', refresh);
    // A device arriving on the relay and leaving again after one call comes
    // as two events a moment apart, which one fetch answers.
    let groupChanged = 0;
    const close = connectWS(
      (type, data: { peer: string; out: boolean }) => {
        if (type === 'group') {
          window.clearTimeout(groupChanged);
          groupChanged = window.setTimeout(() => fetchConnect().then(setGroup).catch(() => {}), 500);
          return;
        }
        if (type === 'handover') {
          const key = entryNamed.current(data.peer);
          if (key) setParcels((on) => [...on, { id: parcelId.current++, key, out: data.out }]);
          return;
        }
        if (type !== 'settings') return;
        load();
        loadOff();
      },
      ['settings', 'handover', 'group'],
    );
    return () => {
      window.clearTimeout(groupChanged);
      window.clearInterval(every20);
      document.removeEventListener('visibilitychange', refresh);
      close();
    };
  }, []);

  // A device waiting for approval stands only on the Pairing card, where it
  // can be approved or refused, until it is part of the group.
  const waiting = new Set((group?.pending ?? []).map((d) => d.id));
  const apps = (group?.apps ?? []).filter((a) => !waiting.has(a.id));
  const shown = (peers ?? []).filter((p) => !p.relayId || !waiting.has(p.relayId));
  // An instance of the group that is closed or away keeps its card and its
  // node until somebody takes it out.
  const away = (group?.away ?? []).filter((m) => !shown.some((p) => p.relayId === m.id));

  // A member carries the key the Pairing page gives it, so the two pages name
  // one thing one way.
  const entryOf = (p: Instance) => `member:${p.name}`;
  const memberOf = (p: Instance) => group?.members.find((m) => m.id === p.relayId);
  const routeOf = (p: Instance) => {
    const member = memberOf(p);
    if (!member) return '';
    return member.direct ? t('pairing.direct') : member.linked ? t('pairing.viaYggdrasil') : t('pairing.viaRelay');
  };
  entryNamed.current = (peer) => {
    const instance = shown.find((p) => p.name === peer || p.relayId === peer);
    if (instance) return entryOf(instance);
    return apps.some((a) => a.id === peer) ? `app:${peer}` : null;
  };
  const onReach = (entry: string, online: boolean) =>
    setAnswers((a) => (a[entry] === online ? a : { ...a, [entry]: online }));

  const nodes: NetNode[] = [
    ...shown.map(
      (p): NetNode => ({
        key: entryOf(p),
        deployment: p.deployment,
        name: p.displayName ?? p.name,
        sub: routeOf(p),
        dim: answers[entryOf(p)] === false,
        relay: memberOf(p)?.direct === false,
      }),
    ),
    ...away.map(
      (m): NetNode => ({
        key: `member:${m.id}`,
        deployment: m.deployment,
        name: m.name || m.id,
        sub: t('instances.notReachable'),
        dim: true,
      }),
    ),
    ...apps.map(
      (a): NetNode => ({
        key: `app:${a.id}`,
        deployment: a.deployment,
        name: a.name || a.id,
        sub: a.deployment === 'extension' ? t('instances.kind.extension') : t('instances.kind.mobile'),
        dim: !a.connected && !pairedBetweenCalls(a),
        // A phone and an extension reach the group through the relay alone.
        relay: true,
      }),
    ),
  ];

  // Every card of the grid owns the next place in the palette, the net first.
  const selfHue = firstHue + (nodes.length > 0 ? 1 : 0);

  return (
    <div className="flex flex-col gap-10">
      <PageHeader title={t('instances.title')} />

      {/* Said once after the update, until the owner puts it away. */}
      {(group?.droppedInstances ?? []).length > 0 && (
        <Card hue={firstHue} className="flex flex-wrap items-center gap-3">
          <p role="status" className="min-w-0 flex-1 text-sm text-stone-text">
            {t('instances.droppedNote', { names: (group?.droppedInstances ?? []).join(', ') })}
          </p>
          <Button
            kind="secondary"
            icon={<IconConfirm />}
            onClick={() =>
              void putAwayDroppedInstances()
                .then(load)
                .catch(() => {})
            }
          >
            {t('instances.droppedOk')}
          </Button>
        </Card>
      )}

      {/* Switched off, the page still says what is off. Its switch is in
          Settings, under Instances. */}
      {off && <EmptyState art="computer" title={t('instances.moduleOff')} />}

      <div {...net.scope} className="flex flex-col gap-5">
        {nodes.length > 0 && (
          <Card hue={firstHue} padding="none" data-new="net-handover" className="px-5 py-4 max-sm:p-3">
            <GroupNet
              self={{
                name: ownName || t('instances.thisInstance'),
                sub: ownName ? t('instances.thisInstance') : '',
                deployment: ownKind,
              }}
              nodes={nodes}
              parcels={parcels}
              onDelivered={(id) => setParcels((on) => on.filter((parcel) => parcel.id !== id))}
              hot={net.hot}
              onPick={net.pick}
              alt={t('pairing.netAlt')}
            />
          </Card>
        )}
        <div data-new="card-size">
          <InstanceGroup title={t('instances.title')} hueIndex={selfHue}>
            {/* Open on this instance stays here on the local download list. */}
            <InstanceCard
              entry={SELF_KEY}
              hot={net.hot === SELF_KEY}
              hue={selfHue}
              name={ownName || t('instances.thisInstance')}
              deployment={ownKind}
              base="/api"
              // Without a configured name the title already says "this instance".
              isSelf={ownName !== ''}
              local
              onOpen={() => navigate('/downloads')}
            />
            {shown.map((p, i) => {
              // Open shows a member that answers in a window here. One that does
              // not opens where it said its interface is, and without that its
              // downloads here.
              const address = webAddress(p.address ?? '');
              const entry = entryOf(p);
              const name = p.displayName ?? p.name;
              return (
                <InstanceCard
                  key={p.name}
                  entry={entry}
                  hot={net.hot === entry}
                  hue={selfHue + 1 + i}
                  name={name}
                  deployment={p.deployment}
                  route={routeOf(p)}
                  base={`/api/instances/${encodeURIComponent(p.name)}`}
                  // A window never opens inside another, nor does it reach the
                  // downloads of a third instance.
                  remote={p.relayId && !inRemoteWindow() ? p.relayId : undefined}
                  onOpen={
                    address
                      ? () => openExternal(address)
                      : inRemoteWindow()
                        ? undefined
                        : () => navigate(`/downloads?instance=${encodeURIComponent(p.name)}`)
                  }
                  onReach={(online) => onReach(entry, online)}
                  removal={{ kind: 'member', id: p.name, name }}
                  onRemoved={load}
                />
              );
            })}
            {away.map((m, i) => (
              <AwayCard
                key={m.id}
                entry={`member:${m.id}`}
                hot={net.hot === `member:${m.id}`}
                hue={selfHue + 1 + shown.length + i}
                name={m.name || m.id}
                deployment={m.deployment}
                lastSeen={m.lastSeen}
                removal={{ kind: 'member', id: m.id, name: m.name || m.id }}
                onRemoved={load}
              />
            ))}
            {apps.map((a, i) => (
              <AppCard
                key={a.id}
                entry={`app:${a.id}`}
                hot={net.hot === `app:${a.id}`}
                hue={selfHue + 1 + shown.length + away.length + i}
                name={a.name || a.id}
                deployment={a.deployment}
                connected={a.connected}
                approved={a.approved}
                lastSeen={a.lastSeen}
                system={a.system}
                version={a.version}
                removal={{ kind: 'app', id: a.id, name: a.name || a.id }}
                onRemoved={load}
              />
            ))}
          </InstanceGroup>
        </div>
        {(group?.behind ?? []).length > 0 && (
          <Card hue={selfHue + 1 + shown.length + away.length + apps.length}>
            <BehindList devices={group?.behind ?? []} onRemoved={load} />
          </Card>
        )}
      </div>
      <PageActions>
        <PageAction primary icon={<IconLink />} label={t('pairing.title')} onClick={() => navigate('/settings/pairing')} />
      </PageActions>

    </div>
  );
}
