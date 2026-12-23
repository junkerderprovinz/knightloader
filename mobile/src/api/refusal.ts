import type { TranslationKey } from '../i18n/en';

export class ApiError extends Error {
  status: number;
  /** Names the reason where the server sent one, so it can be translated. */
  code?: string;
  /** What the sentence for code names, such as the file a rename met. */
  params?: Record<string, string>;
  /** The setting a refused save is about, such as "feeds.2", so the form can
   *  put the sentence beside it. */
  field?: string;

  constructor(message: string, status: number, code?: string, params?: Record<string, string>, field?: string) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
    this.field = field;
  }
}

// refusal reads a refused call. A refusal the interface can translate comes as
// {error, code}; the message is then the sentence, not the envelope.
function refusal(body: string, status: number): ApiError {
  try {
    const p = JSON.parse(body) as { error?: unknown; code?: unknown; params?: unknown; field?: unknown };
    if (p && typeof p.error === 'string') {
      const params = p.params && typeof p.params === 'object' ? (p.params as Record<string, string>) : undefined;
      const code = typeof p.code === 'string' ? p.code : undefined;
      return new ApiError(p.error, status, code, params, typeof p.field === 'string' ? p.field : undefined);
    }
  } catch {
    // Plain text.
  }
  return new ApiError(body, status);
}

/** refusedCall is the error for a call the instance answered with status. */
export function refusedCall(status: number, text: string): ApiError {
  // An instance that was reset answers the old words with a plain 410
  // "reset" (internal/api/retired_group.go).
  if (status === 410 && text === 'reset') {
    return new ApiError(text, status, 'groupReset');
  }
  return refusal(text, status);
}

// The refusals this app words itself. The rest show the server's sentence.
// The member refusals are the ones an instance answers when it will not take
// this phone's key (internal/federation/members.go); check-member-refusals.mjs
// holds them to the server's codes.
const REFUSALS: Partial<Record<string, TranslationKey>> = {
  federationOff: 'error.federationOff',
  addAgain: 'error.addAgain',
  groupReset: 'error.groupReset',
  desktopLocked: 'error.desktopLocked',
  ownLoginNeeded: 'error.ownLoginNeeded',
  memberPending: 'error.memberPending',
  memberKeyChanged: 'error.memberKeyChanged',
  memberUnsigned: 'error.memberUnsigned',
  memberBusy: 'error.memberBusy',
  groupFull: 'error.groupFull',
  groupJoinsBusy: 'error.groupJoinsBusy',
  memberNotPinned: 'error.memberNotPinned',
  answerTooLarge: 'error.answerTooLarge',
};

/** desktopLocked reports whether a call failed because the desktop app it went
 *  to is locked with its password, which answers rather than being away. */
export function desktopLocked(e: unknown): boolean {
  return e instanceof ApiError && e.code === 'desktopLocked';
}

/** errorText is what a failed call shows: translated where the code is known. */
export function errorText(t: (key: TranslationKey) => string, e: unknown): string {
  const key = e instanceof ApiError && e.code && Object.hasOwn(REFUSALS, e.code) ? REFUSALS[e.code] : undefined;
  if (key) return t(key);
  return e instanceof Error ? e.message : String(e);
}
