import { Fragment, useEffect, useState } from 'react';
import { ConnectionList, switchAction } from '../../../components/AccountConnection';
import { ConnectionRow } from '../../../components/ConnectionRow';
import {
  Button,
  Card,
  CardFoot,
  EmptyState,
  IconBadge,
  InfoBubble,
  SectionTitle,
  ToggleRow,
} from '../../../components/ui';
import {
  connectVpn,
  disconnectVpn,
  fetchVpn,
  forgetVpn,
  setVpnRoutes,
  type VpnProvider,
  type VpnRoutes,
  type VpnState,
} from '../../../lib/api';
import { catalogEntry } from '../../../lib/catalogs/catalog';
import { VPN_PROVIDERS } from '../../../lib/catalogs/vpnProviders';
import { copyToClipboard } from '../../../lib/clipboard';
import { IconShieldOn } from '../../../lib/glyphs';
import { useT, type TranslationKey } from '../../../lib/i18n';
import { IconAdd, IconCopy } from '../../../lib/icons';
import { useToast } from '../../../lib/toast';
import { refusalText } from '../tx';
import { VpnStateBadge, failureOf } from './VpnMark';
import { VpnConfigs } from './VpnConfigs';
import { VpnPicker } from './VpnPicker';

// A connect settles within seconds, and a tunnel that drops shows within the
// slower beat.
const POLL_CONNECTING_MS = 1000;
const POLL_MS = 5000;

const ROUTES: { key: keyof VpnRoutes; label: TranslationKey; hint?: TranslationKey }[] = [
  { key: 'torrents', label: 'settings.vpn.route.torrents', hint: 'settings.vpn.route.torrentsHint' },
  { key: 'hosters', label: 'settings.vpn.route.hosters' },
  { key: 'ytdlp', label: 'settings.vpn.route.ytdlp' },
  { key: 'debrid', label: 'settings.vpn.route.debrid', hint: 'settings.vpn.route.debridHint' },
  { key: 'usenet', label: 'settings.vpn.route.usenet', hint: 'settings.vpn.route.usenetHint' },
];

/**
 * VpnCard holds the VPN providers that are set up, as the account cards hold
 * accounts: empty until one is added through Add, then a row each, with the
 * files of a provider that keeps several under it. Once one is set up, a second
 * card below holds the switches for which downloads go
 * through the one in use.
 */
export function VpnCard({ hue, routesHue }: { hue: number; routesHue: number }) {
  const { t } = useT();
  const { toast } = useToast();
  const [vpn, setVpn] = useState<VpnState | null>(null);
  const [retry, setRetry] = useState(0);
  const [picking, setPicking] = useState<{ editing?: string } | null>(null);

  const connecting = vpn?.providers.some((p) => p.state === 'connecting') ?? false;
  useEffect(() => {
    let live = true;
    const load = async () => {
      try {
        const next = await fetchVpn();
        if (live) setVpn(next);
      } catch {
        // The next beat tries again; the card keeps what it showed.
      }
    };
    void load();
    const timer = window.setInterval(() => void load(), connecting ? POLL_CONNECTING_MS : POLL_MS);
    return () => {
      live = false;
      window.clearInterval(timer);
    };
  }, [connecting, retry]);

  async function act(call: () => Promise<VpnState>) {
    try {
      setVpn(await call());
    } catch (e) {
      toast(refusalText(t, e), 'fail');
      setRetry((n) => n + 1);
    }
  }

  const setUp = vpn?.providers.filter((p) => p.configured || p.id === vpn.active) ?? [];

  return (
    <>
      <Card hue={hue} data-new="vpn" className="flex flex-col gap-4">
        <SectionTitle hint={t('settings.vpn.cardHint')}>
          {t('settings.vpn.title')}
        </SectionTitle>

        {setUp.length === 0 ? (
          <EmptyState art="vpn" nested title={t('settings.vpn.empty')} />
        ) : (
          <ConnectionList label={t('settings.vpn.title')}>
            {setUp.map((p, i) => (
              <Fragment key={p.id}>
                <VpnRow
                  provider={p}
                  active={p.id === vpn?.active}
                  hue={i}
                  onUse={(on) => void act(() => (on ? connectVpn(p.id, {}) : disconnectVpn()))}
                  onEdit={() => setPicking({ editing: p.id })}
                  onRemove={() => void act(() => forgetVpn(p.id))}
                />
                {p.configs?.length ? (
                  <VpnConfigs provider={p} inUse={p.id === vpn?.active} hue={hue} act={act} onState={setVpn} />
                ) : null}
              </Fragment>
            ))}
          </ConnectionList>
        )}

        <CardFoot>
          <Button kind="secondary" icon={<IconAdd width={16} height={16} />} onClick={() => setPicking({})} disabled={!vpn}>
            {t('settings.vpn.add')}
          </Button>
        </CardFoot>

        {picking && vpn && (
          <VpnPicker
            vpn={vpn}
            editing={picking.editing}
            hue={hue}
            onClose={() => setPicking(null)}
            onState={setVpn}
          />
        )}

      </Card>

      {vpn && setUp.length > 0 && (
        <Card hue={routesHue} data-new="vpn-routes" className="flex flex-col gap-3">
          <SectionTitle hint={t('settings.vpn.routesHint')}>{t('settings.vpn.routesTitle')}</SectionTitle>
          {ROUTES.map((r) => (
            <ToggleRow
              key={r.key}
              label={t(r.label)}
              hint={r.hint ? t(r.hint) : undefined}
              checked={vpn.routes[r.key]}
              onChange={(on) => void act(() => setVpnRoutes({ ...vpn.routes, [r.key]: on }))}
            />
          ))}
        </Card>
      )}
    </>
  );
}

