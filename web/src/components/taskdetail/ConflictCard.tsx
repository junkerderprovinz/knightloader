import { useMemo, useState } from 'react';
import { componentText } from '@glimstone/core/componentTexts';
import { ConflictSides, type ConflictSide } from '@glimstone/react/ConflictSides';
import { resolveConflict, type ConflictAnswer, type FileConflict, type Task } from '../../lib/api';
import { useT } from '../../lib/i18n';
import { message } from '../../lib/intake';
import { useToast } from '../../lib/toast';
import { Card } from '../ui';

const ANSWER: Record<ConflictSide | 'both', ConflictAnswer> = { left: 'existing', right: 'new', both: 'both' };

const hostOf = (task: Task): string => {
  if (task.host) return task.host;
  try {
    return new URL(task.url).hostname;
  } catch {
    return '';
  }
};

const folderOf = (path: string): string => path.slice(0, Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1) || path;

const baseName = (path: string): string => path.slice(Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1);

/**
 * ConflictCard is the question a download asks when a file of its name is
 * already in its folder, as GlimStone's conflict sides: the file in the folder
 * on the left and the new download on the right. The incoming file has none of
 * its own date before it is fetched, so the moment its link was added stands
 * for it, and its size is not known until the hoster names it.
 */
export function ConflictCard({ task, conflict: c, base, hue }: { task: Task; conflict: FileConflict; base: string; hue?: number }) {
  const { t, lang } = useT();
  const { toast } = useToast();
  const [busy, setBusy] = useState(false);

  const text = useMemo(
    () => ({
      ...componentText(lang).conflictSides,
      left: t('conflict.existing'),
      right: t('conflict.incoming'),
      newer: t('conflict.newer'),
      size: t('conflict.size'),
      changed: t('conflict.changed'),
      keep: t('conflict.keepThis'),
      keepBoth: t('settings.archives.collision.rename'),
    }),
    [t, lang],
  );

  const decide = async (keep: ConflictSide | 'both') => {
    setBusy(true);
    try {
      await resolveConflict(task.id, ANSWER[keep], base);
    } catch (e) {
      toast(t('list.failed', { error: message(e) }), 'fail');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card hue={hue} className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span
            dir="ltr"
            className="min-w-0 basis-full text-start font-mono text-section font-semibold text-stone-text [overflow-wrap:anywhere] sm:basis-0 sm:flex-1"
          >
            {task.name}
          </span>
          {task.package && (
            <span className="shrink-0 text-subline text-stone-textMuted">{t('conflict.package', { name: task.package })}</span>
          )}
        </div>
        <p className="text-body text-stone-textSub">{t('conflict.why')}</p>
      </div>

      <ConflictSides
        left={{ size: c.size, modified: new Date(c.modified), name: baseName(c.path), place: folderOf(c.path) }}
        right={{ size: task.size > 0 ? task.size : undefined, modified: new Date(task.createdAt), name: task.name, place: hostOf(task) || undefined }}
        onKeep={(keep) => void decide(keep)}
        busy={busy}
        text={text}
        lang={lang}
      />
      {c.bothName && (
        <span className="text-center text-subline text-stone-textMuted [overflow-wrap:anywhere]">
          {t('conflict.bothHint', { name: c.bothName })}
        </span>
      )}
    </Card>
  );
}
