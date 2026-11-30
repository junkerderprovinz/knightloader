import { useEffect } from 'react';
import { restartIntoUpdate } from './api';
import { onUpdateReady } from './desktop';
import { useT } from './i18n';
import { IconRetry } from './icons';
import { useToast } from './toast';

/**
 * The desktop build says so once a newer release waits for the next start,
 * which reaches people who never open Settings, and offers the restart into
 * it the Version card offers.
 */
export function useUpdateReadyToast() {
  const { toast } = useToast();
  const { t } = useT();
  useEffect(
    () =>
      onUpdateReady((version) =>
        toast(t('settings.look.updatesReady', { version }), 'info', undefined, {
          label: t('versionCard.restartNow'),
          icon: <IconRetry />,
          run: () => restartIntoUpdate().catch((e) => toast(String(e).replace(/^(Error|ApiError):\s*/, ''), 'fail')),
        }),
      ),
    [toast, t],
  );
}