/** VpnRow is a provider set up, as a connected account stands; its button puts the VPN on it or takes it off. */
function VpnRow({
  provider: p,
  active,
  hue,
  onUse,
  onEdit,
  onRemove,
}: {
  provider: VpnProvider;
  active: boolean;
  hue: number;
  onUse: (on: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const up = p.state === 'connected';
  const failure = p.state === 'failed' ? failureOf(t, p) : '';
  const config = p.configs?.find((c) => c.id === p.configInUse)?.name;
  const exit = up && p.exitIp ? `${t('settings.vpn.col.exitIp')} ${p.exitIp}` : '';
  return (
    <ConnectionRow
      name={p.name}
      mark={catalogEntry(VPN_PROVIDERS, p.id)?.mark ?? <IconShieldOn />}
      badges={<VpnStateBadge provider={p} t={t} />}
      status={[config, exit].filter(Boolean).join(' · ') || undefined}
      text={{ test: '', edit: t('siteLogins.edit'), remove: t('accounts.remove') }}
      actions={[switchAction(t, active, onUse)]}
      onEdit={onEdit}
      onRemove={onRemove}
    >
      {failure && (
        <p role="status" className="glim-connection-status">
          {failure}
        </p>
      )}
      {up && p.forwardedPort ? (
        <div data-new="vpn-ports" className="glim-connection-status flex flex-wrap items-center gap-x-2">
          <span className="inline-flex items-center">
            {t('settings.vpn.col.port')}
            <InfoBubble tip={t('settings.vpn.col.portHint')} label={t('settings.vpn.col.port')} />
          </span>
          {p.portManual ? (
            <span className="inline-flex items-center">
              {t('settings.vpn.portToForward', { port: p.forwardedPort })}
              <InfoBubble
                tip={t('settings.vpn.portToForwardHint', { name: p.name })}
                label={t('settings.vpn.portToForward', { port: p.forwardedPort })}
              />
            </span>
          ) : (
            <ReachedAt provider={p} hue={hue} />
          )}
        </div>
      ) : null}
    </ConnectionRow>
  );
}

/**
 * ReachedAt is where peers reach the forwarded port: the address the gateway
 * takes it on where NAT-PMP says one, which need not be the exit address, and
 * the exit address otherwise.
 */
function ReachedAt({ provider: p, hue }: { provider: VpnProvider; hue: number }) {
  const { t } = useT();
  const [copies, setCopies] = useState(0);
  const [copied, setCopied] = useState(false);
  const host = p.forwardedAddress || p.exitIp;
  const where = host ? `${host}:${p.forwardedPort}` : String(p.forwardedPort);
  const word = copied ? t('common.copied') : t('common.copy');
  return (
    <span className="inline-flex items-center gap-2">
      {where}
      <IconBadge
        hue={hue}
        icon={<IconCopy width={14} height={14} />}
        title={word}
        aria-label={word}
        confirm={copies}
        onClick={async () => {
          if (await copyToClipboard(where)) {
            setCopied(true);
            setCopies((n) => n + 1);
            setTimeout(() => setCopied(false), 1800);
          }
        }}
      />
    </span>
  );
}
