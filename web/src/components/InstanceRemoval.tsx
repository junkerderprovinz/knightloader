// Taking something out of the group asks with a second press on the same
// button wherever it stands: on the Pairing page's member list and on an
// instance's card.
import { useState } from 'react';
import { refuseDevice, removeApp, removeMember } from '../lib/api';
import { useT } from '../lib/i18n';
import { IconReject, IconTrash } from '../lib/icons';
import { usePhoneLayout } from '../lib/phoneLayout';
import { useToast } from '../lib/toast';
import { ConfirmButton } from './ui';

/** What a removal takes out: a phone or extension of the group, an instance
 *  of the group, or a device that waits for approval and is about to be
 *  refused. */
export type Removal = { kind: 'app' | 'member' | 'refuse'; id: string; name: string };

export function RemovalButton({
  removal,
  disabled,
  inRow = false,
  onRemoved,
}: {
  removal: Removal;
  disabled?: boolean;
  /** Stands at the end of a row, where a phone shows its glyph alone. */
  inRow?: boolean;
  /** Called once the server has taken it out, to load the lists again. */
  onRemoved: () => void;
}) {
  const { t } = useT();
  const { toast } = useToast();
  const phone = usePhoneLayout();
  const [busy, setBusy] = useState(false);
  const [shake, setShake] = useState(0);

  async function remove() {
    setBusy(true);
    try {
      if (removal.kind === 'app') {
        await removeApp(removal.id);
      } else if (removal.kind === 'refuse') {
        await refuseDevice(removal.id);
      } else {
        await removeMember(removal.id);
      }
      onRemoved();
    } catch (e) {
      toast(e instanceof Error && e.message ? e.message : t('pairing.actionError'), 'fail');
      setShake((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  const refuse = removal.kind === 'refuse';
  return (
    <ConfirmButton
      verb="remove"
      question={refuse ? t('pairing.refuseAsk') : undefined}
      label={refuse ? t('pairing.refuse') : t('instances.remove')}
      icon={refuse ? <IconReject /> : <IconTrash />}
      disabled={busy || disabled}
      compact={inRow && phone}
      shake={shake}
      onConfirm={() => void remove()}
    />
  );
}
