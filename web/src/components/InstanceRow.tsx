// An instance, phone or extension of the group as a connection row
// (GlimStone's "Pairing instances"): the glyph of where it runs on its tile,
// the way to it beside its name, its kind and anything amiss in the line under
// that, and its buttons at the end.
import type { ReactNode } from 'react';
import { instanceKindOf, relayViaBadges, type RelayRoute } from '@glimstone/core';
import { relayCardText } from '@glimstone/core/relayCardTexts';
import { Badge } from '@glimstone/react/Badge';
import { KindGlyph } from '@glimstone/react/KindGlyph';
import logoUrl from '../assets/logo.svg';
import { useT, type TranslationKey } from '../lib/i18n';
import { timeAgo } from '../lib/versionCards';
import { ConnectionRow } from './ConnectionRow';

const KIND_WORD: Record<string, TranslationKey> = {
  mobile: 'instances.kind.mobile',
  extension: 'instances.kind.extension',
  container: 'instances.kind.container',
  server: 'instances.kind.server',
  desktop: 'instances.kind.desktop',
};

// The rows carry only buttons of their own, never the stock test, edit and remove.
const NO_STOCK = { test: '', edit: '', remove: '' };

/** RouteBadge names the way to a member in the relay card's words and tone. */
export function RouteBadge({ route }: { route: RelayRoute }) {
  const { lang } = useT();
  const [via] = relayViaBadges([route], relayCardText(lang));
  return <Badge tone={via.tone}>{via.word}</Badge>;
}

/** AwayBadge marks one that cannot be reached, which is grey since being closed is no fault. */
export function AwayBadge() {
  const { t } = useT();
  return <Badge>{t('instances.notReachable')}</Badge>;
}

export function InstanceRow({
  name,
  deployment = '',
  badges,
  state,
  lastSeen,
  note,
  buttons,
}: {
  name: string;
  /** What it runs as, in the server's word. Without one the tile keeps the app's logo. */
  deployment?: string;
  badges?: ReactNode;
  /** What is not the normal case. Being in the list already says it is paired. */
  state?: ReactNode;
  /** Unix seconds, for one that is away. */
  lastSeen?: number;
  note?: ReactNode;
  buttons?: ReactNode;
}) {
  const { t, lang } = useT();
  const kind = instanceKindOf(deployment);
  return (
    <ConnectionRow
      name={name}
      mark={kind ? <KindGlyph kind={kind} size={32} /> : <img src={logoUrl} alt="" className="glim-logo" />}
      badges={badges}
      buttons={buttons}
      text={NO_STOCK}
    >
      {(KIND_WORD[deployment] || state) && (
        <div className="glim-connection-badges">
          {KIND_WORD[deployment] && <Badge>{t(KIND_WORD[deployment])}</Badge>}
          {state}
        </div>
      )}
      {note && <p className="glim-connection-status">{note}</p>}
      {!!lastSeen && (
        <p className="glim-connection-status">{t('instances.lastSeen', { time: timeAgo(new Date(lastSeen * 1000), lang) })}</p>
      )}
    </ConnectionRow>
  );
}
