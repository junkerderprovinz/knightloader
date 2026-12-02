import { useEffect, useState } from 'react';
import { fetchConnect, type GroupApp } from '../lib/api';
import { fmtDate } from '../lib/format';
import { useT } from '../lib/i18n';
import { useUIState } from '../lib/uistate';
import { Notice } from './Notice';

// How often the paired phones are read again: a phone updated meanwhile drops
// off the notice without a reload.
const POLL_MS = 60_000;

const CLOSED_FIELD = 'notice.appUpdateClosed';
const NONE: string[] = [];

// The case a phone stands for, so closing the notice puts away only what it
// showed, and the same phone on another version brings it back.
const caseOf = (app: GroupApp) => `${app.id}@${app.version ?? ''}`;

/**
 * AppUpdateNotice names every paired phone app older than this server needs,
 * with the version to update to. An old app misses captchas the server asks
 * for, such as a Turnstile, without anything saying why.
 */
export function AppUpdateNotice() {
  const { t } = useT();
  const [apps, setApps] = useState<GroupApp[]>([]);
  const [closed, setClosed] = useUIState<string[]>(CLOSED_FIELD, NONE);

  useEffect(() => {
    let live = true;
    const read = () =>
      fetchConnect().then(
        (info) => live && setApps(info.apps ?? []),
        () => {},
      );
    read();
    const timer = setInterval(read, POLL_MS);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, []);

  const old = apps.filter((a) => a.deployment === 'mobile' && a.update && !closed.includes(caseOf(a)));
  if (old.length === 0) return null;
  return (
    <Notice
      id="appUpdate"
      title={t('notice.appUpdate.title')}
      info={t('notice.appUpdate.info')}
      onClose={() => setClosed([...closed, ...old.map(caseOf)])}
    >
      {old.map((a) => (
        // The phone comes first, as the row's title: the sentence is the same
        // for every row, so the name is what tells them apart.
        <div
          key={a.id}
          data-app-row
          className="glim-row col-span-full grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5
            rounded-[var(--radius-control)] py-1 text-xs sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)_auto]"
        >
          <span className="truncate font-medium text-stone-text">{a.name}</span>
          <span className="break-words text-stone-textSub max-sm:order-last max-sm:col-span-2">
            {a.version
              ? t('notice.appUpdate.row', { version: a.version, update: a.update ?? '' })
              : t('notice.appUpdate.rowOld', { update: a.update ?? '' })}
          </span>
          <span className="glim-num truncate text-stone-textMuted">
            {a.lastSeen > 0 ? fmtDate(new Date(a.lastSeen * 1000).toISOString()) : ''}
          </span>
        </div>
      ))}
    </Notice>
  );
}
