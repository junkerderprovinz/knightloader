// What went wrong with a download or an unpacking and what to do about it, in
// the reader's language, from the code the instance sends beside its own
// sentence (core.ErrorCode in internal/core/errorcode.go). The web interface
// words the same codes in web/src/lib/taskError.ts.
//
// It imports nothing at run time, so check-failures.mjs can load it in node.

import type { TranslationKey } from '../i18n/en';

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

interface Words {
  line: TranslationKey;
  next: TranslationKey;
}

/**
 * Every code the instance sends, one entry each, but for quotaUsed, whose words
 * depend on its params (see quotaWords). A code from a newer instance reads in
 * the instance's own sentence.
 */
const WORDS: Record<string, Words> = {
  gone: { line: 'failure.gone.line', next: 'failure.gone.next' },
  accessDenied: { line: 'failure.accessDenied.line', next: 'failure.accessDenied.next' },
  premiumNeeded: { line: 'failure.premiumNeeded.line', next: 'failure.premiumNeeded.next' },
  limit: { line: 'failure.limit.line', next: 'failure.limit.next' },
  unavailable: { line: 'failure.unavailable.line', next: 'failure.unavailable.next' },
  unreachable: { line: 'failure.unreachable.line', next: 'failure.unreachable.next' },
  timeout: { line: 'failure.timeout.line', next: 'failure.timeout.next' },
  connectionClosed: { line: 'failure.connectionClosed.line', next: 'failure.connectionClosed.next' },
  diskFull: { line: 'failure.diskFull.line', next: 'failure.diskFull.next' },
  noPermission: { line: 'failure.noPermission.line', next: 'failure.noPermission.next' },
  localFile: { line: 'failure.localFile.line', next: 'failure.localFile.next' },
  unsupported: { line: 'failure.unsupported.line', next: 'failure.unsupported.next' },
  hostExcluded: { line: 'failure.hostExcluded.line', next: 'failure.hostExcluded.next' },
  debridRefused: { line: 'failure.debridRefused.line', next: 'failure.debridRefused.next' },
  pinned: { line: 'failure.pinned.line', next: 'failure.pinned.next' },
  fileExists: { line: 'failure.fileExists.line', next: 'failure.fileExists.next' },
  dataFolder: { line: 'failure.dataFolder.line', next: 'failure.dataFolder.next' },
  holdsDataFolder: { line: 'failure.holdsDataFolder.line', next: 'failure.holdsDataFolder.next' },
  debridImport: { line: 'failure.debridImport.line', next: 'failure.debridImport.next' },
  connectionUnusable: { line: 'failure.connectionUnusable.line', next: 'failure.connectionUnusable.next' },
  captcha: { line: 'failure.captcha.line', next: 'failure.captcha.next' },
  captchaPhone: { line: 'failure.captchaPhone.line', next: 'failure.captchaPhone.next' },
  backendRetired: { line: 'failure.backendRetired.line', next: 'failure.backendRetired.next' },
  cancelled: { line: 'failure.cancelled.line', next: 'failure.cancelled.next' },
  botCheck: { line: 'failure.botCheck.line', next: 'failure.botCheck.next' },
  membersOnly: { line: 'failure.membersOnly.line', next: 'failure.membersOnly.next' },
  signInRequired: { line: 'failure.signInRequired.line', next: 'failure.signInRequired.next' },
  geoBlocked: { line: 'failure.geoBlocked.line', next: 'failure.geoBlocked.next' },
  drm: { line: 'failure.drm.line', next: 'failure.drm.next' },
  extractorBroken: { line: 'failure.extractorBroken.line', next: 'failure.extractorBroken.next' },
  unsupportedPlayer: { line: 'failure.unsupportedPlayer.line', next: 'failure.unsupportedPlayer.next' },
  noFFmpeg: { line: 'failure.noFFmpeg.line', next: 'failure.noFFmpeg.next' },
  archiveDamaged: { line: 'failure.archiveDamaged.line', next: 'failure.archiveDamaged.next' },
  archivePassword: { line: 'failure.archivePassword.line', next: 'failure.archivePassword.next' },
  archivePartMissing: { line: 'failure.archivePartMissing.line', next: 'failure.archivePartMissing.next' },
  archiveUnsupported: { line: 'failure.archiveUnsupported.line', next: 'failure.archiveUnsupported.next' },
  archiveFolderExists: { line: 'failure.archiveFolderExists.line', next: 'failure.archiveFolderExists.next' },
};

