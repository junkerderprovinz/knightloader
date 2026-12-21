import { ApiError, type Task } from './api';
import type { TranslationKey } from './i18n';
import type { ToastTone } from './toast';

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

/**
 * isEditableTarget reports whether an event's target handles its own text: an
 * input, a textarea, a select, or anything contentEditable. The global paste
 * and drop listeners check it, or a password pasted into a field would become
 * a download.
 */
export function isEditableTarget(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  return !!el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName ?? ''));
}

/** message turns a caught value into the text a toast can show. */
export function message(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

// The upload refusals the server sends with a code.
const CONTAINER_REFUSALS: Partial<Record<string, TranslationKey>> = {
  containerUnreadable: 'container.unreadable',
  noUsenet: 'container.noUsenet',
};

/**
 * containerRefusal is why an upload was not taken: in this interface's words
 * where the server sent a code, in the server's sentence otherwise.
 */
export function containerRefusal(t: (key: TranslationKey) => string, e: unknown): string {
  const key = e instanceof ApiError && e.code ? CONTAINER_REFUSALS[e.code] : undefined;
  return key ? t(key) : message(e);
}

/**
 * stagedReport says what became of a batch of links sent to the collector:
 * how many were staged, how many the link filter or the download history held
 * back and how many were known already. `submittedCount` is how many distinct
 * links went out, where the caller counted them, and `opening` how many of
 * them were Filecrypt or Keeplinks pages the server opens in the background.
 */
export function stagedReport(
  t: Translate,
  created: Task[],
  submittedCount = created.length,
  opening = 0,
): { text: string; tone: ToastTone } {
  if (!created.length) {
    return opening
      ? { text: t('collector.opening', { n: opening }), tone: 'info' }
      : { text: t('collector.toastNone'), tone: 'fail' };
  }
  // A held link comes back in `created` but was not staged.
  const held = created.filter((x) => x.skipped).length;
  const staged = created.length - held;
  if (held) {
    return staged
      ? { text: t('collector.filtered.toastHeldBack', { n: staged, held }), tone: 'ok' }
      : { text: t('collector.filtered.toastAllHeldBack', { held }), tone: 'info' };
  }
  const skipped = Math.max(0, submittedCount - created.length - opening);
  return {
    text: skipped ? t('collector.toastSkipped', { n: staged, skipped }) : t('collector.toastStaged', { n: staged }),
    tone: 'ok',
  };
}
