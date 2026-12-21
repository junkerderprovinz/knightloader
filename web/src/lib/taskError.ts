// What went wrong with a download or an unpacking and what to do about it, in
// the reader's language, from the code the server sends beside its own
// sentence (core.ErrorCode in internal/core/errorcode.go). The sentence stays
// available as the technical detail, and is the message only for a failure
// without words here, because it says more than a sentence that it is unknown.

import { fmtDate } from './format';
import type { TranslationKey } from './i18n';
import { rejectionReason } from './rejectionReason';

type Translate = (key: TranslationKey, vars?: Record<string, string | number>) => string;

interface Words {
  /** What went wrong, short enough for a row. */
  line: TranslationKey;
  /** The next step. */
  next: TranslationKey;
}

/**
 * Every code the server sends, one entry each, but for quotaUsed, whose words
 * depend on its params (see quotaWords). A code this build does not know
 * yet, from a newer server, reads in the server's own sentence, so adding one on
 * the server without words here costs an untranslated row and nothing worse.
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
  backendRetired: { line: 'failure.backendRetired.line', next: 'failure.backendRetired.next' },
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

// What to do about a link the queue rejected, by its reject code
// (lib/rejectionReason.ts words the rejection itself).
const REJECTION_NEXT: Record<string, TranslationKey> = {
  filterRule: 'failure.filterRule.next',
  filterRuleReason: 'failure.filterRule.next',
  bannedTracker: 'failure.bannedTracker.next',
};

/** A failure as the interface shows it. */
export interface Explained {
  line: string;
  next: string;
  /** The server's own sentence, for support. May be empty. */
  raw: string;
}

/** What a failure carries: its sentence, its code, and the task's own reason. */
export interface FailureSource {
  error?: string;
  errorCode?: string;
  errorParams?: Record<string, string>;
  /** Read when there is no code, as on a task stored before codes existed. */
  reason?: string;
  /** Set instead of a code when the link filter or the tracker ban refused
   *  to start the link. */
  rejectCode?: string;
  rejectParams?: Record<string, string>;
}

/**
 * explainFailure words a failure, or answers null when there is none.
 * `fallback` fills a value the wording needs and the server left out, such as
 * the archive's own name for a part it did not name.
 */
export function explainFailure(
  t: Translate,
  f: FailureSource,
  fallback: Record<string, string> = {},
): Explained | null {
  const raw = f.error ?? '';
  if (f.rejectCode) {
    return {
      line: rejectionReason(t, f.rejectCode, f.rejectParams, raw),
      next: t(REJECTION_NEXT[f.rejectCode] ?? GENERAL.next),
      raw,
    };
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
 * A spent download volume, worded by whose it is and by when it comes back.
 * Only the server's own params decide: the row's fallback names the backend
 * as the service, which would blame a backend for a hoster login's volume.
 */
function quotaWords(t: Translate, params: Record<string, string>, vars: Record<string, string>) {
  const resetsAt = params.resetsAt ? fmtDate(params.resetsAt) : '';
  const at = { ...vars, service: params.service ?? '', resetsAt };
  return {
    line: t(params.service ? 'failure.quotaUsed.lineService' : 'failure.quotaUsed.line', at),
    next: t(resetsAt ? 'failure.quotaUsed.nextReset' : 'failure.quotaUsed.next', at),
  };
}