const GENERAL: Words = { line: 'failure.unknown.line', next: 'failure.unknown.next' };

// What yt-dlp puts before the error itself: its own name, the log level and
// the extractor, as in "yt-dlp: ERROR: [generic] Got HTTP Error 403".
const TOOL_PREFIX = /^(?:yt-dlp: |ERROR: |\[[^\]\s]+\] )+/;

// The reasons whose code has another name, as core.Reason.Code maps them. A
// task stored before codes existed has only its reason.
const REASON_CODE: Record<string, string> = { auth: 'accessDenied', network: 'unreachable' };

// A link the queue rejected, by its reject code, in the words the web gives it.
const REJECTED: Record<string, Words> = {
  filterRule: { line: 'collector.filtered.reason.filterRule', next: 'failure.filterRule.next' },
  filterRuleReason: { line: 'collector.filtered.reason.filterRuleReason', next: 'failure.filterRule.next' },
  bannedTracker: { line: 'collector.filtered.reason.bannedTracker', next: 'failure.bannedTracker.next' },
};

/** A failure as the app shows it; `raw` is the instance's own sentence. */
export interface Explained {
  line: string;
  next: string;
  raw: string;
}

export interface FailureSource {
  error?: string;
  errorCode?: string;
  errorParams?: Record<string, string>;
  /** Read when there is no code, as on a task stored before codes existed. */
  reason?: string;
  rejectCode?: string;
  rejectParams?: Record<string, string>;
}

/**
 * explainFailure words a failure, or answers null when there is none.
 * `fallback` fills a value the wording needs and the instance left out.
 */
export function explainFailure(
  t: Translate,
  f: FailureSource,
  fallback: Record<string, string> = {},
): Explained | null {
  const raw = f.error ?? '';
  if (f.rejectCode) {
    // A rejection from a newer instance keeps its English sentence.
    const words = REJECTED[f.rejectCode];
    return { line: words ? t(words.line, f.rejectParams) : raw, next: t(words?.next ?? GENERAL.next), raw };
  }
  if (!raw && !f.errorCode) return null;
  const code = f.errorCode || (f.reason && (REASON_CODE[f.reason] ?? f.reason));
  const vars = { ...fallback, ...f.errorParams };
  if (code === 'quotaUsed') return { ...quotaWords(t, f.errorParams ?? {}, vars), raw };
  const words = code && WORDS[code];
  if (!words) {
    return { line: raw.replace(TOOL_PREFIX, '') || t(GENERAL.line, vars), next: t(GENERAL.next, vars), raw };
  }
  // UnRAR may well open the archive, so installing it is the first remedy.
  const next = f.errorParams?.unrar === 'none' ? 'failure.noUnrar.next' : words.next;
  return { line: t(words.line, vars), next: t(next, vars), raw };
}

/**
 * A spent download volume, worded by whose it is and by when it comes back, as
 * the web words it. Only the instance's own params decide, since the row's
 * fallback names the backend as the service.
 */
function quotaWords(t: Translate, params: Record<string, string>, vars: Record<string, string>) {
  const when = params.resetsAt ? new Date(params.resetsAt) : null;
  const resetsAt =
    when && !Number.isNaN(when.getTime())
      ? when.toLocaleString(undefined, { day: 'numeric', month: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit' })
      : '';
  const at = { ...vars, service: params.service ?? '', resetsAt };
  return {
    line: t(params.service ? 'failure.quotaUsed.lineService' : 'failure.quotaUsed.line', at),
    next: t(resetsAt ? 'failure.quotaUsed.nextReset' : 'failure.quotaUsed.next', at),
  };
}
