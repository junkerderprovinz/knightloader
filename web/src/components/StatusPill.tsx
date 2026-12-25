import type { ComponentType, SVGProps } from 'react';
import type { ExtractJob, RepairProgress, Task, TaskStatus } from '../lib/api';
import { fmtPct } from '../lib/format';
import { useT, type TranslationKey } from '../lib/i18n';
import { DEBRID_SITES, resolverLabel } from '../lib/resolverLabels';
import {
  IconArchive,
  IconCheck,
  IconCollector,
  IconDownload,
  IconFileVideo,
  IconGlobe,
  IconKey,
  IconLink,
  IconMagnet,
  IconPause,
  IconQueued,
  IconServer,
  IconShield,
  IconShieldOn,
  IconUpload,
  IconWarning,
} from '../lib/icons';
import { HosterIcon } from './HosterIcon';

/**
 * RowState is what a row's status column says. Seeding is a flag beside
 * 'done' on the wire (core.Task.Seeding), but a torrent still uploading is
 * doing something, and "Done" beside it reads as if it had stopped. A torrent
 * of the torrent engine that is still downloading is leeching, the word a
 * torrent client uses for it; a torrent a debrid service fetches comes down
 * over HTTP and downloads like any link. A file from the own Usenet servers
 * is downloaded but not done while its release's par2 check runs: verifying,
 * or repairing once the check has found damage, the recovery files it is
 * waiting for included.
 */
export type RowState = TaskStatus | 'seeding' | 'leeching' | 'verifying' | 'repairing';

export function rowState(task: Pick<Task, 'status' | 'seeding' | 'resolver' | 'repair'>): RowState {
  if (task.status === 'done' && task.repair) return repairing(task.repair) ? 'repairing' : 'verifying';
  if (task.status === 'done' && task.seeding) return 'seeding';
  if (task.status === 'running' && task.resolver === 'torrent') return 'leeching';
  return task.status;
}

const repairing = (r: RepairProgress): boolean => r.stage === 'repairing' || r.stage === 'fetching';

// Paused shares the neutral tone; the glyph and label tell it apart.
type Tone = 'ok' | 'fail' | 'info' | 'neutral';

type Glyph = ComponentType<SVGProps<SVGSVGElement>>;

const statusTone: Record<RowState, { tone: Tone; key: TranslationKey }> = {
  collected: { tone: 'neutral', key: 'status.collected' },
  queued: { tone: 'neutral', key: 'status.queued' },
  running: { tone: 'info', key: 'status.running' },
  leeching: { tone: 'info', key: 'status.leeching' },
  paused: { tone: 'neutral', key: 'status.paused' },
  extracting: { tone: 'info', key: 'status.extracting' },
  verifying: { tone: 'info', key: 'status.verifying' },
  repairing: { tone: 'info', key: 'status.repairing' },
  seeding: { tone: 'info', key: 'status.seeding' },
  done: { tone: 'ok', key: 'status.done' },
  error: { tone: 'fail', key: 'status.error' },
};

const toneLook: Record<Tone, string> = {
  ok: 'bg-statusOkBg text-statusOk',
  fail: 'bg-statusFailBg text-statusFail',
  info: 'bg-statusInfoBg text-statusInfo',
  neutral: 'bg-statusNeutralBg text-statusNeutral',
};

// Eleven states share four tones, so the glyph is what tells them apart, and
// leeching shares downloading's, since it is a download.
const statusGlyph: Record<RowState, Glyph> = {
  collected: IconCollector,
  queued: IconQueued,
  running: IconDownload,
  leeching: IconDownload,
  paused: IconPause,
  extracting: IconArchive,
  verifying: IconShieldOn,
  repairing: IconShield,
  seeding: IconUpload,
  done: IconCheck,
  error: IconWarning,
};

// A glyph plus a word, so state never relies on colour alone. It does not
// pulse; the progress fill carries liveness.
//
// shrink-0 so a long neighbour, such as a waiting reason, truncates first. A
// label that can outgrow the status column's floor on its own passes `fits`
// and truncates too, rather than being cut off by the cell.
function Pill({ tone, glyph: Glyph, label, fits }: { tone: Tone; glyph: Glyph; label: string; fits?: boolean }) {
  return (
    <span
      className={`glim-pill min-w-0 font-medium ${fits ? 'shrink' : ''} ${toneLook[tone]}`}
    >
      <Glyph width={13} height={13} className="shrink-0" />
      <span className="truncate">{label}</span>
    </span>
  );
}

export function StatusPill({ status, fits }: { status: RowState; fits?: boolean }) {
  const { t } = useT();
  const s = statusTone[status] ?? statusTone.queued;
  return <Pill tone={s.tone} glyph={statusGlyph[status] ?? IconQueued} label={t(s.key)} fits={fits} />;
}

/** OfflinePill is a failed row's status when the source says the file is gone,
 *  the one failure whose cause is its whole story. */
export function OfflinePill() {
  const { t } = useT();
  return <Pill tone="fail" glyph={IconWarning} label={t('task.offline')} />;
}

/**
 * Where the unpacking of a finished file's archive stands, as its row names it
 * in place of "Done". A failure for want of a password is its own state
 * because it is the one with an obvious remedy.
 */
export type UnpackState = 'held' | 'queued' | 'running' | 'done' | 'password' | 'error';

