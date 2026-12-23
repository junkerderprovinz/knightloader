import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { AutoBackupSettings } from '@glimstone/core';
import { componentText } from '@glimstone/core/componentTexts';
import { AutoBackupCard } from '@glimstone/react/AutoBackupCard';
import { Card } from '@glimstone/react/Card';
import { autoBackupHref, fetchAutoBackups, type AutoBackupState, type Settings } from '../../../lib/api';
import { useT } from '../../../lib/i18n';
import { fmtBytes, fmtDate } from '../../../lib/format';
import { passwordPath } from '../../../lib/passwordPath';
import { useResource } from '../../../lib/useResource';
import { FolderPicker } from '../../../components/FolderPicker';
import { ErrorCard, LoadingCard } from '../../../components/ui';
import { useDraft, useFieldError } from '../context';
import { BackupButtons } from './BackupButtons';

/**
 * AutoBackupsCard schedules the same archive Download backup makes, drawn by
 * GlimStone's automatic backups card, with Download backup and Upload backup
 * at its end. The schedule and whether the stored passwords go along belong
 * to the shared draft; the files, the last run and whether the password locks
 * the copies are read from the server. A restore that restarts the server
 * reports through `onShutdown`.
 */
export function AutoBackupsCard({ hue, onShutdown }: { hue: number; onShutdown: () => void }) {
  const { t, lang, locale } = useT();
  const { cfg, patch, dirty } = useDraft();
  const folderError = useFieldError('backupDir');
  const { data, failed, loading, reload, setData } = useResource<AutoBackupState>(fetchAutoBackups);
  const [picking, setPicking] = useState<((path: string | null) => void) | null>(null);

  // A save can switch the schedule on or move its folder, so the state is re-read then.
  const wasDirty = useRef(dirty);
  useEffect(() => {
    if (wasDirty.current && !dirty) reload();
    wasDirty.current = dirty;
  }, [dirty, reload]);

  // Polled while a run is going or due, so the new file shows without a reload.
  const due = !!data && (data.running || (data.nextRunAt !== null && Date.parse(data.nextRunAt) <= Date.now()));
  useEffect(() => {
    if (!due) return;
    const id = window.setInterval(() => {
      void fetchAutoBackups().then(setData, () => undefined);
    }, 15000);
    return () => window.clearInterval(id);
  }, [due, setData]);

  const credentialsLabel = t('settings.backupCard.credentials');
  const hint = t('settings.autoBackup.titleHint', {
    download: t('settings.system.backupButton'),
    upload: t('settings.system.restoreButton'),
    credentials: credentialsLabel,
  });

  if (loading) return <LoadingCard label={t('common.loading')} />;
  if (failed || !data) {
    // The buttons do not need the schedule, so they stay when it cannot be read.
    return (
      <Card title={t('settings.autoBackup.title')} hint={hint} hueIndex={hue}>
        <div className="flex flex-col gap-4">
          <ErrorCard nested message={t('settings.autoBackup.loadFailed')} retry={reload} retryLabel={t('common.retry')} />
          <BackupButtons onShutdown={onShutdown} />
        </div>
      </Card>
    );
  }

  const value: AutoBackupSettings = {
    on: cfg.backupAuto ?? false,
    everyDays: cfg.backupIntervalDays ?? 1,
    at: cfg.backupAt ?? '03:00',
    keep: cfg.backupKeep ?? 7,
    folder: cfg.backupDir ?? '',
  };
  function change(next: AutoBackupSettings) {
    const changed: Partial<Settings> = {};
    if (next.on !== value.on) changed.backupAuto = next.on;
    if (next.everyDays !== value.everyDays) changed.backupIntervalDays = next.everyDays;
    if (next.at !== value.at) changed.backupAt = next.at;
    if (next.keep !== value.keep) changed.backupKeep = next.keep;
    if (next.folder !== value.folder) changed.backupDir = next.folder;
    patch(changed);
  }

  const credentials = cfg.backupCredentials ?? true;
  const withoutPassword = t('settings.backupCard.openHint', { path: passwordPath(t) });
  // The card's words are this app's, and GlimStone's where it has none. A
  // sentence GlimStone fills in itself keeps its placeholders.
  const text = {
    ...componentText(lang).autoBackupCard,
    title: t('settings.autoBackup.title'),
    hint,
    running: t('settings.backupCard.on'),
    stopped: t('settings.backupCard.off'),
    last: t('settings.backupCard.last', { when: '{when}' }),
    none: t('settings.backupCard.none'),
    nextToday: t('settings.backupCard.today', { at: '{at}' }),
    nextTomorrow: t('settings.backupCard.tomorrow', { at: '{at}' }),
    nextOn: t('settings.backupCard.later', { day: '{day}', at: '{at}' }),
    kept: t('settings.backupCard.kept', { n: '{count}', of: '{keep}' }),
    everyDays: t('settings.autoBackup.interval'),
    everyDaysHint: t('settings.autoBackup.intervalHint'),
    atShort: t('settings.backupCard.at'),
    atHint: t('settings.backupCard.atHint'),
    keep: t('settings.autoBackup.keep'),
    keepShort: t('settings.backupCard.keep'),
    keepHint: t('settings.autoBackup.keepHint'),
    folder: t('settings.autoBackup.where'),
    folderShort: t('settings.backupCard.folder'),
    folderHint: t('settings.autoBackup.whereHint'),
    sealed: t('settings.backupCard.sealed'),
    sealedHint: credentials ? t('settings.backupCard.carried') : t('settings.backupCard.leftOut'),
    unlocked: t('settings.backupCard.open'),
    unlockedHint: withoutPassword,
    credentials: credentialsLabel,
    credentialsShort: credentialsLabel,
    credentialsUnlocked: withoutPassword,
  };

  // The folder field is gone while the switch is off, so its refusal moves up with the others.
  const failures = [value.on ? undefined : folderError, lastFailure(data, t)].filter((line): line is string => !!line);
  const newest = data.files[0];

  return (
    <div data-new="auto-backups">
      <AutoBackupCard
        value={value}
        onChange={change}
        sealed={data.locked}
        credentials={credentials}
        onCredentials={(on) => patch({ backupCredentials: on })}
        latest={newest ? new Date(newest.createdAt) : null}
        stored={data.files.length}
        text={text}
        app="KnightLoader"
        lang={locale || lang}
        pickFolder={() => new Promise<string | null>((resolve) => setPicking(() => resolve))}
        folderPlaceholder={data.defaultDir}
        folderError={value.on ? folderError : undefined}
        failures={failures}
        hueIndex={hue}
      >
        {/* One item, so the slot's row does not squeeze the file list beside the buttons. */}
        <div className="flex w-full flex-col gap-3">
          {value.on && data.running && <p className="text-meta text-stone-textMuted">{t('settings.autoBackup.running')}</p>}
          {/* Kept while the switch is off, so the backups already written can still be fetched. */}
          {data.files.length > 0 && (
            <ul className="flex flex-col gap-2">
              {data.files.map((f) => (
                <li key={f.name} className="flex flex-wrap items-center gap-3 text-sm">
                  <span className="min-w-0 break-all text-stone-textSub" dir="ltr">
                    {f.name}
                  </span>
                  <span className="glim-num text-stone-text">{fmtBytes(f.bytes)}</span>
                  <span className="flex-1" />
                  {/* An anchor for its download attribute, drawn as a badge. */}
                  <a
                    href={autoBackupHref(f.name)}
                    download
                    aria-label={t('settings.backupCard.fetch', { when: fmtDate(f.createdAt), size: fmtBytes(f.bytes) })}
                    className="inline-flex h-[var(--btn-h)] shrink-0 items-center rounded-[var(--radius-pill)] bg-stone-surface2
                      px-2.5 text-xs font-medium text-stone-textSub transition-colors hover:bg-hover hover:text-stone-text"
                  >
                    {t('settings.diagnostics.fileDownload')}
                  </a>
                </li>
              ))}
            </ul>
          )}
          <BackupButtons onShutdown={onShutdown} />
        </div>
      </AutoBackupCard>
      {picking &&
        createPortal(
          <FolderPicker
            value={value.folder || data.defaultDir}
            title={t('settings.autoBackup.where')}
            missingHint={t('settings.autoBackup.missing')}
            onClose={() => {
              picking(null);
              setPicking(null);
            }}
            onPick={(path) => {
              picking(path);
              setPicking(null);
            }}
          />,
          document.body,
        )}
    </div>
  );
}

/** Why the last run wrote nothing, or nothing when it wrote its file. */
function lastFailure(state: AutoBackupState, t: ReturnType<typeof useT>['t']): string | undefined {
  const last = state.last;
  if (state.running || !last) return undefined;
  if (last.secretsLeftOut) return t('settings.autoBackup.secretsLeftOut', { when: fmtDate(last.at), error: last.secretsLeftOut });
  if (last.error) return t('settings.autoBackup.failed', { when: fmtDate(last.at), error: last.error });
  if (last.skipped) {
    return t('settings.autoBackup.lowSpace', {
      free: fmtBytes(last.freeBytes ?? 0),
      floor: fmtBytes(last.floorBytes ?? 0),
    });
  }
  return undefined;
}
