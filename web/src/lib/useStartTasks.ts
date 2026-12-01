import { useCallback } from 'react';
import { useOfflineQuestion } from '../components/OfflineQuestion';
import { startTasks, type StartResult } from './api';
import { useT, type TranslationKey } from './i18n';
import { message } from './intake';
import { useToast, type ToastTone } from './toast';

/**
 * useStartTasks starts collected links and says what the start did, from the
 * route's answer: a schedule holding the queue, a filter holding the links,
 * disabled links, offline links left or thrown away, or nothing matching each
 * get their own sentence, and a call that failed says why. When the instance
 * asks about offline links among them, the question comes first, and a
 * cancelled question starts nothing. It resolves to whether any link left the
 * collector, which one held by a schedule has too.
 */
export function useStartTasks(): (ids: string[], base?: string) => Promise<boolean> {
  const { t } = useT();
  const { toast } = useToast();
  const ask = useOfflineQuestion();
  return useCallback(
    async (ids: string[], base = '/api') => {
      try {
        let r = await startTasks(ids, base, ask ? { offline: 'ask' } : undefined);
        if (ask && r.ask) {
          const answer = await ask(r.ask, r.others ?? 0);
          if (!answer) return false;
          r = await startTasks(ids, base, answer);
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
  const left = r.offlineLeft ?? 0;
  const removed = r.offlineRemoved ?? 0;
  if (r.blocked) return { key: 'collector.toastStartBlocked', tone: 'fail' };
  if (r.started === 0) {
    if (r.skipped > 0) return { key: 'collector.toastStartHeld', vars: { n: r.skipped }, tone: 'fail' };
    if (disabled > 0) return { key: 'collector.toastStartDisabled', vars: { n: disabled }, tone: 'fail' };
    if (removed > 0) return { key: 'collector.toastOfflineRemoved', tone: 'info' };
    if (left > 0) return { key: 'collector.toastOfflineLeft', tone: 'info' };
    return null;
  }
  if (disabled > 0) return { key: 'collector.toastStartedSomeDisabled', vars: { n: r.started, disabled }, tone: 'info' };
  if (removed > 0) return { key: 'collector.toastStartedOfflineRemoved', vars: { n: r.started, offline: removed }, tone: 'info' };
  if (left > 0) return { key: 'collector.toastStartedOfflineLeft', vars: { n: r.started, offline: left }, tone: 'info' };
  return { key: 'collector.toastStarted', vars: { n: r.started }, tone: 'info' };
}
