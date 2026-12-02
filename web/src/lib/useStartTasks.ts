import { useCallback } from 'react';
import { useStartQuestion } from '../components/StartQuestion';
import { startTasks, type StartResult } from './api';
import { useT, type TranslationKey } from './i18n';
import { message } from './intake';
import { useToast, type ToastTone } from './toast';

/**
 * useStartTasks starts collected links and says what the start did, from the
 * route's answer: a schedule holding the queue, a filter holding the links,
 * disabled links, links kept or thrown away, or nothing matching each get their
 * own sentence, and a call that failed says why. When the instance asks about
 * offline links or links already in the list among them, the questions come
 * first, and a cancelled question starts nothing. It resolves to whether any
 * link left the collector, which one held by a schedule has too.
 */
export function useStartTasks(): (ids: string[], base?: string) => Promise<boolean> {
  const { t } = useT();
  const { toast } = useToast();
  const ask = useStartQuestion();
  return useCallback(
    async (ids: string[], base = '/api') => {
      try {
        let r = await startTasks(ids, base, ask ? { offline: 'ask', dupes: 'ask' } : undefined);
        if (ask && (r.askOffline || r.askDupes)) {
          const answers = await ask({ offline: r.askOffline ?? 0, dupes: r.askDupes ?? 0, others: r.others ?? 0 });
          if (!answers) return false;
          r = await startTasks(ids, base, answers);
        }
        const said = report(r);
        if (said) toast(t(said.key, said.vars), said.tone);
        return r.started > 0;
      } catch (e) {
        toast(t('list.failed', { error: message(e) }), 'fail');
        return false;
      }
    },
    [ask, t, toast],
  );
}

/** The one sentence a start's answer calls for, or null for a start that did nothing to report. */
function report(r: StartResult): { key: TranslationKey; vars?: Record<string, number>; tone: ToastTone } | null {
  const disabled = r.disabled ?? 0;
  const left = (r.offlineLeft ?? 0) + (r.dupesLeft ?? 0);
  const removed = (r.offlineRemoved ?? 0) + (r.dupesRemoved ?? 0);
  if (r.blocked) return { key: 'collector.toastStartBlocked', tone: 'fail' };
  if (r.started === 0) {
    if (r.skipped > 0) return { key: 'collector.toastStartHeld', vars: { n: r.skipped }, tone: 'fail' };
    if (disabled > 0) return { key: 'collector.toastStartDisabled', vars: { n: disabled }, tone: 'fail' };
    if (removed > 0) return { key: 'collector.toastRemoved', tone: 'info' };
    if (left > 0) return { key: 'collector.toastLeft', tone: 'info' };
    return null;
  }
  if (disabled > 0) return { key: 'collector.toastStartedSomeDisabled', vars: { n: r.started, disabled }, tone: 'info' };
  if (removed > 0) return { key: 'collector.toastStartedRemoved', vars: { n: r.started, removed }, tone: 'info' };
  if (left > 0) return { key: 'collector.toastStartedLeft', vars: { n: r.started, left }, tone: 'info' };
  return { key: 'collector.toastStarted', vars: { n: r.started }, tone: 'info' };
}
