import { useEffect, useState } from 'react';
import { BusyRing } from '@glimstone/react';
import { ApiError, openInstanceWindow } from '../lib/api';
import { useT } from '../lib/i18n';
import { darkShowing, storedOled } from '../lib/theme';
import { lookFragment } from '../lib/windowLook';
import { Modal } from './ui';

/** What a window's page may do. Without allow-same-origin it reaches nothing
 *  of this interface: not its session, its other windows or this page. */
const REMOTE_SANDBOX = 'allow-scripts allow-forms allow-downloads allow-popups';

/**
 * RemoteWindow shows another instance's whole interface, as if the browser
 * stood in front of it, in a window as large as the page. The instance is
 * asked once first, so one that cannot be opened says why in the window
 * rather than in a frame.
 */
export function RemoteWindow({ memberId, name, onClose }: { memberId: string; name: string; onClose: () => void }) {
  const { t, lang, region } = useT();
  // Read once, since a new address would load the page again.
  const [look] = useState(() => lookFragment({ dark: darkShowing(), oled: storedOled(), lang, region }));
  const [state, setState] = useState<{ src?: string; failure?: unknown }>({});
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let live = true;
    openInstanceWindow(memberId).then(
      (src) => live && setState({ src }),
      (failure: unknown) => live && setState({ failure }),
    );
    return () => {
      live = false;
    };
  }, [memberId]);

  return (
    <Modal title={t('instances.remoteTitle', { name })} framed closeOnBackdrop={false} onClose={onClose}>
      {state.failure !== undefined && (
        <p role="alert" className="text-sm text-stone-textSub">
          {openFailure(state.failure, t)}
        </p>
      )}
      {state.failure === undefined && (
        <div className="relative flex min-h-0 flex-1">
          {state.src && (
            <iframe
              title={name}
              src={state.src + look}
              sandbox={REMOTE_SANDBOX}
              referrerPolicy="no-referrer"
              onLoad={() => setLoaded(true)}
              className={`min-h-0 w-full flex-1 rounded-[var(--radius-control)] border-0 ${loaded ? '' : 'invisible'}`}
            />
          )}
          {!loaded && (
            <div className="absolute inset-0 grid place-items-center">
              <BusyRing size="large" label={t('common.loading')} />
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

function openFailure(failure: unknown, t: ReturnType<typeof useT>['t']): string {
  if (failure instanceof ApiError && failure.code === 'instanceTooOld') return t('instances.remoteTooOld');
  if (failure instanceof ApiError && failure.code === 'instanceNeedsSignin') return t('instances.remoteNeedsSignin');
  return t('instances.remoteFailed', { reason: failure instanceof Error ? failure.message : String(failure) });
}
