import { useEffect, useState } from 'react';
import { clearSkipped, connectWS, fetchSkipped, type SkippedLink } from '../lib/api';
import { fmtDate } from '../lib/format';
import { useT } from '../lib/i18n';
import { usePhoneLayout } from '../lib/phoneLayout';
import { useToast } from '../lib/toast';
import { skippedReason } from '../lib/skippedReason';
import { Button } from './ui';
import { Notice, NoticeRow } from './Notice';
import { IconEmpty } from '../lib/icons';

// `at` has nanosecond precision, so the pair is unique in practice.
const keyOf = (s: SkippedLink) => `${s.at}|${s.url}`;

/**
 * SkippedLinks lists links that were refused with a reason, such as a pasted
 * duplicate folded into one already staged, so they do not simply vanish. It
 * is a card rather than a toast because it has controls and must not time out.
 * It floats on a wide window and stands in the page on a phone, where it would
 * cover the list.
 */
export function SkippedLinks() {
  const { t } = useT();
  const { toast } = useToast();
  const phone = usePhoneLayout();
  const [items, setItems] = useState<SkippedLink[]>([]);
  const [dismissed, setDismissed] = useState(false);

  useEffect(() => {
    let alive = true;

    // A socket of its own, since a skip that shows only after a reload is too late.
    const close = connectWS(
      (type, data) => {
        if (type !== 'skipped') return;
        setItems((prev) => [...prev, data as SkippedLink]);
        // Dismissing means "read", not "never again".
        setDismissed(false);
      },
      ['skipped'],
    );

    fetchSkipped()
      .then((history) => {
        if (!alive) return;
        setItems((live) => {
          // The socket opens before the snapshot, so an entry can arrive twice.
          const seen = new Set(history.map(keyOf));
          return [...history, ...live.filter((s) => !seen.has(keyOf(s)))];
        });
      })
      .catch(() => {
        // Not worth an error card; live events still fill the list.
      });

    return () => {
      alive = false;
      close();
    };
  }, []);

  async function onClear() {
    // Not optimistic: entries the server kept would reappear on reload.
    const done = await clearSkipped()
      .then((r) => r.ok)
      .catch(() => false);
    if (!done) {
      toast(t('skipped.clearFailed'), 'fail');
      return;
    }
    setItems([]);
  }

  if (!items.length || dismissed) return null;

  const newest = [...items].reverse();

  return (
    // Floating, it stands bottom right with the other notices, above the toast
    // stack at bottom-5. In the page, pt-3 leaves its title badge clear of the
    // card above.
    <div className={phone ? 'pt-3' : 'kl-over-actions fixed bottom-[calc(5rem+var(--page-actions-space))] end-5 z-40 w-[min(92vw,34rem)]'}>
      <Notice
        id="skipped"
        className={phone ? '' : 'glim-toast'}
        title={t('skipped.summary', { n: items.length })}
        info={t('skipped.info')}
        onClose={() => setDismissed(true)}
        actions={
          <>
            <Button kind="secondary" icon={<IconEmpty />} onClick={onClear}>
              {t('skipped.clear')}
            </Button>
          </>
        }
      >
        {newest.map((s, i) => (
          <NoticeRow key={`${keyOf(s)}|${i}`} reason={skippedReason(t, s)} name={s.url} at={fmtDate(s.at)} />
        ))}
      </Notice>
    </div>
  );
}
