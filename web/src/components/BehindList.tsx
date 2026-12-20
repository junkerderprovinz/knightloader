// BehindList names the devices that did not follow the pairing into the
// fortress before the group on the old phrase closed, each with what it is and
// the button that takes it out. The owner knows them by name, so no address
// shows.
import { SubCard } from '../pages/settings/controls';
import type { BehindDevice } from '../lib/api';
import { useT } from '../lib/i18n';
import { InstanceRow } from './InstanceRow';
import { RemovalButton } from './InstanceRemoval';

export function BehindList({ devices, onRemoved }: { devices: BehindDevice[]; onRemoved: () => void }) {
  const { t } = useT();
  if (devices.length === 0) return null;
  return (
    <div data-testid="behind">
      <SubCard label={t('pairing.behindTitle')} hint={t('pairing.behindTip')} className="gap-3">
        {devices.map((d) => {
          const name = d.name || d.id;
          return (
            <InstanceRow
              key={d.id}
              name={name}
              deployment={d.kind === 'instance' ? d.deployment : d.kind}
              buttons={
                <RemovalButton removal={{ kind: d.kind === 'instance' ? 'member' : 'app', id: d.id, name }} inRow onRemoved={onRemoved} />
              }
            />
          );
        })}
      </SubCard>
    </div>
  );
}