/** unpackState reads a job's open status; a cancelled or unknown one is null.
 *  A waiting job a stream holds back is 'held', so the row says what it waits for. */
export function unpackState(j: ExtractJob): UnpackState | null {
  switch (j.status) {
    case 'queued':
      return j.held ? 'held' : 'queued';
    case 'running':
      return 'running';
    case 'done':
      return 'done';
    case 'error':
      return j.password ? 'password' : 'error';
  }
  return null;
}

const unpackLook: Record<UnpackState, { tone: Tone; key: TranslationKey; glyph: Glyph }> = {
  held: { tone: 'neutral', key: 'archive.held', glyph: IconArchive },
  queued: { tone: 'neutral', key: 'archive.queued', glyph: IconArchive },
  running: { tone: 'info', key: 'status.extracting', glyph: IconArchive },
  done: { tone: 'ok', key: 'archive.unpacked', glyph: IconCheck },
  password: { tone: 'fail', key: 'archive.needsPassword', glyph: IconKey },
  error: { tone: 'fail', key: 'archive.failed', glyph: IconWarning },
};

/**
 * unpackLabel is the word an unpacking shows, with the share of the archive
 * written so far while it runs. Without `percent` it says only that it runs,
 * which is all a single compressed stream lets anybody know.
 */
export function unpackLabel(
  state: UnpackState,
  percent: number | undefined,
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string,
): string {
  if (state === 'running' && percent !== undefined) return t('archive.unpackingAt', { percent: fmtPct(percent) });
  return t(unpackLook[state].key);
}

/** UnpackPill is StatusPill for an unpacking. */
export function UnpackPill({ state, percent }: { state: UnpackState; percent?: number }) {
  const { t } = useT();
  const look = unpackLook[state];
  return <Pill tone={look.tone} glyph={look.glyph} label={unpackLabel(state, percent, t)} fits />;
}

/**
 * repairLabel is the word a par2 check shows, with how far it has got while
 * it reads or rebuilds. Waiting for the release's other files, or for the
 * recovery files, there is nothing to measure.
 */
export function repairLabel(
  r: RepairProgress,
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string,
): string {
  const percent = r.progress === undefined ? undefined : fmtPct(Math.floor(r.progress * 100));
  if (r.stage === 'verifying' && percent) return t('repair.verifyingAt', { percent });
  if (r.stage === 'repairing' && percent) return t('repair.repairingAt', { percent });
  return t(repairing(r) ? 'status.repairing' : 'status.verifying');
}

/** repairHint is the sentence behind repairLabel, for its bubble. */
export function repairHint(
  r: RepairProgress,
  t: (key: TranslationKey, vars?: Record<string, string | number>) => string,
): string {
  switch (r.stage) {
    case 'verifying':
      return t('repair.verifyingHint');
    case 'fetching':
      return t('repair.fetchingHint', { damaged: r.damaged ?? 0, recovery: r.recovery ?? 0 });
    case 'repairing':
      return t('repair.repairingHint', { damaged: r.damaged ?? 0 });
  }
  return t('repair.waitingHint');
}

/** RepairPill is StatusPill for a file whose release's par2 check runs. */
export function RepairPill({ repair }: { repair: RepairProgress }) {
  const { t } = useT();
  const state = repairing(repair) ? 'repairing' : 'verifying';
  return <Pill tone="info" glyph={statusGlyph[state]} label={repairLabel(repair, t)} fits />;
}

/**
 * The glyph of each backend that comes with KnightLoader. Its own clients for
 * a filehoster, MEGA among them, share the link, since the host column already
 * shows that hoster's mark.
 */
const BACKEND_GLYPH: Record<string, ComponentType<SVGProps<SVGSVGElement>>> = {
  torrent: IconMagnet,
  ytdlp: IconFileVideo,
  direct: IconGlobe,
  http: IconGlobe,
  hostheaders: IconGlobe,
  nntp: IconServer,
  remotefs: IconServer,
};

/**
 * backendOf splits a task's backend into the service and its account, as in
 * "realdebrid#work". The files of a Usenet job a service fetched carry that
 * service in their own link (usenet.FileLink).
 */
function backendOf(task: Pick<Task, 'resolver' | 'url'>): { id: string; account: string } {
  if (task.resolver === 'usenet') {
    const link = new URL(task.url);
    return { id: link.hostname, account: link.searchParams.get('account') ?? '' };
  }
  const [id, account = ''] = task.resolver.split('#');
  return { id, account };
}

/**
 * ResolverBadge names the backend carrying a task behind its mark and, for a
 * hoster, whether it runs free or premium. It is metadata, so it stays in
 * muted ink.
 */
export function ResolverBadge({ task }: { task: Pick<Task, 'resolver' | 'url' | 'mode'> }) {
  const { t } = useT();
  if (!task.resolver) return null;
  const { id, account } = backendOf(task);
  const site = DEBRID_SITES[id];
  const Glyph = BACKEND_GLYPH[id] ?? IconLink;
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-meta text-stone-textMuted">
      {site ? <HosterIcon host={site} size={16} /> : <Glyph width={16} height={16} />}
      <span className="truncate">
        {resolverLabel(id, t)}
        {account ? ` (${account})` : ''}
        {task.mode ? ` · ${t(task.mode === 'premium' ? 'task.mode.premium' : 'task.mode.free')}` : ''}
      </span>
    </span>
  );
}
