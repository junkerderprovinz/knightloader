// Type-only imports: these types belong to the modules that own their data, so
// they are named here rather than restated.
import type { LabelMode } from './labelModes';
import type { SpeedUnit } from '@glimstone/core/speedUnit';
import type { EventProgramRow } from './eventprograms';
import type { Channel } from './eventtargets';
import type { GlyphStyle, Layout, Light, Shape, ToneStrength } from './appearance';
import type { Theme } from './theme';
import type { PairingWords } from './signin/words';
import { inRemoteWindow, socketURL, withBase } from './basePath';
import { type LiveStream, type StreamHandlers, openDesktopStream } from './desktop';

export type TaskStatus =
  | 'collected'
  | 'queued'
  | 'running'
  | 'paused'
  | 'extracting'
  | 'done'
  | 'error';

// Availability is what a check said about the link itself, separate from
// whether a download has been attempted. 'uncheckable' means the host refused
// to say (a 429, a 503, a transport error); treating it as 'offline' would let
// one flaky minute get a live link deleted.
export type Availability = '' | 'online' | 'offline' | 'uncheckable';

// Reason is the typed cause of a failure; Task.error is the sentence beside it.
// It stays an open string because the taxonomy grows on the server, and a
// union would turn every new value into a compile error. Readers map the
// values they know and show nothing for the rest (see reasonKey in
// components/columns.tsx).
export type Reason = string;

// Origin is the intake path a link arrived by: the paste box, the watch folder,
// Click'n'Load, a container upload. Open for the same reason as Reason.
export type Origin = string;

export interface Task {
  id: string;
  url: string;
  name: string;
  package: string;
  resolver: string;
  /** Absent when no hoster is on the other end of the link. */
  mode?: 'free' | 'premium';
  /** The backend the user pinned this task to, as a service id. Absent leaves
   *  the choice to the ranking. */
  resolverPin?: string;
  /** What the backend is doing for a running task that is not moving bytes,
   *  such as "Waiting for reconnect". Not a failure. */
  note?: string;
  /** The hoster whose browser check made its own client in KnightLoader give
   *  this download to the next backend. */
  browserCheck?: string;
  size: number;
  loaded: number;
  speed: number;
  status: TaskStatus;
  /** The server's own sentence, in English. lib/taskError.ts words it from
   *  errorCode where it can. */
  error?: string;
  /** `error` as a code, core.ErrorCode; absent when nothing recognised it. */
  errorCode?: string;
  errorParams?: Record<string, string>;
  createdAt: string;
  /** When the link left the collector; absent while it is still in there. */
  queuedAt?: string;
  dir?: string;
  /** Where the unpacked files go; absent leaves it to the settings. */
  extractDir?: string;
  password?: string;
  online?: Availability;
  retries?: number;
  /**
   * The attempt ceiling as the server resolved it, shown as "retry {retries} of
   * {maxTries}". Zero means no ceiling is known and the denominator is dropped.
   * It is not recomputed from settings.maxRetries, because host rules and the
   * per-reason table can override that, and the row may belong to a peer
   * instance. A snapshot: a raised retry count shows once the task fails again.
   */
  maxTries?: number;
  nextTry?: string;
  priority: number;
  position: number;
  checksum?: 'ok' | 'failed';

  /** What a Packagizer rule attached; nothing in the app acts on it. */
  comment?: string;
  /** The id of the category this link is filed under; absent when none. */
  category?: string;
  /** Connections this download opens. 0 hands the count to the global setting;
   *  a resolver's limit can only lower it. */
  chunks?: number;
  /**
   * Per-task override of the global extraction switch. `undefined` means the
   * global decides, so a control bound to this has to offer inherit, on and
   * off rather than a checkbox.
   */
  autoExtract?: boolean;
  /** The Packagizer rules that shaped this task, in the order they fired. */
  matchedRules?: string[];

  /** When the download finished. Go sends the zero time
   *  "0001-01-01T00:00:00Z" for an unfinished task; fmtDate shows it empty. */
  finishedAt?: string;
  /** The user's own switch for one link. Always sent, and true unless switched off. */
  enabled: boolean;
  /** Parked without failing: not started, not an error either. */
  skipped?: boolean;
  /** Why, in English; lib/rejectionReason.ts words it from skipCode where it can. */
  skipReason?: string;
  skipCode?: string;
  skipParams?: Record<string, string>;
  /** `error` as a code when the queue's last check rejected the link. */
  rejectCode?: string;
  rejectParams?: Record<string, string>;
  /** Runs now, past the concurrency and per-host limits. */
  forced?: boolean;
  /** The password the hoster asks for. `password` is the archive password
   *  tried when unpacking. */
  downloadPassword?: string;
  /** A checksum supplied with the link rather than found beside the file. */
  expectedHash?: string;
  /** The outbound connection this download is routed over; empty = the machine's own. */
  connection?: string;
  /** The file host, which differs from the resolver behind a debrid service. */
  host?: string;
  /** The page a crawl found this link on. */
  source?: string;
  /** The task this one is a second copy of, when the mirror policy staged it. */
  mirrorOf?: string;
  /** Whether an interrupted transfer can resume. `undefined` means nobody has
   *  asked yet and must not be shown as "no". */
  resumable?: boolean;
  /** The name to write the file under when it is not the one the backend would choose. */
  filename?: string;
  /** Which form of the same resource was picked: a yt-dlp format, a quality. */
  variant?: string;
  /** A variant row its host's preset leaves out: kept, but not shown in the
   *  collector and never started, until the preset lists its kind again. */
  variantOff?: boolean;
  /** File extension shown before the download starts, set only where it is
   *  certain ahead of time (see core.Task.Ext). */
  ext?: string;
  /** What the probed video offers when no format is chosen: "best" and the
   *  height caps that download a track of their own (ytdlp.SourceQualities);
   *  absent until a probe answers. */
  availableQualities?: string[];
  /** The formats the probed video comes in, "best" first, as
   *  "<container> <codec>" (ytdlp.VideoContainers); absent until a probe answers. */
  availableVideoFormats?: string[];
  /** Every distinct video track, as "<height>p[<fps>] <container> <codec>"
   *  (ytdlp.VideoTracks). The quality picker offers a chosen format's own. */
  availableVideoTracks?: string[];
  /** The formats the probed audio comes in, "best" first (ytdlp.AudioFormatsOf);
   *  absent until a probe answers. */
  availableAudioFormats?: string[];
  /** Every distinct audio track, as "<format> <kbps>k" (ytdlp.AudioTracks). The
   *  bitrate picker offers a chosen format's own. */
  availableAudioTracks?: string[];
  /** Bitrates a conversion may encode to, up to the source's best track. */
  availableAudioBitrates?: string[];
  /** Why the probe could not read this link's formats, in yt-dlp's words; the
   *  video and audio pickers then offer best alone. */
  probeError?: string;
  /** The bitrate of a format the source has no track in, which is converted
   *  to (yt-dlp's --audio-quality, such as "192"), or a preset's bitrate no
   *  probe has matched to a track yet. */
  audioBitrate?: string;
  /** A package the user chose by hand; automatic re-packaging leaves it alone. */
  manualPackage?: boolean;
  reason?: Reason;
  /**
   * Why a queued task has not started. Absent means nothing is holding it
   * back. The server recomputes it on every dispatch pass. A collected link
   * can carry 'premium' too, for what starting it would run into, which the
   * server updates whenever an account or the settings change. Callers fall
   * back for values a newer server may add.
   */
  waiting?: 'slot' | 'host' | 'forced' | 'disabled' | 'spare' | 'captcha' | 'account' | 'quota' | 'halted' | 'disk' | 'volumeCap' | 'module' | 'premium' | 'ffmpeg' | 'connection' | 'conflict';
  /** The file already in the folder under this download's name, while it waits
   *  on that ('conflict') for somebody to say which one stays. */
  conflict?: FileConflict;
  /**
   * When the bytes stopped, so the age of a stall is computed on every render.
   * Not persisted: it describes a connection this process holds open.
   */
  stalledSince?: string;
  /** How often the watcher has restarted this task for standing still. */
  stallRestarts?: number;
  /** Set when nothing will be retried by itself (a never rule, a captcha, a
   *  full disk), but not for exhausted attempts, which a higher retry count cures. */
  gaveUp?: boolean;
  origin?: Origin;
  /** When this task last changed. Zero-timestamp caveat as for finishedAt. */
  changedAt?: string;
  /** Volume number inside a multi-volume set, 0 for a file that is not in one. */
  archivePart?: number;
  /** How the last unpacking of this file's archive ended, on every part of the
   *  set. Kept by the server, so it outlives the job after a restart. */
  unpack?: 'done' | 'error' | 'password';

  /** How many files a torrent has, once that is known; absent for everything
   *  else and for a magnet whose swarm has not sent its list. The files
   *  themselves come from fetchTorrentFiles, since a torrent can list
   *  thousands and the task goes out on every tick. */
  torrentFileCount?: number;
  /** What Play opens in a torrent of several files: the largest selected
   *  file that is audio or video. Absent when none of them is. */
  torrentMedia?: 'audio' | 'video';
  /** A debrid service's progress on a torrent it is still fetching for this
   *  task, before any of it comes here. Absent at every other time. */
  remote?: RemoteFetch;
  /** The debrid service that passed this torrent on to the backend that has
   *  it now, and why, until it is done. */
  declined?: Declined;
  /** Where the par2 check of the release this file belongs to stands, on a
   *  finished file from the own Usenet servers until the release has passed
   *  it. Absent at every other time. */
  repair?: RepairProgress;

  // The swarm fields are absent for non-torrent tasks and never persisted,
  // because a peer count is only true for the second it was read.
  /** How many peers the swarm has shown us, seeding or not. */
  peers?: number;
  /** How many of those are connected and complete. */
  seeds?: number;
  /** Uploaded over downloaded, what a seed target is measured against. */
  ratio?: number;
  /** Bytes sent to the swarm. */
  uploaded?: number;
  /** Bytes a second sent to the swarm now. It counts only while the torrent
   *  downloads or seeds; see uploadOf in lib/speedHistory.ts. */
  uploadSpeed?: number;
  /** A finished torrent still uploading. A flag beside status 'done' rather
   *  than a status, so the existing status mappings stay exhaustive. */
  seeding?: boolean;
  /** A finished torrent that seeds no more: it reached a seeding target, its
   *  files are gone, or somebody stopped it. Without it a finished torrent
   *  that is not seeding is about to seed again. */
  seedingOver?: boolean;

  /** Set once at stage time and persisted, unlike the swarm fields. */
  infoHash?: string;
  trackers?: string[];
}

/** core.RemoteFetch: progress runs from 0 to 1. */
export interface RemoteFetch {
  progress: number;
  speed?: number;
  seeds?: number;
}

/** core.Declined: a code the interface words, or else the service's own words. */
export interface Declined {
  service: string;
  code?: 'private' | 'notCached' | 'stalled';
  reason?: string;
}

/**
 * core.RepairProgress. `stage` is an open string for the reason Reason is;
 * progress runs from 0 to 1 within the stage, and damaged and recovery count
 * par2 blocks once the check has found them.
 */
export interface RepairProgress {
  stage: 'waiting' | 'verifying' | 'fetching' | 'repairing' | (string & {});
  progress?: number;
  damaged?: number;
  recovery?: number;
}

/** One file inside a multi-file torrent. path is inside the torrent and
 *  forward-slashed, never a path on this machine. */
export interface TorrentFile {
  path: string;
  size: number;
  selected: boolean;
}

/** app.TorrentFileView: one file of a torrent task and how many of its bytes
 *  are here. `done` is absent where nothing can say, as for a file the
 *  running torrent leaves out. */
export interface TorrentFileView extends TorrentFile {
  done?: number;
}

/** fetchTorrentFiles lists a torrent task's files, empty for a magnet whose
 *  swarm has not sent the list yet. */
export async function fetchTorrentFiles(id: string, base = '/api'): Promise<TorrentFileView[]> {
  return (await json<TorrentFileView[] | null>(await fetch(`${base}/tasks/${encodeURIComponent(id)}/torrent-files`))) ?? [];
}

/**
 * selectTorrentFiles makes `paths` the files a torrent task fetches and
 * answers with its files. A running torrent carries on with the new choice and
 * keeps what it has; a finished one refuses, as does a choice of no file.
 */
export async function selectTorrentFiles(id: string, paths: string[], base = '/api'): Promise<TorrentFileView[]> {
  return (
    (await json<TorrentFileView[] | null>(await post(`${base}/tasks/${encodeURIComponent(id)}/torrent-files`, { selectedPaths: paths }))) ?? []
  );
}

/** core.PieceRun: `len` units in a row that share a state. 'lost' is an
 *  article no server has, or a block the par2 check found bad. */
export interface PieceRun {
  state: 'missing' | 'done' | 'lost' | (string & {});
  len: number;
}

/**
 * core.PieceMap: which parts of one file are here, counted in bytes for an
 * HTTP download, in pieces for a torrent, in articles for a file from the own
 * Usenet servers and in par2 blocks for a file its check found damaged. The runs cover `total` in
 * file order, and each head is the unit an open connection is writing at.
 */
export interface PieceMap {
  unit: 'bytes' | 'pieces' | 'articles' | 'blocks' | (string & {});
  total: number;
  runs: PieceRun[];
  heads?: number[];
}

/**
 * fetchPieces asks which parts of a task's file are here. Null where nothing
 * can say: a torrent, a task that is not being fetched, and the first moment
 * after an HTTP download is asked about.
 */
export async function fetchPieces(id: string, base = '/api'): Promise<PieceMap | null> {
  return json<PieceMap | null>(await fetch(`${base}/tasks/${encodeURIComponent(id)}/pieces`));
}

/** What a subscription follows: a feed, a yt-dlp channel or playlist, or a MediathekViewWeb search. */
export type FeedKind = 'rss' | 'channel' | 'mediathek';

/** Which older videos a channel's first check hands over instead of only noting them. */
export interface FeedBackfill {
  mode: 'all' | 'count' | 'days';
  /** How many videos for count, how many days back for days. At least 1. */
  n?: number;
}

/** The search a mediathek subscription runs; at least one of the three names is set. */
export interface FeedMediathek {
  channel: string;
  topic: string;
  title: string;
  /** Falls back to the next one down where a show lacks it. */
  quality: 'hd' | 'normal' | 'low';
  /** Stages the subtitle file as a link of its own. */
  subtitles: boolean;
}

/** One subscription, mirroring feed.Subscription. An absent optional field
 *  has no opinion and leaves the question to the instance. */
export interface FeedSubscription {
  /** http or https only. Also the subscription's identity, so a changed
   *  address starts over. */
  url: string;
  /** Absent or "rss" for a feed. */
  kind?: FeedKind;
  /** Not checked until it is switched on again; what it has seen is kept. */
  disabled?: boolean;
  /** The channel or show's name, for the list and for channel naming. */
  title?: string;
  /** 0 means the server's default of 15; other values are clamped to 1..10080. */
  intervalMinutes: number;
  /**
   * An RE2 pattern an entry's title has to match before it is staged. It
   * decides what is downloaded, not what is remembered, so widening it later
   * does not dump the feed's current window into the collector. A pattern that
   * does not compile is refused at save.
   */
  titleFilter?: string;
  /** Absent for the app's download folder. May be a pathvars template. */
  dir?: string;
  /** -3..3. Absent and 0 differ: 0 is a real priority. */
  priority?: number;
  /** An RE2 pattern; an entry whose title matches it is skipped. */
  excludeFilter?: string;
  /** Length bounds in minutes, 0 or absent for none. */
  minMinutes?: number;
  maxMinutes?: number;
  /** Confirms a staged entry at once, past the instance's AutoConfirm rule. */
  autoStart?: boolean;
  /** Adds an entry that was downloaded before instead of rejecting it. */
  allowDownloaded?: boolean;
  /** Which rows a staged yt-dlp link gets, in place of the host preset. */
  media?: YtdlpHosterPreset | null;
  /** "channel" names package and folder after the channel or show. */
  naming?: '' | 'channel';
  /** "series" lays files out for Jellyfin and Plex. */
  library?: '' | 'series';
  /** Absent for the instance default in ytdlp.sponsorBlock. */
  sponsorBlock?: YtdlpSponsorBlock | null;
  /** Kind "channel" only. */
  backfill?: FeedBackfill | null;
  /** Kind "mediathek" only. */
  mediathek?: FeedMediathek | null;
}

/**
 * One level of the retry chain, mirroring settings.RetryRule. Numbers are
 * seconds or counts. Zero on any field hands the question to the next level
 * (host rule, reason table, instance backoff, built-in 15s/10min), so a row
 * that sets only `delay` changes only the delay.
 */
export interface RetryRule {
  /** Wait before the first retry, in seconds. 0 takes the level below. */
  delay?: number;
  /** Where the doubling stops, in seconds. 0 takes the level below. */
  max?: number;
  /** How many attempts this gets at all. 0 takes the global maxRetries. */
  tries?: number;
  /** Settles the task without any retry. Merged with OR, so `false` never
   *  clears a `true` from the reason table. */
  never?: boolean;
}

/** The instance-wide backoff plus the per-failure table layered over it. */
export interface RetryPolicy {
  /** Seconds. 0 keeps the built-in 15 seconds to 10 minutes. */
  delay: number;
  max: number;
  /** Keyed by the server's failure reason. Null when empty, as Go writes it. */
  byReason: Record<string, RetryRule> | null;
}

/** What one host pattern may differ in, mirroring settings.HostRule. */
export interface HostRule {
  /** 0 takes the global maxPerHost. */
  maxPerHost?: number;
  /** Connections one download from this host opens. 0 takes the global
   *  chunks. An override, so it may exceed the global number. */
  chunks?: number;
  /** Absent rather than `{}` when nothing is set. */
  retry?: RetryRule;
  /** The service asked first for this host, as ResolverOrder names it.
   *  Absent is Automatic. */
  prefer?: string;
  /** Services never used for this host. A pinned task still goes to its pin. */
  exclude?: string[];
}

/**
 * One named drawer, mirroring settings.Category. Every field but id and name
 * overrides a level above, and an absent value means "use the level above".
 * That is why priority and extract are optional: 0 is the middle priority and
 * false is a drawer that keeps archives packed.
 */
export interface Category {
  /** Empty on a new row: the server derives it from the name once, on save,
   *  and never again. Renaming does not change it. */
  id: string;
  name?: string;
  /** Absolute, and may be a pathvars template. Empty = the global download folder. */
  dir?: string;
  /** Where this drawer's archives unpack, like extractTo. Empty = the global one. */
  extractTo?: string;
  /** -3..3; absent differs from 0. */
  priority?: number;
  extract?: boolean;
  /** Bytes per second, 0 = no opinion. Stored and resolved; nothing enforces it yet. */
  speedLimit?: number;
  /** 'rename' | 'skip' | 'overwrite', empty = the instance's policy. A string
   *  because the menu comes from /api/options.collisionPolicies. */
  collision?: string;
  /** The media hook called when a package in this drawer finishes. An unknown
   *  id is refused on save. */
  notify?: string;
  /** This drawer's premium only switch; absent follows the instance's. */
  premiumOnly?: boolean;
  /** This drawer's own torrent file selection, in place of the Torrents page's
   *  as a whole. Absent is no opinion. */
  torrentFiles?: TorrentFileRules;
  /** The ArrowLoop job started once a package filed here has landed. */
  afterDownload?: AfterDownloadPick;
}

/** settings.AfterDownload: one job on one ArrowLoop instance of the fortress.
 *  device names the instance while it is away. */
export interface AfterDownloadPick {
  member: string;
  device?: string;
  job: string;
}

export type AfterDownloadMode = 'sync' | 'mirror' | 'move';
export type AfterDownloadDirection = 'both' | 'leftToRight' | 'rightToLeft';

/** A job as ArrowLoop's jobs.list describes it. */
export interface AfterDownloadJob {
  name: string;
  direction: AfterDownloadDirection;
  mode: AfterDownloadMode;
  paused: boolean;
  running: boolean;
  /** outcome is done, quiet, left or failed. */
  lastRun?: { at: string; outcome: string };
}

/** One ArrowLoop instance with its jobs, or the code of why they are missing. */
export interface AfterDownloadEngine {
  id: string;
  device: string;
  jobs: AfterDownloadJob[];
  error?: string;
}

/** The last hand-over of one category: status when it went through, error
 *  (a code of afterdownload.Code) when it did not. */
export interface AfterDownloadResult {
  at: string;
  package: string;
  job: string;
  status?: 'started' | 'queued';
  error?: string;
}

export interface AfterDownloadState {
  fortress: boolean;
  engines: AfterDownloadEngine[];
  last: Record<string, AfterDownloadResult>;
}

/** A place ArrowLoop already knows and can copy to. kind is share, disk or remote. */
export interface AfterDownloadDestination {
  id: string;
  name: string;
  kind: string;
  where: string;
}

/** settings.TorrentFileRules: the files a torrent fetches when nobody ticked
 *  them by hand. The server sends null for an empty list. */
export interface TorrentFileRules {
  /** Bytes; 0 = no minimum. */
  minFileSize: number;
  /** Regular expressions, one per line. */
  includeFiles: string[] | null;
  excludeFiles: string[] | null;
}

export interface Settings {
  maxConcurrent: number;
  maxPerHost: number;
  /** Connections one download opens when neither the task nor a rule named a
   *  number. 0 lets the server's own fallback decide. */
  chunks: number;
  /** Spreads one file over further sources that serve the same bytes, each
   *  with chunks connections. Off by default. */
  multiSource: boolean;
  speedLimit: number; // bytes/s, 0 = unlimited
  extract: boolean;
  /**
   * Confirms an added batch the moment it stages, skipping the collector. This
   * is the settings page's "start added links immediately" toggle; `autoStart`
   * decides what a confirmed batch does next.
   */
  autoConfirm: boolean;
  /** Seconds before an unconfirmed batch confirms itself; 0 disables the countdown. */
  autoConfirmDelay: number;
  /** The modules switched off by their switches, by their ids in GET /api/features. */
  modulesOff: string[] | null;
  /** Whether a confirmed batch starts right away (the default) or waits in the queue. */
  autoStart: boolean;
  /** confirm.Policy ("include"|"exclude"|"exclude-and-remove"|"ask") for a
   *  link that duplicates one already in the list when it is started, by hand
   *  or by itself. "ask" asks whoever pressed Start. */
  dupesOnStart: string;
  /** Same shape as dupesOnStart, for a link already known offline. */
  offlineOnStart: string;
  /** Places a newly confirmed batch at the front of the queue. */
  addAtTop: boolean;
  downloadDir: string;
  subfolderByPackage: boolean;
  /**
   * Where bytes are written while they arrive; the file moves to downloadDir
   * after the checksum and any extraction. '' writes straight to the
   * destination. Always absolute and never a pathvars template, because the
   * parts of a multi-volume archive have to share one folder.
   */
  workDir: string;
  /** The named drawers Task.category refers to. Read through `?? []`, since
   *  an older server does not send the key. */
  categories: Category[];
  /**
   * Addresses called once a package has finished and its files are in place.
   * Read through `?? []` for older servers. The card that edits these saves on
   * its own, so this can be one save behind GET /api/mediahooks.
   */
  mediaHooks: MediaHook[];
  /** Quiet mode's second set of limits; an older server leaves it out. */
  quiet?: QuietLimits;
  /** Quiet mode while a media server plays. The servers are edited through
   *  their own routes (GET /api/playback), so they are not typed here. */
  playback?: PlaybackSettings;
  /** The own Usenet servers; the accounts page edits them through their own
   *  routes. Null on a fresh install. */
  usenetServers: UsenetServer[] | null;
  usenetIndexers: UsenetIndexer[] | null;
  archivePasswords: string[];

  /** Where extractions go; empty means beside the archive. May be a pathvars
   *  template, so the folder chooser has to keep the tail. */
  extractTo: string;
  /** Each package in its own folder below extractTo. Does nothing without one. */
  extractSubfolder: boolean;
  /**
   * Where the files of a finished extraction are moved afterwards; '' leaves
   * them where they unpacked. May be a pathvars template. A Packagizer rule
   * that named a folder wins over it.
   */
  extractMoveTo: string;
  /** What an extraction does when its destination folder is already there. */
  extractCollision: string;
  /**
   * 'keep' | 'trash' | 'delete' for an archive that unpacked cleanly. It
   * replaced the boolean `deleteArchive`, which must never be sent again or it
   * would undo the server's one-time migration on every save.
   */
  archiveDisposal: string;
  /** How long a trashed archive stays before the sweep takes it. 0 never sweeps. */
  trashRetentionDays: number;
  /** Sweep the .nfo/.sfv/.diz/.url that came with the same package. */
  deleteInfoFiles: boolean;
  maxRetries: number;

  /**
   * Per-host exceptions keyed by host pattern, matched on a dot boundary with
   * the longest match winning. Both `null` and `{}` occur on the wire and mean
   * no rows, so read it as `cfg.hostRules ?? {}`.
   */
  hostRules: Record<string, HostRule> | null;
  /** The level a host rule's retry values fall through to. */
  retry: RetryPolicy;

  /**
   * Seconds a running download may move no bytes before it is marked as
   * standing still; 0 never marks. The server raises 1..59 to 60, so a
   * control must not offer them. The ceiling is 86400.
   */
  stallTimeout: number;
  /**
   * Drops a marked download's connections and asks for the rest of the file
   * on new ones, keeping its slot, and its bytes where the server can send
   * part of a file. On by default. Only the built-in engine can; yt-dlp and
   * torrent rows are only marked.
   */
  stallReconnect: boolean;
  /**
   * Restarts a marked download from the top, once new connections have not
   * helped.
   * A switch of its own because the restart throws away the bytes already
   * fetched. Torrents are exempt.
   */
  stallRestart: boolean;
  /** Restarts one download gets. 0 means the default of 3, not unlimited; the cap is 20. */
  stallMaxRestarts: number;

  /**
   * Bytes kept free beyond what a download still has to fetch. Defaults to
   * 0.5 GB; 0 is off. The server clamps rather than refuses.
   */
  diskReserve: number;
  /** Free bytes under which no new download starts. 0 is off. Raised to
   *  diskCriticalSpace on save when that one is higher. */
  diskLowSpace: number;
  /**
   * Free bytes under which running downloads are stopped and requeued, checked
   * every 15 seconds. 0 is off. Dearer than diskLowSpace, because a
   * non-resumable transfer loses what it had fetched.
   */
  diskCriticalSpace: number;

  /** Bytes that may finish downloading in one period. 0 is no cap and also the
   *  off state, so there is no separate switch. */
  volumeCap: number;
  /** Day of the month the counter resets, 1..31. A shorter month uses its last day. */
  volumeCapResetDay: number;
  /** What happens once the cap is reached. Does nothing while volumeCap is 0. */
  volumeCapAction: VolumeCapAction;
  /** Bytes per second while capped, for the 'throttle' action. A ceiling beside
   *  the other limits, so a schedule asking for less still wins. */
  volumeCapThrottle: number;

  /**
   * When two different URLs count as the same file (dedupe.Policy). A string
   * because the menu comes from /api/options.mirrorPolicies. The same URL
   * twice is always refused.
   */
  mirrorPolicy: string;
  /** Keeps a folded-away copy as a parked sibling row instead of dropping it.
   *  On its own it starts nothing. */
  keepMirrors: boolean;
  /** Releases that parked sibling when the download it copies has finished
   *  failing. Does nothing without keepMirrors. */
  mirrorFailover: boolean;
  /** Rejects a new link the download history already has: the same URL, or the
   *  same file under mirrorPolicy. A restore adds it anyway. */
  rejectDownloadedLinks: boolean;
  /** How much the "already on the disk" pass trusts a file it did not see
   *  arrive: "checksum" | "record" | "size". */
  reclaimTrust: string;

  /**
   * What a restart does with in-flight downloads: 'never' | 'running' | 'all'.
   * 'never' is the default because no backend handle survives the process, so
   * a resumed transfer starts over and its partial meets the collision policy.
   */
  resumeOnStart: string;
  /**
   * 'rename' | 'skip' | 'overwrite' when the destination name is taken. Only
   * the built-in engine can be told a name, so TorBox and yt-dlp honour skip
   * and nothing else.
   */
  collisionPolicy: string;
  /** Names "rename" tries before giving up. 0 means 1000. Omitted from the JSON
   *  when 0, so read it as `cfg.collisionMaxAttempts ?? 0`. */
  collisionMaxAttempts: number;
  /** Days a finished download stays in the list. 0 keeps it forever. */
  keepFinishedDays: number;
  /** How many entries the history keeps. 0 keeps every one. */
  historyMax: number;
  /** Days between automatic database maintenance runs. 0 runs it only from the
   *  diagnostics page. The server clamps anything above 365. */
  maintenanceIntervalDays: number;
  /**
   * Whether the scheduled run also compacts. Off by default, because compacting
   * needs room for a second copy of the database on the temporary volume, which
   * in a container is not the data volume.
   */
  maintenanceCompactOnSchedule: boolean;
  /** Whether the backup archive is also written on a schedule. Off by default. */
  backupAuto: boolean;
  /** Days between automatic backups, counted from the newest one in the folder. At least 1. */
  backupIntervalDays: number;
  /** The time of day an automatic backup runs, as "HH:MM" on the server's clock. */
  backupAt: string;
  /** How many automatic backups stay; the oldest go first. At least 1. */
  backupKeep: number;
  /** Where automatic backups go. Empty is the backups folder in the data folder. */
  backupDir: string;
  /** Whether backups and downloads without a typed password carry the stored passwords, locked with the backup password. On by default. */
  backupCredentials: boolean;

  /**
   * The optional log file. Off by default so an update does not start writing
   * files, which on Unraid usually land on the array. The server clamps maxMb
   * to 1..1024 and keep to 0..20; keep = 0 keeps only the current file. There
   * is no path setting: the file sits beside the database and KL_LOG_DIR moves
   * it.
   */
  logFile: { enabled: boolean; maxMb: number; keep: number };

  crawl: boolean;
  /**
   * Pages deep a crawl goes: 1 is the pasted page alone. Defaults to 1 so an
   * update never starts deep crawls of someone else's forum.
   */
  crawlDepth: number;
  /** How many pages one crawl may fetch. It counts requests, not links found. */
  crawlMaxPages: number;
  /** Keeps a deep crawl on the pasted page's exact host. It never restricts the
   *  files that come back. */
  crawlSameHost: boolean;
  /**
   * Patterns matched against the URLs a crawl meets. Exclude keeps the crawl
   * away from pages and files; include only narrows what is staged, since
   * applied to pages it would stop the walk at the first hop.
   */
  crawlInclude: string[];
  crawlExclude: string[];
  watchDir: string;
  /** Each watched folder that overlaps a folder of downloads, sent along with
   *  the settings and never saved. */
  watchOverlaps?: WatchOverlap[];
  /** The RSS and Atom subscriptions. `null` rather than an empty array when there are none. */
  feeds: FeedSubscription[] | null;
  /**
   * The services this instance tells about events, read with `?? []`.
   * Tokens, passwords and header values arrive masked and are sent back
   * untouched; the server merges the real ones in while a channel keeps its
   * destination.
   */
  notifyChannels?: Channel[] | null;
  /**
   * What this instance starts on events, read with `?? []` for the same
   * reason. The program and its arguments arrive masked and are sent back
   * untouched; the server merges the real ones in by row id.
   */
  eventPrograms?: EventProgramRow[] | null;
  verifyChecksums: boolean;
  /** Finds links anywhere in a paste instead of reading one line as one link. */
  preParserEnabled: boolean;
  shape: Shape;
  accent: string;
  /** The theme last chosen in this interface, empty until one is (app/Layout.tsx).
   *  Each browser keeps its own; the extension follows this one. */
  theme?: Theme | '';
  /** GlimStone's light, glyph style and layout, held by the instance like the shape. */
  light: Light;
  glyphs: GlyphStyle;
  layout: Layout;
  /** What speeds are counted in, on the phone too (lib/speedUnit.ts). */
  speedUnit: SpeedUnit;
  /** The ground tone as #rrggbb, empty to follow the accent, and how far the stone leans toward it. */
  tone: string;
  toneStrength: ToneStrength;
  rainbow: boolean;
  rainbowReactive: boolean;
  rainbowRotate: boolean;
  rainbowSeed: number;
  rainbowPalette: string[] | null;
  /** The speed graphs' two lines as #rrggbb, empty for the defaults (lib/speedLines.ts). */
  downloadLine: string;
  seedingLine: string;

  /** Hides the sidebar's "Konten" entry; the settings tab still reaches the page. */
  hideAccountsFromSidebar: boolean;
  /** Hides the sidebar's "Instanzen" entry in the same way. */
  hideInstancesFromSidebar: boolean;
  /** Hides the "Übersicht" entry; the interface then opens on Downloads. */
  hideOverviewFromSidebar: boolean;
  /** How much of each kind of control is drawn (lib/labelModes.ts). */
  buttonLabels: LabelMode;
  sidebarLabels: LabelMode;
  tabLabels: LabelMode;
  /** Whether finished packages and torrents leave the download list for cards
   *  of their own (lib/listCards.ts). The app reads them too. */
  torrentCard: boolean;
  finishedCard: boolean;
  /** Downloads a newer release for the next start on the desktop build, and
   *  looks for one on opening the Info card where KnightLoader cannot replace itself. */
  autoUpdate: boolean;
  /** Holds off sleep while a download runs. Only the desktop build acts on it. */
  keepAwake: boolean;

  /** Keeps yt-dlp, ffmpeg and Deno current:
   *  yt-dlp is asked after daily, the others weekly, and only a newer
   *  version is fetched. */
  componentsAutoUpdate: boolean;

  /** Whether yt-dlp, ffmpeg, Deno and UnRAR come from the system. Absent until
   *  somebody chooses; MediaToolsStatus.system says what is in force. */
  systemPrograms?: boolean;

  /**
   * The captcha solvers to try before a human is asked, as catalogue ids in
   * try order; an id not in the list is never tried. `null` on a fresh
   * install.
   */
  captchaSolverOrder: string[] | null;
  /** Holds the solvers back while a prompt is watched: they take over once
   *  nobody watches or captchaSolverWait seconds pass without an answer. */
  captchaSolverOnlyUnwatched: boolean;
  /** Seconds, 10 to 600. */
  captchaSolverWait: number;

  /** Holds a link whose only way down is a free download until an account
   *  can fetch it. A category may say otherwise. */
  premiumOnly: boolean;

  /** What happens after a cancellable countdown once the queue runs dry. The
   *  live countdown comes from fetchIdleAction. */
  idleAction: IdleActionConfig;

  ytdlp: YtdlpOptions;
  /** Per-host "Variante" defaults, keyed by the lower-cased host without www.
   *  A host with no entry gets all five variants, best quality, best audio. */
  ytdlpPresets: Record<string, YtdlpHosterPreset>;

  /** This instance's name, offered when pairing and in its QR code. Optional. */
  instanceName: string;
  /** Full URLs such as "https://kl.example.com", remembered the first time a
   *  request arrives on one or added by hand. */
  knownDomains: string[];
  /** The reverse proxies whose X-Forwarded-For the sign-in throttle reads,
   *  as IP addresses or CIDR ranges. */
  trustedProxies: string[];
}

/** A watched folder and the folder of downloads it overlaps, mirroring settings.WatchOverlap. */
export interface WatchOverlap {
  watch: string;
  dir: string;
}

/**
 * One configured account, mirroring app.AccountState: one per stored or
 * container-supplied credential. The secret never travels; `configured` is all
 * the page learns about it.
 */
export interface Account {
  /** What every account/label/enabled call sends back (app.metaKey). */
  id: string;
  /** Catalogue id, as in CatalogueService. */
  service: string;
  /** "" for a service's default account, a caller-chosen id otherwise. */
  account: string;
  label: string;
  enabled: boolean;
  configured: boolean;
  /** Together with envVar, why a credential is read-only on the page. */
  fromEnv: boolean;
  envVar?: string;
  ok: boolean;
  detail: string;
  hosts: number;
  /**
   * When the host list that routing matches links against was last fetched,
   * RFC3339, absent before the first success. `hosts` counts the last manual
   * refresh instead; a failing service can leave this older without the list
   * going empty.
   */
  hostsFetchedAt?: string;
  /** The health ticker's cached reading. "unknown" until its first read, and
   *  never to be shown as "free". */
  tier: string;
  /** Check `unlimited` before computing a percentage: used and limit are both
   *  zero then, and a bar would read as "out of traffic". */
  traffic: TrafficState;
  /** RFC3339; empty until the health refresher has fetched it. */
  expiry?: string;
  trafficLeft?: string;
  /** Every bench running on the account, mirroring app.AccountPause. */
  paused?: AccountPause[];
  /** Which server a 'remoteServer' login is for. */
  server?: OwnServer;
}

/** The service of an own server that a stored login is for, mirroring app.OwnServer. */
export interface OwnServer {
  host: string;
  /** protocol and port are absent for a login that names the host alone and
   *  has not brought a download yet. */
  protocol?: ServerProtocol;
  port?: number;
  /** An SSH key of the server is remembered, which forgetServerKey drops. */
  keyKnown: boolean;
}

/** What an own server is reached by, as a link's scheme spells it. */
export type ServerProtocol = 'sftp' | 'ftps' | 'ftp' | 'webdavs' | 'webdav';

/** Why routing passes an account over, for which hoster and until when. */
export interface AccountPause {
  /** A used-up download volume; otherwise `detail` says what failed. */
  volume?: boolean;
  /** The one hoster the bench covers, absent for all of them. */
  host?: string;
  /** RFC3339. */
  until: string;
  detail?: string;
}

/** One account's traffic allowance, mirroring app.TrafficState. */
export interface TrafficState {
  used: number;
  limit: number;
  unlimited: boolean;
  /** RFC3339, or absent when the service does not say when this resets. */
  resetsAt?: string;
}

/** Which shape of secret a service needs (accounts.Kind). */
export type ServiceKind = 'apiKey' | 'usernamePassword';

/**
 * Which section of the accounts page a service belongs to (accounts.Group).
 * A 'remoteServer' login's account id names its service, as in
 * "sftp://nas.lan:22", or the host alone for an older one. 'hoster' is listed so
 * the type matches the wire, though that section is built from the hoster
 * logins rather than the catalogue.
 */
export type ServiceGroup = 'debrid' | 'hoster' | 'captchaSolver' | 'remoteServer';

/**
 * One entry of GET /api/accounts/catalogue, mirroring accounts.Service. The
 * accounts page reads the list of services from here and nowhere else.
 */
export interface CatalogueService {
  id: string;
  label: string;
  kind: ServiceKind;
  group: ServiceGroup;
  /** The container env var that can supply this credential, if there is one. */
  env?: string;
  whereUrl: string;
  /** What the two fields of a username-and-password service hold when they are
   *  not a website login; absent means username and password. */
  userLabel?: CredentialField;
  passLabel?: CredentialField;
}

export type CredentialField = 'apiUser' | 'apiKey' | 'customerId' | 'email';

/** The body of a credential POST or verify call. */
export interface AccountCredential {
  apiKey?: string;
  username?: string;
  password?: string;
}

export interface VerifyResult {
  ok: boolean;
  hosts: number;
  detail: string;
}

export interface QueueState {
  halted: boolean;
  stopMark?: string;
  running: number;
  /** Whether quiet mode's second set of limits is in force, by the switch, a
   *  timetable window or a stream. */
  quiet?: boolean;
  /** Whether a media server's stream is what holds quiet mode. Switching quiet
   *  mode off then waives that stream until it ends. */
  playback?: boolean;
  /** The global speed limit in force in bytes/s, 0 for none, with a limit
   *  window or quiet mode applied but not the volume cap. A peer on an older
   *  build leaves it out. */
  limit?: number;
  /** The torrents' upload cap in force in bytes/s, 0 for none; an older build
   *  leaves it out. */
  uploadLimit?: number;
}

export interface Instance {
  /**
   * The key proxied calls are built from (`/api/instances/${name}`): the
   * member's stable id, so render displayName instead.
   */
  name: string;
  /** What the member calls itself, when it differs from `name`. A label
   *  only; two members may share one. */
  displayName?: string;
  /** The member's id, the same as `name`. */
  relayId: string;
  /** Where the member's web interface is, as it told the group: its first
   *  known domain, else its address on its network. */
  address?: string;
  /** What the member announced itself as, "container", "server" or
   *  "desktop". */
  deployment?: string;
}

/**
 * GET /api/diagnostics: what the Health page shows of this instance. The bug
 * report is the zip from GET /api/diagnostics/bundle, which carries the same
 * settings, sizes and owners. `settings` is the same redacted document GET
 * /api/settings sends, kept untyped because it is only carried along.
 */
export interface Diagnostics {
  generatedAt: string;
  version: string;
  /** "container" or "desktop": which binary produced this bundle. */
  deployment: string;
  goVersion: string;
  os: string;
  arch: string;
  goroutines: number;
  /** Which yt-dlp and ffmpeg run, where each came from and its version. */
  mediaTools: MediaToolsStatus;
  settings: Record<string, unknown>;
  /** The number of archive passwords; the values are never in the bundle. */
  archivePasswordCount: number;
  logLines: string[];
  logCapacity: number;
  /** `path` is always empty here, because the bundle gets attached to public
   *  reports. fetchLogFileState has the real path. */
  logFile: LogFileState;
  /**
   * Samples in the speed record, out of 120 (one a second) and 360 (one per
   * ten seconds). Zero on both means nothing is recording. Memory only, so
   * both start empty after a restart.
   */
  speedSamplesRecent: number;
  speedSamplesHour: number;
  speedRecordingSince?: string;
  /** The curve itself in bytes a second, oldest first: per second, then per ten seconds. */
  speedRecent: number[];
  speedHour: number[];
  /** Every running download, without names, links or hosts. */
  transfers: {
    resolver: string;
    meter: string;
    speed: number;
    size: number;
    loaded: number;
    connections?: number;
    retries?: number;
  }[];
  /** The store file plus any journal beside it. No paths, for the same reason as logFile. */
  storeBytes: number;
  /** Space deleted rows left inside the file. A floor: compaction usually gives back more. */
  storeReclaimableBytes: number;
  settingsBytes: number;
  /** False until a settings page has been saved once; settings.Load never writes. */
  settingsPresent: boolean;
  /** The GET /api/fileowner answer, so a bug report has the uid. */
  ownership: FileOwnerIdentity;
  /** Every configured folder as a stat saw it, without paths: the desktop
   *  build's download folder sits in the user's home directory. */
  ownedFolders: FolderOwnership[];
  /**
   * The start checks as they read just after boot. Null when none ran, which
   * must not be shown as "everything passed". runStartupCheck does not replace
   * it, because a bug report needs the state at start.
   */
  startup: StartupReport | null;
}

/** What an operation on a selection answers: the ids it touched. */
export interface BulkResult {
  ids: string[];
  count: number;
  /** The token that undoes a removal. Only deleteTasks sets it, and only when
   *  the files were kept. */
  undo?: string;
  /** How long the undo token stays valid, in milliseconds. The server owns the window. */
  undoMs?: number;
  /** What a cleanup preview showed, as runCleanup has to send it back. */
  digest?: string;
}

/**
 * The "clean up…" classes, typed so a request cannot carry a misspelt one.
 * Menus are built from fetchOptions().cleanupClasses instead, because the
 * server decides which classes it implements.
 */
export const CLEANUP_CLASSES = [
  'finished',
  'offline',
  'disabled',
  'duplicates',
  'incompleteArchives',
] as const;

export type CleanupClass = (typeof CLEANUP_CLASSES)[number];

/** A link or file that never became a task, kept so the collector can say what happened to it. */
export interface SkippedLink {
  url: string;
  /**
   * "duplicate" or "mirror" for a link folded into one already in the list;
   * "container", "playlist", "nzb", "torrent", "password" or "network" for one
   * that failed before that. SkippedLink in internal/app lists what each means.
   */
  kind: string;
  /** The sentence to show: what the match rests on, or why it failed. */
  reason: string;
  /** Which sentence reason is, for the kinds with more than one; see lib/skippedReason.ts. */
  code?: string;
  params?: Record<string, string>;
  /** The task it was folded into. */
  ofId?: string;
  /** The signal the match rests on (file name, byte count, …). */
  signal?: string;
  at: string;
}

/**
 * The choices the settings forms offer. The server serves them so no menu
 * offers a value this build cannot honour.
 */
export interface ApiOptions {
  mirrorPolicies: string[];
  collisionPolicies: string[];
  /** confirm.Policy values valid as an instance default. UseGlobal is left
   *  out, because a global default cannot defer to itself. */
  confirmPolicies: string[];
  /** reclaim.Trust tiers, strictest first: "checksum" | "record" | "size". */
  reclaimTrustModes: string[];
  /** The size limit of the category table (settings.MaxCategories). */
  maxCategories: number;
  /** The archive page's lists. Extraction honours different collision
   *  policies from a download, and the formats depend on the build. */
  archiveCollisions: string[];
  archiveDisposals: string[];
  archiveFormats: string[];
  /** What a restart may do with what was in flight. */
  resumeModes: string[];
  /** The folder "trash" really means, so the help text can name it. */
  archiveTrashFolder: string;
  proxyKinds: string[];
  // The rule editor builds its form from GET /api/rules/grammar, which the
  // engine generates, so no rule vocabulary lives here.
  scheduleActions: string[];
  cleanupClasses: CleanupClass[];
  ytdlpQualities: string[];
  /** The video formats a host preset offers, "best" first. Absent on an older
   *  server. */
  ytdlpVideoFormats?: string[];
  ytdlpAudioFormats: string[];
  /** The --audio-quality menu; "" means no opinion. */
  ytdlpAudioBitrates: string[];
  /** Methods a media library call may use. Absent on an older server, and the
   *  method choice stays hidden then. */
  mediaHookMethods?: string[];
}

/** A container the server opened itself, a link list, an RSDF or a CCF, with
 *  its links staged like any paste. */
export interface ContainerStaged {
  kind: string;
  links: number;
  created: Task[];
  handedTo?: undefined;
}

/**
 * An .nzb, sent to the account named in `service`. With `own` that is the own
 * Usenet servers, whose files appear at once; a debrid service's appear once
 * it has fetched them.
 */
export interface ContainerSentToUsenet {
  kind: 'nzb';
  handedTo: 'usenet';
  service: string;
  own?: boolean;
}

export type ContainerResult = ContainerStaged | ContainerSentToUsenet;

/**
 * ApiError is a refusal the server explained. `code` and `params` make it
 * translatable; the server's own sentence is English.
 */
export class ApiError extends Error {
  code?: string;
  params?: Record<string, string | number>;
  /** The HTTP status, when there was one. It tells a peer that refused a call
   *  from one that could not be reached. */
  status?: number;
  /**
   * Where in the settings a refusal is, when it is about one place: a key, or
   * a dotted path below one such as "reconnect.checkUrl" or "connections.2".
   */
  field?: string;
  /** The host name a refusal with the code unknownHost is about. */
  host?: string;

  // The name stays "Error", so String(e) reads "Error: …" like any other
  // failure and the call sites that strip that prefix show the server's words.
  constructor(message: string, code?: string, params?: Record<string, string | number>, status?: number) {
    super(message);
    this.code = code;
    this.params = params;
    this.status = status;
  }
}

const unauthorizedListeners = new Set<() => void>();
const lockedListeners = new Set<() => void>();
const unknownHostListeners = new Set<() => void>();

/**
 * onDesktopLocked calls fn whenever a call is answered with 423, which the
 * desktop app sends while its master password has locked it.
 */
export function onDesktopLocked(fn: () => void): () => void {
  lockedListeners.add(fn);
  return () => {
    lockedListeners.delete(fn);
  };
}

/**
 * onUnauthorized calls fn whenever a call is answered with 401, and returns
 * the way to stop. A 401 can mean this browser's session has ended, by a
 * sign-out everywhere, a changed password or a reset, but a peer's refusal
 * arrives with the same status, so the listener asks the server which it was.
 */
export function onUnauthorized(fn: () => void): () => void {
  unauthorizedListeners.add(fn);
  return () => {
    unauthorizedListeners.delete(fn);
  };
}

/**
 * onUnknownHost calls fn whenever a call is refused because nobody allowed the
 * host name it came under. A peer can answer that too, as with onUnauthorized,
 * so the listener asks the server.
 */
export function onUnknownHost(fn: () => void): () => void {
  unknownHostListeners.add(fn);
  return () => {
    unknownHostListeners.delete(fn);
  };
}

/**
 * refusal reads a refused response. A JSON envelope keeps its code, so the
 * refusal can be translated; any other body is the server's sentence.
 */
export async function refusal(r: Response): Promise<ApiError> {
  if (r.status === 401) for (const fn of unauthorizedListeners) fn();
  if (r.status === 423) for (const fn of lockedListeners) fn();
  const body = (await r.text()).trim();
  try {
    const p = JSON.parse(body) as {
      error?: string;
      code?: string;
      params?: Record<string, string | number>;
      field?: string;
      // The kit's refusals, such as a change that wants a fresh sign-in.
      detail?: string;
      host?: string;
    };
    if (p?.code === 'unknownHost') for (const fn of unknownHostListeners) fn();
    if (p && typeof p.error === 'string') {
      const e = new ApiError(p.error, p.code, p.params, r.status);
      e.field = p.field;
      e.host = p.host;
      return e;
    }
    if (p && typeof p.code === 'string' && typeof p.detail === 'string') {
      return new ApiError(p.detail, p.code, p.params, r.status);
    }
  } catch {
    // Plain text.
  }
  return new ApiError(body || String(r.status), undefined, undefined, r.status);
}

/**
 * json decodes a response and throws the server's refusal instead of feeding
 * an error body to the JSON parser.
 */
export async function json<T>(r: Response): Promise<T> {
  if (!r.ok) throw await refusal(r);
  return (await r.json()) as T;
}

// ok throws with the server's own words, for routes whose refusal tells the
// user what to change.
export async function ok(r: Response): Promise<Response> {
  if (!r.ok) throw await refusal(r);
  return r;
}

const post = (path: string, body: unknown) =>
  fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });

// apiBase returns the API prefix for an instance ('' = this instance).
export const apiBase = (instance: string): string =>
  instance ? `/api/instances/${encodeURIComponent(instance)}` : '/api';

/** The host names this instance opens under (internal/api/hosts.go). */
export interface HostNames {
  /** Whether an unknown name is refused, which it is while nobody has to sign in. */
  asks: boolean;
  allowed: string[];
  /** The names refused lately. */
  waiting: string[];
}

export const fetchHosts = async () => json<HostNames>(await fetch('/api/hosts'));
export const allowHost = async (host: string) => json<HostNames>(await post('/api/hosts', { host }));
export const dismissHost = async (host: string) => json<HostNames>(await post('/api/hosts/dismiss', { host }));
export const dropHost = async (host: string) =>
  json<HostNames>(await fetch(`/api/hosts/${encodeURIComponent(host)}`, { method: 'DELETE' }));

/** What an instance's card says under its name. */
export interface InstanceAbout {
  /** "container", "server" or "desktop". */
  kind: string;
  /** The system it runs on, such as "Unraid" or "Windows 11", '' when it cannot tell. */
  system: string;
  version: string;
}

export async function fetchAbout(base = '/api'): Promise<InstanceAbout> {
  return json<InstanceAbout>(await fetch(`${base}/system/about`));
}

export async function fetchTasks(base = '/api'): Promise<Task[]> {
  return ((await json<OlderTask[]>(await fetch(`${base}/tasks`))) ?? []).map(parkedAsDisabled);
}

/** A task as a peer on an older build sends it, with Hold beside the enabled switch. */
type OlderTask = Task & { hold?: boolean };

/**
 * parkedAsDisabled reads a link such a peer holds as a disabled one, the one
 * way this build parks a link, so it shows that mark and offers Enable.
 */
function parkedAsDisabled(t: OlderTask): Task {
  if (!t.hold) return t;
  const { hold: _hold, ...task } = t;
  const waiting = (task.waiting as string | undefined) === 'hold' ? 'disabled' : task.waiting;
  return { ...task, enabled: false, waiting };
}

/**
 * taskFileURL is where a task's file streams from; the server decides between
 * inline and a download prompt. It is opened directly as a link so the
 * browser's own download and viewer handling applies.
 */
export const taskFileURL = (id: string, base = '/api'): string =>
  withBase(`${base}/tasks/${encodeURIComponent(id)}/file`);

/**
 * isLocalBase reports whether a base points at this instance rather than a
 * peer. Anything that streams bytes checks it first: the federation proxy
 * reads at most 32 MB into memory, forwards no Range header and relabels the
 * answer as application/json.
 */
export const isLocalBase = (base: string): boolean => base === '/api';

/**
 * What GET /api/tasks/{id}/file would answer, asked with HEAD. The status is
 * kept as a number because each refusal needs its own sentence: 404 is nothing
 * on disk yet, 400 is a request this app does not serve, 403 is a stored path
 * outside its folder. `bytes` is what is on disk this second, and `contentType`
 * comes from the server's extension allowlist, never from sniffing.
 */
export interface TaskFileHead {
  ok: boolean;
  status: number;
  /** Bytes on disk right now; 0 when the server sent no length. */
  bytes: number;
  /** Lower-cased, parameters stripped: "video/mp4", not "text/plain; charset=utf-8". */
  contentType: string;
  /** Whether byte ranges were offered, which is what a player seeks with. */
  ranges: boolean;
}

export async function taskFileHead(id: string, base = '/api'): Promise<TaskFileHead> {
  const r = await fetch(taskFileURL(id, base), { method: 'HEAD' });
  const len = Number(r.headers.get('Content-Length') ?? '');
  return {
    ok: r.ok,
    status: r.status,
    bytes: Number.isFinite(len) ? len : 0,
    contentType: (r.headers.get('Content-Type') ?? '').split(';')[0].trim().toLowerCase(),
    ranges: (r.headers.get('Accept-Ranges') ?? '').toLowerCase() === 'bytes',
  };
}

/**
 * hosterIconURL is a host's site icon, cached by the server. A host without
 * one answers 204, and one the server is still fetching answers 202.
 */
export const hosterIconURL = (host: string, base = '/api'): string =>
  withBase(`${base}/hosters/icon?host=${encodeURIComponent(host)}`);

/** hosterIconsURL asks for the site icons of several hosts in one request. */
export const hosterIconsURL = (hosts: string[], base = '/api'): string =>
  withBase(`${base}/hosters/icons?${hosts.map((h) => `host=${encodeURIComponent(h)}`).join('&')}`);

/**
 * HosterIconBatch is what /hosters/icons answers. Every host asked for is in
 * one part: an icon as a data: URL, one too large to come inline, one without
 * an icon, or one still being fetched, to be asked for again after
 * retryAfter seconds.
 */
export interface HosterIconBatch {
  icons: Record<string, string>;
  large: string[];
  none: string[];
  pending: string[];
  retryAfter: number;
}

export async function addLinks(links: string, pkg: string, base = '/api'): Promise<Task[]> {
  const r = await fetch(`${base}/links`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ links, package: pkg }),
  });
  return (await json<Task[]>(r)) ?? [];
}

/**
 * The add-links form's per-batch options; an empty object behaves like plain
 * addLinks. A matching Packagizer rule wins over priority, autoExtract and
 * comment unless `overrule` is set. `downloadPassword` is the hoster's
 * password, `password` the archive's.
 */
export interface AddLinksOptions {
  package?: string;
  origin?: string;
  /** The clipboard watch sends the links by itself, so some may come back held. */
  clipboard?: boolean;
  dir?: string;
  password?: string;
  downloadPassword?: string;
  comment?: string;
  /** The id of the category the batch is filed under. A rule naming another wins. */
  category?: string;
  priority?: number;
  autoExtract?: boolean;
  overrule?: boolean;
}

/**
 * What a batch of links came to: the rows it created, the rows already listed
 * that its links were folded into, and the Filecrypt or Keeplinks pages the
 * server opens in the background, whose links arrive later.
 */
export interface LinkReport {
  tasks: Task[];
  listed: Task[];
  opening: string[];
  /** Links a clipboard watch sent that wait for the owner's confirmation. */
  held: string[];
}

/**
 * addLinksWithOptions is addLinks plus the per-batch fields, answered with
 * the whole report. An unusable destination refuses the whole batch with an
 * ApiError, which callers have to show to whoever typed the path.
 */
export async function addLinksWithOptions(
  links: string,
  opts: AddLinksOptions,
  base = '/api',
): Promise<LinkReport> {
  const r = await fetch(`${base}/links`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ links, ...opts, report: true }),
  });
  const body = await json<Pick<LinkReport, 'tasks' | 'listed'> & Partial<LinkReport> | Task[]>(r);
  // A peer on an older build answers with the bare list, or with a report
  // that has no pages being opened or no links held.
  if (Array.isArray(body)) return { tasks: body, listed: [], opening: [], held: [] };
  return { ...body, opening: body.opening ?? [], held: body.held ?? [] };
}

/**
 * What a start did, mirroring app.StartResult, so the UI can explain why
 * nothing started: a halted queue, a filter holding the tasks, or ids that
 * matched nothing.
 */
export interface StartResult {
  started: number;
  skipped: number;
  /** Passed over because their own switch is off. */
  disabled?: number;
  /** The queue was taken off a halt the user had set by hand. */
  released: boolean;
  /** A schedule window is holding the queue; the tasks are queued and waiting. */
  blocked: boolean;
  /** Offline links and links already in the list waiting on an answer, in
   *  which case nothing moved. Others is how many links start whatever the
   *  answers are. */
  askOffline?: number;
  askDupes?: number;
  others?: number;
  /** Links kept in the link collector, and taken out of the list, by kind. */
  offlineLeft?: number;
  offlineRemoved?: number;
  dupesLeft?: number;
  dupesRemoved?: number;
}

/**
 * What a start does with the offline links and the links already in the list
 * among it: offer to ask whoever pressed Start, or give their answers. Without
 * an answer the instance follows its setting as for a start nobody watches.
 */
export type StartChoice =
  | { offline: 'ask'; dupes: 'ask' }
  | { offline?: 'include' | 'exclude'; dupes?: 'include' | 'exclude'; remember: boolean };

// startTasks moves collected tasks into the download queue (empty = start all).
export const startTasks = async (ids: string[], base = '/api', choice?: StartChoice): Promise<StartResult> => {
  const r = await fetch(`${base}/tasks/start`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids, ...choice }),
  });
  // An older instance answers 204 with no body.
  return (
    (await json<StartResult>(r)) ?? { started: ids.length, skipped: 0, released: false, blocked: false }
  );
};

// setPackage moves tasks into a package (empty name = ungrouped).
export const setPackage = (ids: string[], pkg: string, base = '/api') =>
  fetch(`${base}/tasks/package`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids, package: pkg }),
  });

/**
 * renamePackage gives the package these tasks are in a new name. A folder named
 * after the package is renamed with it, files and running downloads included
 * (app.RenamePackage). A name that is empty or holds a separator, a package
 * being unpacked or recording a live stream, a folder name already taken and a
 * folder that cannot be renamed are refused with the reason.
 */
export const renamePackage = async (ids: string[], name: string, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/package/rename`, { ids, name })));

/**
 * restartTasks re-runs the named tasks from scratch, whatever their state
 * (empty ids = all failed).
 * `reasons` narrows that to the named causes, '' being the unclassified group;
 * with ids as well, the server intersects the two.
 */
export const restartTasks = (ids: string[], base = '/api', reasons?: Reason[]) =>
  fetch(`${base}/tasks/restart`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    // Omitted when empty, so an older instance sees the body it expects.
    body: JSON.stringify(reasons && reasons.length > 0 ? { ids, reasons } : { ids }),
  });

/** A file of a download's name already in its folder (core.Conflict). */
export interface FileConflict {
  path: string;
  size: number;
  modified: string;
  /** The name the download gets if both are kept, absent when every numbered name is taken. */
  bothName?: string;
}

/** Which version of a file in a download's way stays (app.KeepExisting and its siblings). */
export type ConflictAnswer = 'existing' | 'new' | 'both';

export const resolveConflict = async (id: string, keep: ConflictAnswer, base = '/api') =>
  ok(await post(`${base}/tasks/${encodeURIComponent(id)}/conflict`, { keep }));

export const pause = (id: string, base = '/api') =>
  fetch(`${base}/tasks/${encodeURIComponent(id)}/pause`, { method: 'POST' });
export const resume = (id: string, base = '/api') =>
  fetch(`${base}/tasks/${encodeURIComponent(id)}/resume`, { method: 'POST' });
// remove drops a task from the list; withFiles also deletes what was downloaded.
export const remove = (id: string, base = '/api', withFiles = false) =>
  fetch(`${base}/tasks/${encodeURIComponent(id)}${withFiles ? '?files=1' : ''}`, { method: 'DELETE' });

// recheckTasks re-resolves collected links and refreshes their online state
// (empty = every collected link).
export const recheckTasks = (ids: string[], base = '/api') =>
  post(`${base}/tasks/recheck`, { ids });

/**
 * ExtractJob is one unpacking. `status` is an open string for the same reason
 * as Reason. `taskId` is the volume the job started on, which for a
 * multi-volume set is the first part.
 */
export interface ExtractJob {
  id: string;
  taskId: string;
  name: string;
  dir: string;
  package?: string;
  status: string;
  /** The file open right now, which at depth is one found inside the output. */
  archive?: string;
  depth?: number;
  files: number;
  bytes: number;
  /** How far through the archive open now the job is, against what its
   *  headers say it holds. `size` is absent when the format does not say. */
  unpacked?: number;
  size?: number;
  volumes: number;
  /** The task of every file in the set, in reading order. A peer on an older
   *  build sends none, and then only `taskId` is known. */
  parts?: string[];
  nested?: number;
  error?: string;
  /** `error` as a code, as on Task. */
  errorCode?: string;
  errorParams?: Record<string, string>;
  /** The failure was a missing password, which is the one with an obvious remedy. */
  password?: boolean;
  /** A waiting job that waits for a media server's stream to end rather than
   *  for its turn. */
  held?: boolean;
  queuedAt: string;
  startedAt?: string;
  endedAt?: string;
}

export async function fetchExtractJobs(base = '/api'): Promise<ExtractJob[]> {
  return (await json<ExtractJob[]>(await fetch(`${base}/extract`))) ?? [];
}

/**
 * startExtraction unpacks finished downloads now, whatever the unpacking
 * switch says. When some rows are refused the server answers 207; the refusal
 * is thrown while the started jobs show up on the stream as usual.
 */
export async function startExtraction(ids: string[], base = '/api'): Promise<ExtractJob[]> {
  const r = await fetch(`${base}/extract/start`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ids }),
  });
  if (r.status === 207) {
    const p = (await r.json()) as { refused?: string };
    throw new ApiError(p.refused || String(r.status));
  }
  return (await json<ExtractJob[]>(r)) ?? [];
}

// abortExtraction stops one unpacking and removes its half-written output. It
// throws when the job has already finished, so the button does not look dead.
export async function abortExtraction(id: string, base = '/api'): Promise<void> {
  const r = await post(`${base}/extract/${encodeURIComponent(id)}/abort`, {});
  if (!r.ok) throw new ApiError((await r.text()).trim() || String(r.status));
}

// setPriority lifts or drops tasks in the wait queue (-2..2, higher runs first).
export const setPriority = (ids: string[], priority: number, base = '/api') =>
  post(`${base}/tasks/priority`, { ids, priority });

// moveTasks reorders the queue by hand.
export const moveTasks = (ids: string[], where: 'top' | 'bottom', base = '/api') =>
  post(`${base}/tasks/move`, { ids, where });

/**
 * The per-task overrides the properties panel sends. The server leaves any
 * field it was not sent alone, so a panel editing many rows sends only what
 * changed; an empty string clears. For `autoExtract`, `null` means inherit
 * the global switch, and unlike `undefined` it survives JSON.stringify.
 */
export interface TaskOptionsPatch {
  name?: string;
  dir?: string;
  extractDir?: string;
  password?: string;
  /** The hoster's password; `password` is the archive password. */
  downloadPassword?: string;
  comment?: string;
  priority?: number;
  /** 0 removes the override and hands the count back to the rule and the
   *  global setting, so send it only when the user typed it. */
  chunks?: number;
  autoExtract?: boolean | null;
  /** A video row's pick, a height cap or a track, or an audio row's, a format
   *  or a track (see VariantPicker.tsx). '' means no opinion, so send it only
   *  when a picker changed. */
  variantQuality?: string;
  /** The audio row's bitrate beside a format it is converted to. '' leaves
   *  it to the track or to ffmpeg's default. */
  audioBitrate?: string;
  /** The backend to pin these tasks to, an id from fetchPinChoices. '' takes
   *  the pin off, so send it only when the dropdown changed. */
  resolver?: string;
}

// setTaskOptions applies per-task overrides; omitted fields stay as they are.
export const setTaskOptions = (ids: string[], opts: TaskOptionsPatch, base = '/api') =>
  post(`${base}/tasks/options`, { ids, ...opts });

/** One backend a selection can be pinned to (app.PinChoice). */
export interface PinChoice {
  id: string;
  /** A debrid service's own name; the others are named by resolverLabel. */
  label?: string;
}

/** fetchPinChoices lists the backends every one of `ids` can be pinned to, best first. */
export async function fetchPinChoices(ids: string[], base = '/api'): Promise<PinChoice[]> {
  return (await json<PinChoice[] | null>(await post(`${base}/tasks/backends`, { ids }))) ?? [];
}

// Operations on a whole selection go out as one request, since a route per id
// would turn a hundred rows into a hundred store writes and broadcasts. They
// answer with the ids touched. Everything under /api/tasks/ is forwarded to a
// peer, so these take a base.

/**
 * setEnabled enables or disables a selection of links. On a peer, enabling
 * also releases Hold, which an older build keeps apart from the switch; this
 * build takes that call as one more enable.
 */
export async function setEnabled(ids: string[], enabled: boolean, base = '/api'): Promise<BulkResult> {
  const done = await json<BulkResult>(await ok(await post(`${base}/tasks/enabled`, { ids, enabled })));
  if (enabled && base !== '/api') await post(`${base}/tasks/hold`, { ids, hold: false }).catch(() => undefined);
  return done;
}

/** setCategory files a selection under a category by its id, or under none for ''. */
export const setCategory = async (ids: string[], category: string, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/category`, { ids, category })));

/** setForced marks a selection to run ahead of the concurrency limits. */
export const setForced = async (ids: string[], forced: boolean, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/force`, { ids, forced })));

/** pauseTasks pauses the running and waiting links of a selection and leaves the rest alone. */
export const pauseTasks = async (ids: string[], base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/pause`, { ids })));

/** resumeTasks puts the paused links of a selection back in the wait queue. */
export const resumeTasks = async (ids: string[], base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/resume`, { ids })));

/** stopSeeding ends the seeding of the finished torrents of a selection, also across a restart. */
export const stopSeeding = async (ids: string[], base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/seeding/stop`, { ids })));

/** startSeeding seeds the stopped torrents of a selection again, to the seeding targets counted from now. */
export const startSeeding = async (ids: string[], base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/seeding/start`, { ids })));

/**
 * What a removal deletes from disk: `archives` those that were unpacked, while
 * what they held stays, and `files` everything that was downloaded or unpacked.
 */
export type Erase = 'nothing' | 'archives' | 'files';

const eraseFlags = (erase: Erase) => ({ archives: erase === 'archives', files: erase === 'files' });

/** deleteTasks removes a selection from the list, with what `erase` says of its files. */
export const deleteTasks = async (ids: string[], erase: Erase = 'nothing', base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/delete`, { ids, ...eraseFlags(erase) })));

/** DiskWeight is how much a removal with files erases, and how much of it is archives already unpacked. */
export interface DiskWeight {
  files: number;
  bytes: number;
  archives: number;
  archiveBytes: number;
}

/**
 * diskWeight asks what removing a selection with its files would erase, which
 * only the server can see: the files may have been moved or deleted by hand,
 * and some may belong to another download as well.
 */
export const diskWeight = async (ids: string[], base = '/api') =>
  json<DiskWeight>(await ok(await post(`${base}/tasks/disk-weight`, { ids })));

/**
 * undoDelete puts back the rows one removal took. An expired or spent token
 * restores nothing without an error; the returned count says what happened.
 */
export const undoDelete = async (token: string, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/undo-delete`, { token })));

// The cleanup routes are not forwarded to peers, so they take no base.

/** cleanupPreview reports which tasks a class would take, so the confirmation can list them. */
export const cleanupPreview = async (cls: CleanupClass) =>
  json<BulkResult>(await ok(await fetch(`/api/cleanup/${encodeURIComponent(cls)}`)));

/**
 * runCleanup removes everything in a class, as long as it still selects what the
 * preview with this digest showed. Otherwise it fails with the code
 * cleanupChanged and removes nothing.
 */
export const runCleanup = async (cls: CleanupClass, digest: string, erase: Erase = 'nothing') =>
  json<BulkResult>(await ok(await post(`/api/cleanup/${encodeURIComponent(cls)}`, { digest, ...eraseFlags(erase) })));

/**
 * fetchSkipped lists the links that were folded into one already in the list,
 * oldest first, so a link that vanished on paste has an explanation.
 */
export async function fetchSkipped(): Promise<SkippedLink[]> {
  return (await json<SkippedLink[]>(await fetch('/api/collector/skipped'))) ?? [];
}

/** clearSkipped empties that trace. */
export const clearSkipped = () => fetch('/api/collector/skipped', { method: 'DELETE' });

/**
 * uploadContainer sends a .txt/.dlc/.ccf/.rsdf/.nzb file. A link list, RSDF,
 * CCF or DLC comes back staged in `created`. An .nzb goes to a Usenet-capable
 * account and its files arrive later over the websocket, which the caller has
 * to say rather than report "0 links added". A file that does not open throws
 * the server's sentence with the code containerUnreadable.
 */
export async function uploadContainer(file: File, pkg = ''): Promise<ContainerResult> {
  const form = new FormData();
  form.append('file', file);
  if (pkg) form.append('package', pkg);
  // No Content-Type header: the browser has to set the multipart boundary.
  return json<ContainerResult>(await fetch('/api/containers', { method: 'POST', body: form }));
}

/** The preview POST /api/torrents/parse returns: the file tree, with the files
 *  the file selection on the Torrents page chooses selected, and the `uri`
 *  stageTorrent needs. Nothing is staged yet. */
export interface TorrentTree {
  uri: string;
  infoHash: string;
  name: string;
  private: boolean;
  totalSize: number;
  pieceLength: number;
  pieces: number;
  files: TorrentFile[];
  trackers: string[];
  droppedTrackers: number;
}

/** parseTorrentUpload sends a .torrent file and gets back its file tree. A
 *  failure throws the server's sentence. */
export async function parseTorrentUpload(file: File): Promise<TorrentTree> {
  const form = new FormData();
  form.append('file', file);
  return json<TorrentTree>(await fetch('/api/torrents/parse', { method: 'POST', body: form }));
}

/**
 * stageTorrent turns a parsed `uri` into a task. `selectedPaths` names the
 * files to keep; omitted, the torrent file selection chooses when the torrent
 * starts, which with none set keeps every file. The server parses `uri` again
 * and only narrows against the list, so an invented path has no effect.
 * Returns null when the mirror set folded it into an existing task, and a
 * task with `skipped` set when it was held back.
 */
export async function stageTorrent(
  uri: string,
  pkg: string,
  selectedPaths?: string[],
): Promise<Task | null> {
  return json<Task | null>(
    await fetch('/api/torrents', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ uri, package: pkg, selectedPaths }),
    }),
  );
}

/** fetchOptions returns the choices the settings and cleanup menus offer. */
export async function fetchOptions(): Promise<ApiOptions> {
  return json<ApiOptions>(await fetch('/api/options'));
}

// GET /api/diskspace takes no base: a peer answers 403, so a row built from it
// always describes this machine's disks, and the shell strip only draws it
// while the scope is local.

/** One target folder as the server measured it. */
export interface DiskVolume {
  /** The folder the app would write into. It may not exist yet, and for a path
   *  template it is the fixed head of that template. */
  dir: string;
  /**
   * The folder the figures describe: `dir`, or the nearest existing folder
   * above it. When a mount did not come up this is the volume root of another
   * disk, so show it whenever it differs from `dir`.
   */
  measured: string;
  /** Whether `dir` itself is a folder today. */
  exists: boolean;
  /** Whether this platform could be asked at all. When false, free, used and
   *  total are 0 and mean nothing, so draw no figure and no bar. */
  known: boolean;
  /** Bytes this process may still write here. 0 with `known` is a full volume
   *  and prints as "0 B", not through fmtBytes, which shows a dash for 0. */
  free: number;
  /** Bytes somebody's files occupy. */
  used: number;
  /** The volume's size. `free + used` can be less, because of a root reserve
   *  or a quota, so none of the three is derived from the other two. */
  total: number;
  /**
   * What the downloads still owed would add here, a floor since unknown sizes
   * add nothing. Never subtract it from `free`: a running transfer has usually
   * reserved its room already.
   */
  queued: number;
  /** How many downloads are aimed here, including those of unknown size. */
  tasks: number;
  /** Why this folder is listed: 'downloads' | 'category' | 'work' | 'task'. */
  role: string;
}

export interface DiskReport {
  /** One row per folder, not per disk. Two folders on one volume repeat its
   *  figures, so never sum `free` across rows. */
  volumes: DiskVolume[];
  /** Destinations outside the configured folders were cut to keep the route
   *  cheap. Configured folders are always present. */
  truncated: boolean;
  /** When the reading was taken. It is cached for a few seconds, so the UI
   *  should not present it as a live gauge. */
  sampledAt: string;
}

export async function fetchDiskSpace(): Promise<DiskReport> {
  return json<DiskReport>(await fetch('/api/diskspace'));
}

/**
 * What one part of this instance is doing. Open, because a newer server may
 * send a state this build has no word for; lookups render an unknown one as
 * its raw id. "unused" and "unknown" are not faults and never make `status`
 * worse than ok.
 */
export type HealthState = 'ok' | 'degraded' | 'failed' | 'unused' | 'unknown' | (string & {});

export interface HealthSubsystem {
  /** A stable id the UI translates: store, queue, disk, ytdlp, accounts,
   *  feeds, relay, captcha. */
  id: string;
  state: HealthState;
  /** The failing service's own words, shown beside the translated state. */
  detail?: string;
  /** The id of a remedy sentence (health.remedy.<id>). */
  remedy?: string;
  /** The log source with this part's lines, on a degraded or failed part that writes to the log. */
  log?: string;
  /** When this row last changed state, RFC3339. Absent until a state has been
   *  seen twice, since the first reading cannot know when it started. */
  since?: string;
}

export interface HealthTaskCounts {
  running: number;
  waiting: number;
  paused: number;
  extracting: number;
  collected: number;
  /** Counted across the states above, so the buckets still add up to the list. */
  disabled: number;
  /** Rows with an error on them right now. A gauge, not a tally of failures:
   *  it falls when rows are cleared or trimmed. */
  failed: number;
  /** Counts by core.Waiting and core.Reason id, zero keys left out. Never
   *  null. The ids reuse the task.waiting.* and task.reason.* labels. */
  waitingBy: Record<string, number>;
  failedBy: Record<string, number>;
}

export interface HealthReport {
  /** The worst row, where "unused" and "unknown" count as ok. */
  status: HealthState;
  version: string;
  deployment: string;
  startedAt: string;
  /** Computed against the server's clock, so a skewed browser clock cannot distort it. */
  uptimeSeconds: number;
  /** Every part, in a fixed order. Never null. */
  subsystems: HealthSubsystem[];
  tasks: HealthTaskCounts;
  /** GET /api/diskspace's rows verbatim, so both pages agree. Check `known`
   *  before drawing a figure. */
  volumes: DiskVolume[];
  halted: boolean;
  quiet: boolean;
  /** When the probed rows were taken. Shared for half a minute, so not live. */
  sampledAt: string;
}

/**
 * The detailed health readout. /api/health stays a two-field answer because
 * the container health check, the Click'n'Load bridge and the phone app's
 * discovery read it. No base: this describes this machine and a peer
 * answers 403.
 */
export async function fetchHealthReport(): Promise<HealthReport> {
  return json<HealthReport>(await fetch('/api/health/detail'));
}

export type VolumeCapAction = 'report' | 'pause' | 'throttle';

/**
 * One bucket of the volume curve. `key` is bucketed in the server's local
 * calendar ('YYYY-MM-DD' or 'YYYY-MM'). Do not pass it to `new Date()`, which
 * reads it as UTC midnight and shifts bars a day early west of Greenwich.
 */
export interface VolumeBucket {
  key: string;
  /** Announced size of everything that finished in this bucket. */
  bytes: number;
  /** How many downloads that was. */
  count: number;
  /** Downloads without a size. They add nothing to `bytes`, so this says
   *  whether the total understates itself. */
  unsized: number;
  /** Bytes per file host and per backend. Null for an empty map, as Go writes it. */
  byHost: Record<string, number> | null;
  byResolver: Record<string, number> | null;
}

/**
 * GET /api/stats/volume?span=, where the span is 'all' or a count of days or
 * months such as '45d' or '6m'.
 */
export interface VolumeCurve {
  /** Days up to 92 days, months beyond; the server decides from the span's length. */
  unit: 'day' | 'month';
  /** Newest last, gaps filled with a zero bucket. */
  buckets: VolumeBucket[];
  /** The zone the server bucketed by, so the chart can say whose calendar it is. */
  timeZone: string;
  /** The oldest finish time the history still holds; before it nothing is recorded. */
  oldest?: string;
  /** The history is at settings.historyMax, so the oldest months have been cut. */
  trimmed: boolean;
}

/** GET /api/stats/volume/usage, and the payload of the 'volume' websocket kind. */
export interface VolumeUsage {
  /** Bytes finished since periodStart. Moves when a download finishes, never
   *  while one runs. */
  used: number;
  /** 0 means no cap is set; `reached` is then always false. */
  cap: number;
  action: VolumeCapAction;
  throttle: number;
  periodStart: string;
  periodEnd: string;
  reached: boolean;
}

export async function fetchVolumeCurve(span: string): Promise<VolumeCurve> {
  return json<VolumeCurve>(await fetch(`/api/stats/volume?span=${encodeURIComponent(span)}`));
}

export async function fetchVolumeUsage(): Promise<VolumeUsage> {
  return json<VolumeUsage>(await fetch('/api/stats/volume/usage'));
}

/** One finished download as GET /api/history keeps it (store.HistoryEntry). */
export interface HistoryEntry {
  /** The task it was fetched as, which may have left the list long ago. */
  taskId: string;
  url: string;
  name: string;
  package?: string;
  host?: string;
  resolver?: string;
  size: number;
  createdAt: string;
  finishedAt: string;
  /** How unpacking the file's archive ended, absent when nothing was unpacked. */
  unpack?: 'done' | 'error' | 'password';
  checksum?: 'ok' | 'failed';
  removed?: boolean;
}

/** GET /api/history: the newest `limit` finished downloads, newest first. */
export async function fetchHistory(limit: number): Promise<HistoryEntry[]> {
  return json<HistoryEntry[]>(await fetch(`/api/history?limit=${limit}`));
}

/** One of the torrents sending most right now (app.TorrentUploader). */
export interface TorrentUploader {
  id: string;
  name: string;
  uploadSpeed: number;
  ratio: number;
  /** Seconds until its first seeding target at this rate, -1 with no target. */
  secondsLeft: number;
}

/** What the torrent engine is doing and has moved (app.TorrentOverview). */
export interface TorrentOverview {
  /** Whether there is or ever was a torrent here; without one the card is left out. */
  any: boolean;
  leeching: number;
  seeding: number;
  downloadSpeed: number;
  uploadSpeed: number;
  downloadedToday: number;
  uploadedToday: number;
  downloaded: number;
  uploaded: number;
  ratio: number;
  /** Go marshals an empty slice as null. */
  top: TorrentUploader[] | null;
  /** The network interface the torrent settings tie torrents to, absent for any. */
  interface?: string;
  /** That interface is missing or down, so every torrent of the torrent engine waits. */
  interfaceDown?: boolean;
  /** Torrents go through the built-in VPN. */
  vpn?: boolean;
  /** Its tunnel is down, so every torrent waits until it is back. */
  vpnDown?: boolean;
}

export async function fetchTorrentOverview(): Promise<TorrentOverview> {
  return json<TorrentOverview>(await fetch('/api/stats/torrents'));
}

export async function fetchQueue(base = '/api'): Promise<QueueState> {
  return json<QueueState>(await fetch(`${base}/queue`));
}

/**
 * Whether the timetable is set aside, the part of GET /api/schedule's answer
 * that the suspend routes change. `suspendedUntil` is absent while it waits to
 * be lifted by hand.
 */
export interface ScheduleSuspension {
  suspended: boolean;
  suspendedUntil?: string;
}

/**
 * fetchScheduleSuspension reads the timetable's answer for its suspension and
 * for how many schedules there are to suspend.
 */
export async function fetchScheduleSuspension(): Promise<ScheduleSuspension & { schedules: number }> {
  const s = await json<ScheduleSuspension & { entries: unknown[] | null }>(await fetch('/api/schedule'));
  return { suspended: s.suspended, suspendedUntil: s.suspendedUntil, schedules: s.entries?.length ?? 0 };
}

/**
 * suspendSchedule sets every schedule aside and leaves the rows as they are:
 * for `minutes` on the server's clock, until an instant, or with neither until
 * resumeSchedule. It answers with the whole ScheduleState, which carries the
 * suspension.
 */
export async function suspendSchedule(span: { minutes: number } | { until: string } | null): Promise<ScheduleSuspension> {
  const r = await fetch('/api/schedule/suspend', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(span ?? {}),
  });
  return json<ScheduleSuspension>(r);
}

/** resumeSchedule lets the schedules apply again at once. */
export async function resumeSchedule(): Promise<ScheduleSuspension> {
  return json<ScheduleSuspension>(await fetch('/api/schedule/suspend', { method: 'DELETE' }));
}

/** setQueue toggles the master switch and/or arms the stop mark. */
export async function setQueue(
  patch: { halted?: boolean; stopMark?: string; quiet?: boolean },
  base = '/api',
): Promise<QueueState> {
  return json<QueueState>(await post(`${base}/queue`, patch));
}

// The queue belongs to the task list it orders, so these routes are forwarded
// to a peer along with the list and take a base.

/**
 * Who a queue action is about. `package` reaches rows a filter hides, so a
 * package moves as a whole. `all` has to be asked for: the server refuses a
 * request that names nothing.
 */
export interface QueueSelection {
  ids?: string[];
  package?: string;
  all?: boolean;
}

/** The four steps the manual order understands. Anything finer is a drag. */
export type QueueMove = 'top' | 'up' | 'down' | 'bottom';

/** One of the seven priorities. The id is translated as `priority.<id>`. */
export interface PriorityChoice {
  id: string;
  value: number;
}

// The priority ladder is fetched once per session and shared, so the context
// menu and the properties panel offer the same steps.
let prioritiesOnce: Promise<PriorityChoice[]> | null = null;

export function priorityChoices(): Promise<PriorityChoice[]> {
  if (!prioritiesOnce) prioritiesOnce = fetchPriorities();
  return prioritiesOnce.then(
    (p) => p,
    (e) => {
      prioritiesOnce = null; // a failed load must not poison the next attempt
      throw e;
    },
  );
}

/** What the figures under the list say. `eta` is seconds, null when nothing is moving. */
export interface QueueCounters {
  files: number;
  disabled: number;
  running: number;
  remaining: number;
  speed: number;
  eta: number | null;
  /** Challenges waiting for an answer, as many as /api/captcha lists. */
  captchas: number;
}

/**
 * What stopping every transfer now would throw away. `unknown` counts
 * transfers nobody has asked about resuming, which need a different sentence
 * from a known loss.
 */
export interface StopCost {
  running: number;
  losing: string[];
  bytes: number;
  unknown: number;
  unknownBytes: number;
}

/** What the hard stop answers with: what it stopped, and the switch it left behind. */
export interface StopResult {
  ids: string[];
  count: number;
  queue: QueueState;
}

/** queueMove changes where a selection or a whole package sits in the wait order. */
export const queueMove = async (sel: QueueSelection, where: QueueMove, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/queue/move`, { ...sel, where })));

/**
 * reorderTasks writes the drag-and-drop order for one band, the tasks sharing
 * `priority` and `forced`; the server refuses a list that mixes bands. `ids`
 * may be a subset, read as "these tasks, in this order, in the slots they
 * already hold".
 */
export const reorderTasks = async (ids: string[], base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/tasks/reorder`, { ids })));

/** queuePriority puts a selection at one of the seven. */
export const queuePriority = async (sel: QueueSelection, priority: number, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/queue/priority`, { ...sel, priority })));

/** queueForce starts a selection now: front of the queue, switched on, released. */
export const queueForce = async (sel: QueueSelection, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/queue/force`, sel)));

/** queueEnabled is the bulk switch: a selection, a package, or `all` disabled links. */
export const queueEnabled = async (sel: QueueSelection, enabled: boolean, base = '/api') =>
  json<BulkResult>(await ok(await post(`${base}/queue/enabled`, { ...sel, enabled })));

/** fetchPriorities is the menu's source of truth, so it cannot offer a value the server clamps away. */
export const fetchPriorities = async (base = '/api') =>
  json<PriorityChoice[]>(await fetch(`${base}/queue/priorities`));

export const fetchCounters = async (base = '/api') =>
  json<QueueCounters>(await fetch(`${base}/queue/counters`));

/** fetchStopCost weighs the hard stop and stops nothing. */
export const fetchStopCost = async (base = '/api') =>
  json<StopCost>(await fetch(`${base}/queue/stop`));

/** stopAll stops every transfer in flight and halts the queue behind them. */
export const stopAll = async (base = '/api') =>
  json<StopResult>(await ok(await post(`${base}/queue/stop`, {})));

export async function fetchSettings(): Promise<Settings> {
  return json<Settings>(await fetch('/api/settings'));
}

/**
 * patchSettings updates only the named top-level fields, so a concurrent edit
 * to another field survives. A named object field such as reconnect is still
 * replaced whole. With keepalive the request outlives a closing tab, for a
 * body within the 64 KiB the fetch spec allows.
 */
export async function patchSettings(patch: Partial<Settings>, keepalive = false): Promise<Settings> {
  const body = JSON.stringify(patch);
  const r = await fetch('/api/settings', {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body,
    keepalive: keepalive && body.length <= 64 << 10,
  });
  return json<Settings>(r);
}

export async function fetchAccounts(): Promise<Account[]> {
  return (await json<Account[]>(await fetch('/api/accounts'))) ?? [];
}

// fetchAccountCatalogue lists every service a credential can be stored for,
// configured or not.
export async function fetchAccountCatalogue(): Promise<CatalogueService[]> {
  return (await json<CatalogueService[]>(await fetch('/api/accounts/catalogue'))) ?? [];
}

// verifyAccountCredential checks a credential against its service without
// storing it, so a typo shows before it is saved.
export async function verifyAccountCredential(
  service: string,
  account: string,
  cred: AccountCredential,
): Promise<VerifyResult> {
  return json<VerifyResult>(await post('/api/accounts/verify', { service, account, ...cred }));
}

// saveAccountCredential stores one account's credential.
export async function saveAccountCredential(service: string, account: string, cred: AccountCredential): Promise<void> {
  await ok(await post('/api/accounts', { service, account, ...cred }));
}

// removeAccountCredential clears one account's credential: the server reads an
// empty credential as a delete.
export async function removeAccountCredential(service: string, account: string): Promise<void> {
  await ok(await post('/api/accounts', { service, account }));
}

/** forgetServerKey drops the SSH key remembered for the server of an own-server login. */
export async function forgetServerKey(account: string): Promise<void> {
  await ok(await post('/api/accounts/forget-key', { account }));
}

export async function setAccountLabel(service: string, account: string, label: string): Promise<void> {
  await ok(await post('/api/accounts/label', { service, account, label }));
}

// setAccountEnabled switches an account off as if its credential were missing.
export async function setAccountEnabled(service: string, account: string, enabled: boolean): Promise<void> {
  await ok(await post('/api/accounts/enabled', { service, account, enabled }));
}

// testAccount re-checks a stored account, the per-row "Refresh".
export async function testAccount(service: string, account: string): Promise<Account> {
  return json<Account>(await post('/api/accounts/test', { service, account }));
}

// The end-of-queue action runs after a cancellable countdown once the queue has
// nothing enabled left to do. Its configuration is Settings.idleAction; the
// routes below report the live state and cancel a countdown.

/**
 * The program the "command" end-of-queue action runs. A program and its
 * arguments, not a shell line, so pipes and redirects belong in a script.
 * Stored values come back masked as '********' because the diagnostics bundle
 * is built from the same document. Send the mask back to keep what is stored,
 * a new string to replace it, an empty one to clear it.
 */
export interface IdleCommandSpec {
  program: string;
  args?: string[];
  timeoutSeconds: number;
}

/** settings.Settings.IdleAction on the wire. */
export interface IdleActionConfig {
  /** 'none' | 'pause' | 'quit' | 'command' | 'suspend', open for values a
   *  later build adds. */
  action: string;
  delaySeconds: number;
  command: IdleCommandSpec;
}

/**
 * What POST /api/idle-action/check answers. It resolves the stored command
 * without running it and answers 200 even when `problem` is set, so the page
 * can read the result.
 */
export interface IdleCommandCheck {
  problem?: 'empty' | 'notFound' | 'notExecutable' | 'permission' | 'timeout' | 'exit' | 'notSupported';
  /** What the program name resolves to, by the same lookup the run uses. */
  resolvedPath?: string;
  /** The exact argument vector, resolved program first. */
  argv?: string[];
  /** 'container' or 'desktop', to pick between "not in this image" and "not
   *  on this machine". */
  deployment: string;
}

/**
 * What the last end-of-queue action did, and what POST /api/idle-action/run
 * answers. It does not survive a restart, so a 'quit' only ever leaves a
 * failed run behind.
 */
export interface IdleRun {
  action: string;
  /** RFC3339. */
  at: string;
  ok: boolean;
  /** Empty exactly when `ok` is true. A code, never a sentence - translate it. */
  problem?: string;
  exitCode?: number;
  /** The program's output, capped, with the stored command line removed. */
  output?: string;
  /** The program as configured, unmasked: this never goes into the diagnostics bundle. */
  program?: string;
}

/** GET /api/idle-action, also the answer to POST .../cancel so a cancel
 *  button can repaint from it. */
export interface IdleActionState {
  config: IdleActionConfig;
  /** Whether the queue has nothing enabled left to do, read fresh on every request. */
  idle: boolean;
  armed: boolean;
  /** Which action is armed. Absent when `armed` is false. */
  action?: string;
  /** When the action fires, RFC3339. An instant rather than a duration, so a
   *  reloaded or woken page draws the server's deadline. */
  fireAt?: string;
  /** What the last action did, absent until one has run since the process
   *  started. */
  lastRun?: IdleRun;
}

export async function fetchIdleAction(): Promise<IdleActionState> {
  return json<IdleActionState>(await fetch('/api/idle-action'));
}

/** cancelIdleAction calls off a countdown in progress, without disarming the
 *  feature for the next time the queue goes idle. */
export async function cancelIdleAction(): Promise<IdleActionState> {
  return json<IdleActionState>(await ok(await post('/api/idle-action/cancel', {})));
}

/** fetchIdleActions is the menu's source of truth, so it cannot offer an
 *  action this build does not implement. */
export async function fetchIdleActions(): Promise<string[]> {
  return (await json<string[]>(await fetch('/api/idle-action/actions'))) ?? [];
}

/** checkIdleCommand resolves the stored command and reports what it found,
 *  without running it. */
export async function checkIdleCommand(): Promise<IdleCommandCheck> {
  return json<IdleCommandCheck>(await ok(await post('/api/idle-action/check', {})));
}

/** runIdleCommand runs the stored command once, as the countdown would. The
 *  server answers 409 unless the configured action is 'command', so a test
 *  never quits the process or suspends the machine. */
export async function runIdleCommand(): Promise<IdleRun> {
  return json<IdleRun>(await ok(await post('/api/idle-action/run', {})));
}

/**
 * abortActivity calls off the running background work of one kind and answers
 * how many runs that was. Zero is normal: the run may have finished before the
 * button was pressed.
 */
export async function abortActivity(kind: string): Promise<number> {
  const r = await ok(await post(`/api/activity/${encodeURIComponent(kind)}/abort`, {}));
  return (await json<{ cancelled: number }>(r))?.cancelled ?? 0;
}

/** One resolver's identity and priority (resolver.Info). */
export interface ResolverInfo {
  id: string;
  prio: number;
  /** Set on the row of one of KnightLoader's own hoster clients, which the card leaves out. */
  ownHoster?: boolean;
}

/**
 * fetchResolverPriority is the order configured services are asked in, highest
 * first, after the hand-arranged order. With `host` it narrows to the chain
 * that host walks.
 */
export async function fetchResolverPriority(host?: string): Promise<ResolverInfo[]> {
  const q = host ? `?host=${encodeURIComponent(host)}` : '';
  return (await json<ResolverInfo[]>(await fetch(`/api/resolvers/priority${q}`))) ?? [];
}

/**
 * saveResolverPriority stores a hand-arranged order; an empty list restores
 * the automatic one. It answers with the server's re-read, since blanks and
 * repeats are dropped on the way in.
 */
export async function saveResolverPriority(order: string[]): Promise<ResolverInfo[]> {
  return (
    (await json<ResolverInfo[]>(
      await fetch('/api/resolvers/priority', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ order }),
      }),
    )) ?? []
  );
}

/** What one component's update came to; "skipped" is a copy that is not
 *  KnightLoader's to update, such as one on PATH. */
export type ComponentState = 'checking' | 'updated' | 'current' | 'skipped' | 'failed';

export interface ComponentResult {
  state: ComponentState;
  version?: string;
  /** English, because it names paths and program output. */
  detail?: string;
}

/** How far Update now has come, by component: "yt-dlp", "ffmpeg" and "deno". */
export interface ComponentUpdate {
  running: boolean;
  results?: Record<string, ComponentResult>;
}

/** Starts Update now, which asks after every component at once and fetches
 *  what is newer. A run under way is left to finish. */
export async function startComponentUpdate(): Promise<ComponentUpdate> {
  return json(await fetch('/api/components/update', { method: 'POST' }));
}

/** How far Update now has come. */
export async function fetchComponentUpdate(): Promise<ComponentUpdate> {
  return json(await fetch('/api/components/update'));
}

/** One qBittorrent version the settings can hold, with what is known about
 *  which trackers allow it. */
export interface QBittorrentVersion {
  version: string;
  libtorrent: string;
  /** The trackers whose public client list admits this version. */
  whitelists: string[];
  /** English, from the version table that ships with KnightLoader. */
  note: string;
}

/** The qBittorrent this instance runs. "fetching" counts the download in
 *  done and total, "failed" says why in detail, "torrentsOff" rests while the
 *  torrent function is off; "starting", "running" and "stopped" are the
 *  process's own states. */
export interface QBittorrentStatus {
  state: 'off' | 'torrentsOff' | 'fetching' | 'failed' | 'starting' | 'running' | 'stopped';
  /** The version running, once it answers. */
  version?: string;
  /** The version the settings hold, or the default. */
  chosen: string;
  default: string;
  versions: QBittorrentVersion[];
  done?: number;
  total?: number;
  restarts?: number;
  /** English, because it names paths and program output. */
  detail?: string;
}

export async function fetchQBittorrentStatus(): Promise<QBittorrentStatus> {
  return json(await fetch('/api/components/qbittorrent'));
}

/** A program ParleyPort brings along, as kit/components names it. */
export interface KitComponent {
  name: string;
  /** The release the build carries, or the release a fork builds on. */
  version: string;
  repoUrl: string;
}

/** Yggdrasil and age, each only where the build carries it. */
export async function fetchKitComponents(): Promise<KitComponent[]> {
  return json(await fetch('/api/components/kit'));
}

/** Fetches and starts the qBittorrent again after a try that failed. */
export async function restartQBittorrent(): Promise<QBittorrentStatus> {
  return json(await fetch('/api/components/qbittorrent/start', { method: 'POST' }));
}

/**
 * The instance-wide yt-dlp defaults, mirroring ytdlp.Options without Variant,
 * which is decided per task. Saved through Settings.ytdlp. Values are strings
 * because the menus come from ApiOptions. Which variant rows a host starts
 * with is a YtdlpHosterPreset. Every zero value keeps yt-dlp's plain
 * behaviour.
 */
export interface YtdlpOptions {
  /** 'best' | '4320p' | '2160p' | '1440p' | '1080p' | '720p' | '480p' |
   *  '360p' | 'custom'. Read only on a video row. */
  quality: string;
  /** yt-dlp's -f selector, used when quality is 'custom'. */
  customFormat: string;
  /** 'best' | 'mp4' | 'mkv' | 'webm': the container a video row without a
   *  format of its own prefers and is merged into. */
  videoFormat: string;
  /** The audio format ("mp3", "aac", "opus"), or "best". A source's own track
   *  in it is copied, and only a source without one is converted. Read only
   *  on an audio row. */
  audioFormat: string;
  /** yt-dlp's --sub-langs ("en,de"); empty defaults to "en". Read only on a
   *  subtitle row. */
  subtitleLangs: string;
  /** Also fetch auto-generated captions when no manual track exists. Read
   *  only on a subtitle row. */
  subtitleAuto: boolean;
  /** A playlist URL fetches every entry instead of only the linked one. */
  playlist: boolean;
  /** yt-dlp's -o template; empty uses "%(title)s.%(ext)s". The server
   *  sanitizes it against path traversal on save. */
  outputTemplate: string;
  /** yt-dlp's --audio-quality in kbit/s ("192"), or "". Only used when
   *  audioFormat transcodes. */
  audioBitrate: string;
  /** One spoken language, applied as a [language^=xx] filter inside the audio
   *  row's -f selector. "" passes no filter. */
  audioLang: string;
  /** Fail a subtitle row that wrote no file instead of settling it green. */
  subtitleStrict: boolean;
  /** Tag and sort an audio row as music. */
  music: boolean;
  embed: YtdlpEmbed;
  measure: YtdlpMeasure;
  live: YtdlpLive;
  /** Absent or empty for no SponsorBlock at all. */
  sponsorBlock?: YtdlpSponsorBlock | null;
}

/** yt-dlp's SponsorBlock categories, in the order they are offered. */
export const SPONSORBLOCK_CATEGORIES = [
  'sponsor',
  'intro',
  'outro',
  'selfpromo',
  'preview',
  'filler',
  'interaction',
  'music_offtopic',
  'hook',
  'poi_highlight',
  'chapter',
] as const;
export type SponsorBlockCategory = (typeof SPONSORBLOCK_CATEGORIES)[number];

/** Categories yt-dlp can only mark as a chapter, never cut. */
export const SPONSORBLOCK_MARK_ONLY: ReadonlySet<SponsorBlockCategory> = new Set(['poi_highlight', 'chapter']);

/** Which segments become --sponsorblock-remove and which --sponsorblock-mark.
 *  A Go nil slice arrives as null. */
export interface YtdlpSponsorBlock {
  remove: SponsorBlockCategory[] | null;
  mark: SponsorBlockCategory[] | null;
}

/** ytdlp.Embed: what gets written into the finished file rather than beside it. */
export interface YtdlpEmbed {
  metadata: boolean;
  thumbnail: boolean;
  chapters: boolean;
  /** Video rows only. */
  subs: boolean;
  splitChapters: boolean;
  /** Not a yt-dlp flag: KnightLoader writes the NFO itself. */
  nfo: boolean;
  /** Keeps a video row's streams as files of their own; false merges them into one. */
  separate: boolean;
}

/** Mirrors ytdlp.Measure: the ffprobe pass over a finished media file. */
export interface YtdlpMeasure {
  enabled: boolean;
  /** 1..100. Anything outside that, 0 included, is stored as 90. */
  shortPercent: number;
  failOnShort: boolean;
}

/** Mirrors ytdlp.Live: what a stream that has no end is allowed to do. */
export interface YtdlpLive {
  enabled: boolean;
  fromStart: boolean;
  /** Minutes of recording, 0 for no limit. */
  maxMinutes: number;
  /** MB, 0 for no limit. */
  maxMB: number;
}

/** The "Variante" row kinds a yt-dlp link stages, in creation order. A fixed
 *  set, so it is not fetched from /api/options. */
export const YTDLP_VARIANT_KINDS = ['video', 'audio', 'thumbnail', 'subtitle', 'description'] as const;
export type YtdlpVariantKind = (typeof YTDLP_VARIANT_KINDS)[number];

/**
 * Which "Variante" rows a host's links start with enabled, and the format and
 * quality the video and audio rows start on (ytdlp.HosterPreset). Read and
 * written one host at a time through /api/ytdlp/preset, outside the settings
 * draft.
 */
export interface YtdlpHosterPreset {
  variants: YtdlpVariantKind[];
  /** "best", or a container with its codec ("mp4 avc1"). Absent on a preset
   *  saved by an older server, which reads as "best". */
  videoFormat?: string;
  /** A height cap, the most a video row starts at. */
  quality: string;
  audioFormat: string;
  /** kbit/s the audio row starts nearest to, '' for its best track. */
  audioBitrate?: string;
}

export async function fetchHosterPreset(host: string, base = '/api'): Promise<YtdlpHosterPreset> {
  return json<YtdlpHosterPreset>(await fetch(`${base}/ytdlp/preset?host=${encodeURIComponent(host)}`));
}

export async function saveHosterPreset(host: string, preset: YtdlpHosterPreset, base = '/api'): Promise<void> {
  const r = await post(`${base}/ytdlp/preset`, { host, ...preset });
  if (!r.ok) throw new ApiError((await r.text()).trim() || String(r.status));
}

/**
 * The formats a host's preset offers (ytdlp.HostMenus): what the site is known
 * to serve and what probes of its links found, "best" first. With `known`
 * false nothing is known of the host and the lists are the full ones.
 */
export interface YtdlpHostMenus {
  videoFormats: string[];
  audioFormats: string[];
  known: boolean;
}

export async function fetchHosterFormats(host: string, base = '/api'): Promise<YtdlpHostMenus> {
  return json<YtdlpHostMenus>(await fetch(`${base}/ytdlp/formats?host=${encodeURIComponent(host)}`));
}

// Sites signed into through the browser (internal/sitelogin). An instance
// outside a container reads the session from the browsers on its computer,
// and the extension passes it on from any other. It never comes back: a
// site's row says who it signs in as and where from, nothing more.

export type SiteLoginStateName = 'signedOut' | 'signedIn' | 'expired' | 'unchecked';

/**
 * Where a session came from: read from a browser on this computer, passed on
 * by the extension, or from KnightLoader's own sign-in browser.
 */
export type SiteLoginSource = 'browser' | 'extension' | 'kl-browser' | '';

/** One site signed into through the browser: a row of the hoster accounts once added, a tile of their picker before. */
export interface SiteLogin {
  id: string;
  name: string;
  /** The site's own host, which its logo is drawn for. */
  host: string;
  loginUrl: string;
  /** The cookie domains a session is read from. */
  domains: string[];
  /** Further hosts its links come from, such as a short-link domain. */
  links?: string[];
  /** "always": the session goes with every link; "onNeed": only with one that asks for a sign-in. */
  use?: 'always' | 'onNeed';
  state: SiteLoginStateName;
  /** Who the session signs in as, where the site says. */
  account?: string;
  /** RFC 3339, where the cookies say when the session runs out. */
  expires?: string;
  source?: SiteLoginSource;
  /** The browser and profile a session was read from, or whose session the site turned down, such as "Firefox (default-release)". */
  browser?: string;
  /** Browsers on this computer whose sign-ins KnightLoader cannot read, such as Chrome on Windows. */
  unreadable: string[];
  /** Whether this instance reads the browsers on its computer; false in a container. */
  readsBrowsers: boolean;
  /** Whether the site has a row. One that was not added is offered in the picker, and its session is not used. */
  listed: boolean;
  /** Whether the extension in a browser of the group may read the site, so a sign-in there reaches this instance. */
  handsOver?: boolean;
}

export async function fetchSiteLogins(): Promise<SiteLogin[]> {
  return (await json<SiteLogin[]>(await fetch('/api/sitelogins'))) ?? [];
}

const siteLoginPath = (id: string, action: string) => `/api/sitelogins/${encodeURIComponent(id)}/${action}`;

export async function checkSiteLogin(id: string): Promise<SiteLogin> {
  return json<SiteLogin>(await post(siteLoginPath(id, 'check'), {}));
}

export async function removeSiteLogin(id: string): Promise<SiteLogin> {
  return json<SiteLogin>(await post(siteLoginPath(id, 'remove'), {}));
}

/** beginSiteLogin adds a site and waits for its sign-in. */
export async function beginSiteLogin(id: string): Promise<SiteLogin> {
  return json<SiteLogin>(await post(siteLoginPath(id, 'begin'), {}));
}

/** addSiteLogin gives a site its row, with the sign-in a browser here already holds. */
export async function addSiteLogin(id: string): Promise<SiteLogin> {
  return json<SiteLogin>(await post(siteLoginPath(id, 'add'), {}));
}

// The sign-in browser (internal/signinbrowser): a browser KnightLoader runs
// itself, which the user signs in to a site with from this page.

/** Whether a browser is there to sign in with, and the site open in it. */
export interface SignInBrowserStatus {
  available: boolean;
  site: string;
}

export async function fetchSignInBrowser(): Promise<SignInBrowserStatus> {
  return json<SignInBrowserStatus>(await fetch('/api/signinbrowser'));
}

/** openSignInBrowser opens the sign-in browser on a site's login page, sized in CSS pixels. */
export async function openSignInBrowser(id: string, width: number, height: number, scale: number): Promise<SiteLogin> {
  return json<SiteLogin>(await post(`/api/signinbrowser/${encodeURIComponent(id)}/open`, { width, height, scale }));
}

/** closeSignInBrowser closes it, storing the session it holds, and answers how its site stands. */
export async function closeSignInBrowser(): Promise<SiteLogin | null> {
  const r = await post('/api/signinbrowser/close', {});
  return r.status === 204 ? null : json<SiteLogin>(r);
}

/** signInBrowserSocket streams the page: JPEG frames and its state down, the user's input up. */
export function signInBrowserSocket(): WebSocket {
  return new WebSocket(socketURL('/api/signinbrowser/stream'));
}

// Header profiles hold a user's own request headers for one origin: a session
// cookie, a Referer, Basic auth. Values are sealed in the credential store and
// never come back, so an editing form re-sends REDACTED_HEADER for every line it
// keeps; an empty value clears the header.

/** One stored header profile (hostheaders.Listing). Names only, never a value. */
export interface HeaderProfile {
  /** The name a Packagizer rule uses to route a link through this profile.
   *  Letters, digits and - _ or . only, at most 64 characters. */
  id: string;
  /** scheme://host:port with the port spelled out. Another port, scheme or
   *  subdomain is a different origin. */
  origin: string;
  /** The header names this profile holds, in net/http's capitalisation. */
  headers: string[];
}

/** One header line on the way in. */
export interface HeaderProfileLine {
  name: string;
  /** A new value replaces what is stored, REDACTED_HEADER keeps it, and an
   *  empty string clears that header. */
  value: string;
}

/** The placeholder a stored value is re-sent as, the same string
 *  accounts.Redacted uses. */
export const REDACTED_HEADER = '********';

/** fetchHeaderProfiles is every stored profile: origin and header names. */
export async function fetchHeaderProfiles(): Promise<HeaderProfile[]> {
  return (await json<HeaderProfile[]>(await fetch('/api/hostheaders'))) ?? [];
}

/** saveHeaderProfile stores or replaces the profile for one origin and answers
 *  the whole listing. An empty id edits the profile that origin already has;
 *  a new one has to be named. */
export async function saveHeaderProfile(
  origin: string,
  headers: HeaderProfileLine[],
  id = '',
): Promise<HeaderProfile[]> {
  return json<HeaderProfile[]>(await post('/api/hostheaders', { id, origin, headers }));
}

/** deleteHeaderProfile removes one profile. An unknown name answers 404. */
export async function deleteHeaderProfile(id: string): Promise<void> {
  await ok(await fetch(`/api/hostheaders/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

// A media hook is the address a drawer calls once a package has finished and
// its files are in place. The one header value it may carry is sealed in the
// credential store, so an editing form sends REDACTED_HEADER back for a value
// it keeps; empty clears it.

/**
 * One stored address: mediahook.Hook plus the read-only fields the listing
 * adds. There is no value field; `hasValue` is all this side learns.
 */
export interface MediaHook {
  /** The key a drawer points at (Category.notify). Letters, digits and - _ or
   *  . It never changes, or drawers would point at nothing. */
  id: string;
  name?: string;
  /** Absolute http or https address, host and port included. */
  url: string;
  /** 'GET' or 'POST', from /api/options.mediaHookMethods. */
  method: string;
  /** The one header sent with the call. Empty sends no extra header. */
  headerName?: string;
  /** Seconds to wait after a package finishes, so a batch becomes one call.
   *  0 calls as soon as the files are in place. */
  waitSeconds: number;
  /** Whether a header value is stored. Never the value. */
  hasValue: boolean;
  /** host[:port] the call resolves to, for the line that says where it goes. */
  host: string;
  /** The target is loopback or on a private range. Decided without a DNS
   *  lookup, so a host name reads as false. */
  private: boolean;
  /** Category ids pointing at this address. Never null. */
  usedBy: string[];
  /** The last call, test calls included. Memory only, so null after a restart. */
  last: MediaHookResult | null;
}

/** What one call did. `code` keys the sentence that says what to try next. */
export interface MediaHookResult {
  at: string;
  /** The package that armed the call, or the first of several by name. Absent
   *  for a test call. */
  package?: string;
  /** How many packages were folded into this one call. Absent or 1 means one. */
  packages?: number;
  test?: boolean;
  status?: number;
  durationMs: number;
  ok: boolean;
  /** 'dns'|'refused'|'timeout'|'tls'|'auth'|'notFound'|'method'|'redirect'|
   *  'server'|'proxy'|'unknown'. An unknown code falls back to
   *  settings.mediahook.problem.unknown with `error`. */
  code?: string;
  params?: Record<string, string | number>;
  error?: string;
}

/** One save. `headerValue`: a new value replaces, REDACTED_HEADER keeps,
 *  empty clears. */
export interface MediaHookSave {
  id: string;
  name?: string;
  url: string;
  method: string;
  headerName?: string;
  headerValue: string;
  waitSeconds: number;
}

/** fetchMediaHooks is every stored address in stored order, which is the
 *  order the Categories picker offers. */
/** fetchAfterDownload lists the ArrowLoop instances of the fortress with their
 *  jobs and how each category's last hand-over went. */
export async function fetchAfterDownload(): Promise<AfterDownloadState> {
  return json<AfterDownloadState>(await fetch('/api/afterdownload'));
}

/** fetchAfterDownloadDestinations lists where one ArrowLoop instance can copy to. */
export async function fetchAfterDownloadDestinations(member: string): Promise<AfterDownloadDestination[]> {
  return (await json<AfterDownloadDestination[]>(
    await fetch(`/api/afterdownload/engines/${encodeURIComponent(member)}/targets`),
  )) ?? [];
}

/** createAfterDownloadJob makes a job in ArrowLoop that starts from the
 *  category's folder, and answers its name. */
export async function createAfterDownloadJob(req: {
  category: string;
  member: string;
  name: string;
  target: string;
  mode: AfterDownloadMode;
}): Promise<string> {
  return (await json<{ job: string }>(await post('/api/afterdownload/jobs', req))).job;
}

export async function fetchMediaHooks(): Promise<MediaHook[]> {
  return (await json<MediaHook[]>(await fetch('/api/mediahooks'))) ?? [];
}

/** saveMediaHook stores or replaces one address and answers the whole listing. */
export async function saveMediaHook(h: MediaHookSave): Promise<MediaHook[]> {
  return json<MediaHook[]>(await post('/api/mediahooks', h));
}

/** deleteMediaHook removes one address and its sealed header value. Refused
 *  with 409 while a category still points at it. */
export async function deleteMediaHook(id: string): Promise<void> {
  await ok(await fetch(`/api/mediahooks/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** testMediaHook calls one stored address once and reports what came back. A
 *  failed call still answers 200, so read `ok` on the result. */
export async function testMediaHook(id: string): Promise<MediaHookResult> {
  return json<MediaHookResult>(await post(`/api/mediahooks/${encodeURIComponent(id)}/test`, {}));
}

// The media servers quiet mode watches. As with a media hook, the token is
// sealed on the server and an editing form sends REDACTED_HEADER back to keep it.

/** Quiet mode's second set of limits. 0 in a field leaves that one alone. */
export interface QuietLimits {
  speedLimit: number;
  maxConcurrent: number;
  /** The torrents' upload cap while the mode is on, in place of the Torrents page's. */
  uploadLimit: number;
}

/** The switches of quiet mode during playback; the servers are their own list. */
export interface PlaybackSettings {
  enabled: boolean;
  /** Leave out streams to a player on the server's own network. */
  ignoreLocal: boolean;
  /** How long a paused stream keeps counting; 0 lets go of it at once. */
  pausedMinutes: number;
  /** Keep the unpacking queue waiting while a stream counts. */
  holdExtraction: boolean;
}

export type PlaybackKind = 'plex' | 'jellyfin' | 'emby';

export interface PlaybackServer {
  /** Made up from the kind on the first save. */
  id: string;
  name?: string;
  kind: PlaybackKind;
  url: string;
  hasToken: boolean;
  host: string;
}

/** A question that got no usable answer, in the media hooks' codes plus 'format'. */
export interface PlaybackFailure {
  code: string;
  params?: Record<string, string | number>;
  error?: string;
}

export interface PlaybackStream {
  server: string;
  title: string;
  series?: string;
  user?: string;
  player?: string;
  paused: boolean;
  local: boolean;
  counts: boolean;
  /** Why it does not count: 'local' or 'paused'. */
  reason?: string;
}

export interface PlaybackStatus {
  enabled: boolean;
  active: boolean;
  since?: string;
  streams: PlaybackStream[];
  servers: { id: string; checkedAt: string; ok: boolean; failure?: PlaybackFailure }[];
}

export interface PlaybackView {
  status: PlaybackStatus;
  servers: PlaybackServer[];
  kinds: PlaybackKind[];
}

export interface PlaybackServerSave {
  /** Empty for a new server. */
  id: string;
  name: string;
  kind: PlaybackKind;
  url: string;
  /** A new token replaces, REDACTED_HEADER keeps, empty clears. */
  token: string;
}

export interface PlaybackCheck {
  ok: boolean;
  streams: PlaybackStream[];
  failure?: PlaybackFailure;
}

export async function fetchPlayback(): Promise<PlaybackView> {
  return json<PlaybackView>(await fetch('/api/playback'));
}

/** savePlaybackServer stores or replaces one server and answers the whole view. */
export async function savePlaybackServer(s: PlaybackServerSave): Promise<PlaybackView> {
  return json<PlaybackView>(await post('/api/playback/servers', s));
}

export async function deletePlaybackServer(id: string): Promise<void> {
  await ok(await fetch(`/api/playback/servers/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** testPlaybackServer asks one server once. A failed question still answers
 *  200, so read `ok`. */
export async function testPlaybackServer(id: string): Promise<PlaybackCheck> {
  return json<PlaybackCheck>(await post(`/api/playback/servers/${encodeURIComponent(id)}/test`, {}));
}

/** UsenetServer is one own Usenet server as settings.UsenetServer stores it. */
export interface UsenetServer {
  /** Empty on a server not saved yet; the server names it after its host. */
  id: string;
  host: string;
  /** 0 for the usual port: 563 with TLS, 119 without. */
  port: number;
  tls: boolean;
  connections: number;
  /** 0 is asked first; a higher level only for what the levels below lack. */
  level: number;
  /** 0 for no limit. */
  retentionDays: number;
  optional: boolean;
  enabled: boolean;
}

/** A listed server with the part of its login that may be shown. */
export interface UsenetServerRow extends UsenetServer {
  username: string;
  hasPassword: boolean;
}

/** One save or test. `password`: a new one replaces, REDACTED keeps. */
export interface UsenetServerSave extends UsenetServer {
  username: string;
  password: string;
}

export async function fetchUsenetServers(): Promise<UsenetServerRow[]> {
  return (await json<UsenetServerRow[]>(await fetch('/api/usenet/servers'))) ?? [];
}

/** saveUsenetServer stores or adds one server and answers the whole listing. */
export async function saveUsenetServer(s: UsenetServerSave): Promise<UsenetServerRow[]> {
  return json<UsenetServerRow[]>(await post('/api/usenet/servers', s));
}

export async function deleteUsenetServer(id: string): Promise<void> {
  await ok(await fetch(`/api/usenet/servers/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** testUsenetServer logs in as the form has it. A refused login still answers
 *  200, so read `ok`. */
export async function testUsenetServer(s: UsenetServerSave): Promise<{ ok: boolean; detail: string }> {
  return json<{ ok: boolean; detail: string }>(await post('/api/usenet/servers/test', s));
}

/** UsenetIndexer is one Newznab indexer as settings.UsenetIndexer stores it. */
export interface UsenetIndexer {
  id: string;
  name: string;
  url: string;
  enabled: boolean;
}

/** One indexer as the accounts page lists it: whether a key is stored, never the key. */
export interface UsenetIndexerRow extends UsenetIndexer {
  hasKey: boolean;
}

/** An indexer as the form saves or tests it. REDACTED_HEADER keeps the stored key. */
export interface UsenetIndexerSave extends UsenetIndexer {
  apiKey: string;
}

export async function fetchIndexers(): Promise<UsenetIndexerRow[]> {
  return (await json<UsenetIndexerRow[]>(await fetch('/api/usenet/indexers'))) ?? [];
}

/** saveIndexer stores or adds one indexer and answers the whole listing. */
export async function saveIndexer(x: UsenetIndexerSave): Promise<UsenetIndexerRow[]> {
  return json<UsenetIndexerRow[]>(await post('/api/usenet/indexers', x));
}

export async function deleteIndexer(id: string): Promise<void> {
  await ok(await fetch(`/api/usenet/indexers/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** testIndexer asks the indexer as the form has it. A refusal still answers 200. */
export async function testIndexer(x: UsenetIndexerSave): Promise<{ ok: boolean; detail: string }> {
  return json<{ ok: boolean; detail: string }>(await post('/api/usenet/indexers/test', x));
}

/** One release an indexer listed (newznab.Result). The id stands for its link. */
export interface IndexerResult {
  id: string;
  title: string;
  indexer: string;
  indexerId: string;
  size: number;
  published?: string;
  grabs?: number;
}

/** An indexer a search could not ask, with the newznab error code. */
export interface IndexerFailure {
  indexer: string;
  code: string;
  detail?: string;
}

export interface IndexerSearch {
  indexers: string[];
  results: IndexerResult[];
  failures: IndexerFailure[];
}

/** searchIndexers asks every switched-on indexer. Without text it only names them. */
export async function searchIndexers(q: string, params: Record<string, string> = {}): Promise<IndexerSearch> {
  const query = new URLSearchParams({ q, ...params });
  return json<IndexerSearch>(await fetch(`/api/usenet/search?${query}`));
}

/** addIndexerResult hands a result's .nzb to Usenet, as an uploaded one. */
export async function addIndexerResult(id: string, pkg = ''): Promise<ContainerSentToUsenet> {
  return json<ContainerSentToUsenet>(await post('/api/usenet/search/add', { id, package: pkg }));
}

/**
 * FeedStatus is one subscription as GET /api/feeds reports it. The health
 * table lives in memory, so while `lastPolledAt` is absent, `seeded` and
 * `remembered` are unknown and must not be drawn.
 */
export interface FeedStatus {
  url: string;
  /** Whether this address is being polled. False with `error` is a refused
   *  row; false without one is the moment at startup before the runner starts. */
  polling: boolean;
  /** RFC3339. Absent when no poll has run since the server started. */
  lastPolledAt?: string;
  /** Why the last poll produced nothing, or why the row is not polled at all. */
  error?: string;
  seeded: boolean;
  remembered: number;
}

/** Why a test fetch's entry would not be taken. */
export type FeedSkipReason = 'include' | 'exclude' | 'short' | 'long' | 'downloaded';

/** One entry of a test fetch, as a subscription would see it. */
export interface FeedTestEntry {
  title: string;
  /** What would be staged: the enclosure when the entry carries one. */
  link: string;
  /** Whether the row takes it. */
  matches: boolean;
  /** Seconds, 0 when the feed does not say. */
  duration?: number;
  /** Absent when the entry is taken. */
  reason?: FeedSkipReason;
}

/** FeedTest is what POST /api/feeds/test found. With `error` set, `entries`
 *  is an empty list rather than null. */
export interface FeedTest {
  title: string;
  entries: FeedTestEntry[];
  /** Entries in the whole document; `entries` above is only the first few. */
  total: number;
  /** How many of `total` the filter takes. Equals `total` with no filter. */
  matched: number;
  error?: string;
}

/** fetchFeeds is the status table under the subscription rows. */
export async function fetchFeeds(): Promise<FeedStatus[]> {
  return (await json<FeedStatus[]>(await ok(await fetch('/api/feeds')))) ?? [];
}

/**
 * testFeed fetches one subscription once and reports what is in it, staging
 * and remembering nothing, so the row's filters can be tried before saving. An
 * invalid row throws the server's 400 sentence; an unreadable feed comes back
 * with `error` set.
 */
export async function testFeed(row: FeedSubscription): Promise<FeedTest> {
  const r = await ok(await post('/api/feeds/test', row));
  return (await json<FeedTest>(r)) ?? { title: '', entries: [], total: 0, matched: 0 };
}

/** One feed a web page names. `label` is the page's own name for it. */
export interface FeedFound extends Partial<FeedSubscription> {
  label?: string;
}

/** A ready subscription for a pasted address. A YouTube channel comes as its
 *  feed, with the channel kind beside it for older videos. A web page that
 *  names several feeds lists them in `feeds`, the first as the row itself. */
export interface FeedResolved extends Partial<FeedSubscription> {
  channel?: Partial<FeedSubscription>;
  feeds?: FeedFound[];
}

/** What GET /api/feeds/opml answers: the file, and how many subscriptions
 *  had no feed address to put in it. */
export interface FeedExport {
  opml: string;
  exported: number;
  leftOut: number;
  hidden: number;
}

/** What POST /api/feeds/opml did. */
export interface FeedImport {
  added: number;
  duplicates: number;
  unusable: number;
  /** The rows as stored afterwards. */
  subscriptions: FeedSubscription[] | null;
}

export async function exportFeeds(): Promise<FeedExport> {
  return json<FeedExport>(await fetch('/api/feeds/opml'));
}

/** importFeeds adds the feeds of an OPML file the instance is not subscribed
 *  to yet. A file that is no OPML throws with the code opmlInvalid, one that
 *  names no feed with opmlEmpty, one that names too many with opmlTooMany. */
export async function importFeeds(opml: string): Promise<FeedImport> {
  return json<FeedImport>(await post('/api/feeds/opml', { opml }));
}

/** resolveFeed turns a pasted address into a subscription, or throws the
 *  server's sentence for what it could not find. */
export async function resolveFeed(url: string): Promise<FeedResolved> {
  return json<FeedResolved>(await post('/api/feeds/resolve', { url }));
}

// Hoster logins KnightLoader's own clients sign in with. One row per host,
// kept apart from /api/accounts because a login belongs to a hoster rather
// than to a service.

/** One host the "add a login" picker offers (hosterauth.Host). */
export interface HosterHost {
  id: string;
  label: string;
  /** The login is an API key or token alone, saved as the password. */
  key?: boolean;
}

/**
 * What the hoster made of a stored login. 'queued' means it has not answered
 * yet and must not read as a wrong password.
 */
export type HosterLoginStatus = 'queued' | 'active' | 'rejected' | 'off';

/** One stored native hoster login and its status - hosterauth.LoginState. Never the password. */
export interface HosterLogin {
  host: string;
  /** The hoster's own name, the host where the server knows none. */
  label: string;
  username: string;
  status: HosterLoginStatus;
  detail?: string;
  /** Names `detail`, so it can be translated. */
  code?: string;
  /** The user's own switch. `status` is what the hoster thinks of the login. */
  enabled: boolean;
  /** What the hoster says about the account, all optional because it may say
   *  nothing, which has to stay distinct from zero. */
  tier?: string;
  expiry?: string;
  trafficLeft?: number;
  trafficMax?: number;
  /** The hoster stated a remainder, including zero. Absent means it said nothing. */
  trafficKnown?: boolean;
  /** RFC3339, when a daily allowance comes back. */
  quotaReset?: string;
  /** The hoster takes the login again only with the one-time code of its
   *  second factor, which `code` says why. */
  askCode?: boolean;
  /** A refusal for another reason, which `code` names, that a code may
   *  still get past. */
  codeMayHelp?: boolean;
  /** The sign-in browser's id for the hoster's own sign-in page, for a login
   *  that can be signed in there, and whether it waits for that. */
  signInSite?: string;
  signInHere?: boolean;
}

/** fetchHosterHosts is the "add a login" picker's host list. */
export async function fetchHosterHosts(): Promise<HosterHost[]> {
  return (await json<HosterHost[]>(await fetch('/api/hosterauth/hosts'))) ?? [];
}

/** fetchHosterLogins is every stored native hoster login and its sync status. */
export async function fetchHosterLogins(): Promise<HosterLogin[]> {
  return (await json<HosterLogin[]>(await fetch('/api/hosterauth/logins'))) ?? [];
}

/**
 * saveHosterLogin stores (or updates) one host's native login and returns its
 * row. `code` is a second factor's one-time code, which the server signs in
 * with once and does not store.
 */
export async function saveHosterLogin(
  host: string,
  username: string,
  password: string,
  code?: string,
): Promise<HosterLogin> {
  return json<HosterLogin>(await post('/api/hosterauth/logins', { host, username, password, code }));
}

/** setHosterLoginEnabled takes a login out of use or puts it back,
 *  keeping the sealed credential so no password has to be retyped. */
export async function setHosterLoginEnabled(host: string, enabled: boolean): Promise<void> {
  await ok(await post('/api/hosterauth/logins/enabled', { host, enabled }));
}

/** removeHosterLogin clears one host's stored native login. */
export async function removeHosterLogin(host: string): Promise<void> {
  await ok(await post('/api/hosterauth/logins/remove', { host }));
}

// A captcha is a hoster or login gate asking a human something before a
// download can continue. CaptchaChallenge mirrors captcha.Challenge and
// CaptchaResolution mirrors app.CaptchaResolution.

export type CaptchaKind = 'image' | 'click' | 'widget' | 'unsupported' | 'password' | 'browser';

/** The payload for 'image' and 'click'; the kind alone decides between a
 *  text box and a click surface. */
export interface CaptchaImagePayload {
  /** Always a complete "data:image/...;base64,..." string, ready for <img src>. */
  dataUrl: string;
}

/** The payload for 'widget': the sitekey data a reCAPTCHA, hCaptcha or
 *  Turnstile widget needs to render itself. See captchaWidgetUrl. */
export interface CaptchaWidgetPayload {
  /** Which script the widget page loads; the rest of the payload looks the
   *  same for every vendor. The page renders reCAPTCHA and hCaptcha only. */
  vendor: 'recaptcha' | 'hcaptcha' | 'turnstile';
  siteKey: string;
  siteUrl: string;
  contextUrl: string;
  type?: string;
  enterprise?: boolean;
  v3Action?: string;
  secureToken?: string;
}

/** The payload for 'password': the folder a link protector locks with one. */
export interface CaptchaPasswordPayload {
  folder?: string;
  /** Set once a password for this folder was turned down. */
  wrong?: boolean;
}

/** The payload for 'browser': a page behind a browser check, opened in the sign-in browser as site. */
export interface CaptchaBrowserPayload {
  site: string;
  url: string;
}

/** The payload for 'unsupported'. */
export interface CaptchaUnsupportedPayload {
  /** The challenge's real origin. */
  vendor: string;
}

/** One captcha blocking a download until a human answers or dismisses it, or
 *  it expires. */
export interface CaptchaChallenge {
  /** Opaque: pass back to answerCaptcha/skipCaptcha unchanged, never parsed. */
  id: string;
  source: string;
  host: string;
  /** The task this challenge blocks, when the server could work it out. */
  taskId?: string;
  kind: CaptchaKind;
  /** Instructions a human reads, in whatever language the hoster wrote them. */
  prompt?: string;
  payload?:
    | CaptchaImagePayload
    | CaptchaWidgetPayload
    | CaptchaUnsupportedPayload
    | CaptchaPasswordPayload
    | CaptchaBrowserPayload;
  /** When this stops being answerable. The zero time "0001-01-01T00:00:00Z"
   *  means the source could not say, not that it has expired. */
  expiresAt: string;
  /** What the paid solvers have done with it, absent until one is set to
   *  work on it. */
  solver?: CaptchaSolverReport;
  /** A test captcha the instance drew itself, which no download waits on. */
  test?: boolean;
}

/** captcha.SolverReport. */
export interface CaptchaSolverReport {
  state: 'waiting' | 'solving' | 'stopped';
  /** The service at work, by its display name. */
  solver?: string;
  /** When a waiting solver takes over. */
  until?: string;
  refusals?: CaptchaSolverRefusal[];
}

/** One solver that did not deliver: 'unsupported', 'noAnswer', 'failed', or
 *  the provider's own error code. */
export interface CaptchaSolverRefusal {
  solver: string;
  code: string;
  detail?: string;
  /** The provider may hold the task and bill it, so no other solver was
   *  asked after it. */
  taken?: boolean;
}

/** One challenge's end, as broadcast over the hub. */
export interface CaptchaResolution {
  id: string;
  taskId?: string;
  host: string;
  reason: 'solved' | 'expired' | 'aborted' | 'timedOut' | 'resolved';
  /** How the answer to a test captcha compared, set when one was solved. */
  test?: TestCaptchaResult;
  /** Set for a test captcha however it ended, so a timeout leaves no
   *  download stuck. */
  testCaptcha?: boolean;
}

/** app.TestCaptchaResult: an answer to a test captcha beside the text drawn
 *  in it. */
export interface TestCaptchaResult {
  correct: boolean;
  want: string;
  given: string;
  /** The captcha account that answered, empty when a person did. */
  solver?: string;
  /** Set for a widget on its vendor's test key, any token of which is right;
   *  `want` names the vendor then. */
  widget?: boolean;
}

/**
 * fetchCaptchas is every challenge this instance knows about, read from a
 * cache. The "captcha" and "captchaResolved" websocket events keep it current
 * afterwards.
 *
 * watch=0 because a plain read counts as somebody watching the captchas, for
 * a client that polls. This page says so over its socket, and a read after a
 * reconnect in a background tab must not count.
 */
export async function fetchCaptchas(): Promise<CaptchaChallenge[]> {
  return (await json<CaptchaChallenge[]>(await fetch('/api/captcha?watch=0'))) ?? [];
}

/** refreshCaptchas polls the source right now instead of waiting for the next
 *  automatic check, and returns what it found. */
export async function refreshCaptchas(): Promise<CaptchaChallenge[]> {
  return (await json<CaptchaChallenge[]>(await post('/api/captcha/refresh', {}))) ?? [];
}

/**
 * answerCaptcha submits text as id's solution. stillValid says whether the
 * answer arrived in time; trust it over any local countdown.
 * test is set for a test captcha.
 */
export async function answerCaptcha(
  id: string,
  text: string,
): Promise<{ stillValid: boolean; test?: TestCaptchaResult }> {
  return json<{ stillValid: boolean; test?: TestCaptchaResult }>(
    await post(`/api/captcha/${encodeURIComponent(id)}/answer`, { text }),
  );
}

/**
 * createTestCaptcha puts up a test captcha of `kind`, which arrives like a real one.
 * With solvers it goes to the captcha accounts too, which bill it. A refusal
 * carries the code 'noCaptchaAccount' when no captcha account could take it.
 */
export async function createTestCaptcha(solvers: boolean, kind: TestCaptchaKind = 'image'): Promise<CaptchaChallenge> {
  return json<CaptchaChallenge>(await post('/api/captcha/test', { solvers, kind }));
}

/** The kinds of test captcha: a picture, or a vendor's widget on its always-passing test key. */
export const TEST_CAPTCHA_KINDS = ['image', 'turnstile', 'hcaptcha', 'recaptcha'] as const;
export type TestCaptchaKind = (typeof TEST_CAPTCHA_KINDS)[number];

/** skipCaptcha gives up on one challenge. */
export async function skipCaptcha(id: string): Promise<void> {
  await ok(await post(`/api/captcha/${encodeURIComponent(id)}/skip`, {}));
}

/**
 * reportCaptchaUnanswerable tells the instance this window could not load id's
 * widget, so the windows watching stop holding the paid solvers back for it.
 */
export async function reportCaptchaUnanswerable(id: string): Promise<void> {
  await ok(await post(`/api/captcha/${encodeURIComponent(id)}/unanswerable`, {}));
}

/**
 * withdrawCaptchaUnanswerable takes that back once a refresh has loaded the
 * widget after all, so the windows hold the solvers back again. A solver
 * already at work on it carries on.
 */
export async function withdrawCaptchaUnanswerable(id: string): Promise<void> {
  await ok(await fetch(`/api/captcha/${encodeURIComponent(id)}/unanswerable`, { method: 'DELETE' }));
}

/**
 * captchaWidgetUrl builds the widget page address. The rendering data goes in
 * the query string because the caller already holds it, which spares the server
 * a second lookup. lang is the interface language, which the vendor's widget
 * then speaks too.
 */
export function captchaWidgetUrl(ch: CaptchaChallenge, lang: string): string {
  const p = (ch.payload ?? {}) as CaptchaWidgetPayload;
  const q = new URLSearchParams();
  if (p.vendor) q.set('vendor', p.vendor);
  if (p.siteKey) q.set('siteKey', p.siteKey);
  if (p.type) q.set('type', p.type);
  if (p.enterprise) q.set('enterprise', '1');
  if (p.v3Action) q.set('v3Action', p.v3Action);
  if (p.secureToken) q.set('secureToken', p.secureToken);
  if (lang) q.set('lang', lang);
  if (ch.host) q.set('host', ch.host);
  if (ch.prompt) q.set('prompt', ch.prompt);
  return withBase(`/api/captcha/${encodeURIComponent(ch.id)}/widget?${q.toString()}`);
}

/** fetchCaptchaPhone says whether a phone app that shows a Turnstile called
 *  the instance lately. */
export async function fetchCaptchaPhone(): Promise<{ turnstile: boolean }> {
  return json(await fetch('/api/captcha/phone'));
}

/**
 * phoneOnly reports whether only the phone app can show ch: a Cloudflare
 * Turnstile runs only on the addresses its key names, which the app's page
 * takes on and a tab on this instance cannot.
 */
export function phoneOnly(ch: CaptchaChallenge): boolean {
  return ch.kind === 'widget' && (ch.payload as CaptchaWidgetPayload | undefined)?.vendor === 'turnstile';
}

/** What guards the instance besides the sign-in, for the Security page. */
export interface AccessState {
  /** Whether a request came through a reverse proxy lately, which is when
   *  the trusted proxies field is worth showing. */
  behindProxy: boolean;
}

export async function fetchAccess(): Promise<AccessState> {
  return json<AccessState>(await fetch('/api/system/access'));
}

/** One right a token can carry (apitoken.Scope). */
export type TokenScope = 'read' | 'add' | 'control' | 'admin' | 'status';

/** Every right, in the server's canonical order. */
export const TOKEN_SCOPES: readonly TokenScope[] = ['read', 'add', 'control', 'admin', 'status'];

/** One AI client set up for /mcp, with the token made for it. */
export interface McpClientRow {
  id: string;
  /** The id in lib/mcpClients.ts, such as "claude-code", or "other". */
  kind: string;
  tokenId: string;
  tokenName: string;
  scopes: TokenScope[];
  addedAt: string;
  /** Absent until the client's first call. */
  lastCall?: string;
  /** The token was revoked elsewhere, so the client is locked out. */
  tokenGone?: boolean;
}

export interface McpOverview {
  path: string;
  clients: McpClientRow[];
  tools: { name: string; title: string; scope: TokenScope }[];
}

export async function fetchMcp(): Promise<McpOverview> {
  return json<McpOverview>(await fetch('/api/mcp'));
}

/** createMcpClient issues the client's token; the secret is in this answer only. */
export async function createMcpClient(
  kind: string,
  name: string,
  scopes: readonly TokenScope[],
): Promise<{ client: McpClientRow; secret: string }> {
  const r = await fetch('/api/mcp/clients', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ kind, name, scopes }),
  });
  return json(r);
}

/** removeMcpClient drops the client and revokes its token. */
export async function removeMcpClient(id: string): Promise<void> {
  await ok(await fetch(`/api/mcp/clients/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** One URL this instance might answer on (api.ReachableAddress). */
export interface ReachableAddress {
  /** "this connection" for the address the request arrived on, otherwise a
   *  local interface's IP. */
  label: string;
  url: string;
  /** Reachable only from this machine, so never what the QR code encodes. */
  loopback: boolean;
  /** A hostname behind a reverse proxy or VPN rather than a LAN IP; the kind
   *  that still works once the phone has left this network. */
  domain: boolean;
}

/** A QR code as the module grid the server computed, drawn as inline SVG by
 *  components/QRCode.tsx. */
export interface QRMatrix {
  size: number;
  /** One string per row, '1' for a dark module, '0' for a light one. */
  bits: string[];
}

/** What GET /api/remote-access answers with - api.RemoteAccessInfo. */
export interface RemoteAccessInfo {
  /** "container" or "desktop". The desktop build opens no TCP port, so the
   *  fields below are empty for it. */
  deployment: string;
  passwordSet: boolean;
  /** Every address this instance can name, the one the request arrived on first. */
  addresses: ReachableAddress[];
  /**
   * No password is set and this request came from another machine. Judged
   * from the request rather than from the listen address, which would read
   * as exposed for nearly every container install.
   */
  exposed: boolean;
  /** addresses[0] as a QR code; absent when there is nothing to encode. */
  qr?: QRMatrix;
}

export async function fetchRemoteAccess(): Promise<RemoteAccessInfo> {
  return json<RemoteAccessInfo>(await fetch('/api/remote-access'));
}

/**
 * Liveness, the running version and the revision it was built from. `commit`
 * is optional because the page may talk to an older server or a peer; empty
 * and absent are handled alike.
 */
export async function fetchHealth(): Promise<{ status: string; version: string; commit?: string }> {
  return json(await fetch('/api/health'));
}

/** openStart opens a server whose data folder waits for its password or a recovery code. */
export async function openStart(secret: string): Promise<void> {
  await ok(await post('/api/start-secret', { for: 'key', secret }));
}

export async function fetchExtensionVersion(): Promise<{ version: string }> {
  return json(await fetch('/api/browser-extension/version'));
}

export interface UpdateCheck {
  checked: boolean;
  available: boolean;
  current: string;
  latest?: string;
  url?: string;
  /** The version the desktop build has downloaded for its next start. */
  ready?: string;
}

export async function fetchUpdateCheck(): Promise<UpdateCheck> {
  return json(await fetch('/api/system/update-check'));
}

/** How far an update the desktop build was asked to install has come. */
export interface UpdateProgress {
  state: '' | 'downloading' | 'ready' | 'failed';
  version?: string;
  done?: number;
  /** -1 while the size is unknown. */
  total?: number;
  /** English, for the log. */
  error?: string;
  /** Names a failure the card words in the reader's language. */
  code?: string;
}

export async function fetchUpdateProgress(): Promise<UpdateProgress> {
  return json(await fetch('/api/system/update-install'));
}

/** Ends the desktop build and starts the version an update put in place. */
export async function restartIntoUpdate(): Promise<void> {
  await json(await fetch('/api/system/update-restart', { method: 'POST' }));
}

/** Starts installing the newest release on the desktop build; the answer is where it starts. */
export async function installUpdate(): Promise<UpdateProgress> {
  return json(await fetch('/api/system/update-install', { method: 'POST' }));
}

/** One external program a media download runs, as it stands on this machine. */
export interface MediaTool {
  found: boolean;
  path?: string;
  version?: string;
  /** "managed" | "env" | "bundled" | "path" | "none"; ffmpeg and ffprobe come
   *  from PATH or are "managed", fetched into the data folder. */
  source?: string;
  /** Why it was not found or is unusable. English, because it names paths,
   *  errnos and program output. */
  detail?: string;
}

/** What was fetched, when, and what it turned out to be. */
export interface YtdlpManagedRecord {
  tag: string;
  asset: string;
  sha256: string;
  /** What the staged file printed at its smoke test, not what the tag claims. */
  version: string;
  fetchedAt: string;
}

export interface MediaToolsStatus {
  /** The programs come from the system alone, and KnightLoader fetches none. */
  system?: boolean;
  ytdlp: MediaTool;
  ffmpeg: MediaTool;
  ffprobe: MediaTool;
  /** The JavaScript runtime yt-dlp is handed for YouTube. */
  deno?: MediaTool;
  /** What yt-dlp itself names as its JavaScript runtimes with that Deno:
   *  "none" when it has none, absent when it could not say. */
  jsRuntimes?: string;
  /** RARLAB's UnRAR, which unpacks RAR sets when it is there. */
  unrar?: MediaTool;
  /** The browser the container image brings along, absent elsewhere. */
  chromium?: MediaTool;
  managed?: YtdlpManagedRecord;
  /** Where a fetched copy lives. Separate from ytdlp.path, which names the
   *  fallback when the recorded copy no longer starts. */
  managedPath?: string;
  /** What would run without the fetched copy, so the page can warn when the
   *  system's copy is newer. */
  shadowed?: MediaTool;
}

/** Which yt-dlp, ffmpeg and ffprobe this instance runs. Makes no outside call,
 *  since every settings load and diagnostics bundle reads it. */
export async function fetchMediaTools(): Promise<MediaToolsStatus> {
  return json(await fetch('/api/mediatools'));
}

/** Deletes the fetched copy and its record and answers the resulting status. */

// fetchDiagnostics is what the Health page shows of this instance.
export async function fetchDiagnostics(): Promise<Diagnostics> {
  return json<Diagnostics>(await fetch('/api/diagnostics'));
}

/** GET /api/diagnostics/bundle: the bug report as a zip, made at the moment it is asked for. */
export async function fetchDiagnosticsBundle(): Promise<Blob> {
  return (await ok(await fetch('/api/diagnostics/bundle'))).blob();
}

// The start report, the log, the file owners and the self-test answer the
// questions asked while the diagnostics page is still open.

/**
 * One thing the start check looked at (startupcheck.Check). `id`, `role`,
 * `verdict` and `code` are stable ids that the UI translates.
 */
export interface StartupCheck {
  /** "data" | "ytdlp" | "ffmpeg" | "ffprobe" | "deno" | "folder" | "clock",
   *  open so an unknown id still draws as a row. */
  id: string;
  /** Folder rows only: "downloads" | "work" | "category" | "extract" | "extractMove" | "watch". */
  role?: string;
  /** "ok" | "warn" | "fail" | "skipped", where "skipped" means not needed on
   *  this install. */
  verdict: string;
  /** What was checked: a folder, the binary found, the raw TZ value. The data
   *  directory is masked to "<data>", since the report goes into bug reports. */
  subject?: string;
  /** The fact worth reading, such as a version line or the zone and its
   *  offset, clamped by the server. */
  detail?: string;
  /** Folder rows: the deepest existing folder above `subject`. When it differs,
   *  the folder is missing, which usually means a share is not mounted. */
  measured?: string;
  /** Folder rows: a test file was written and removed. False is normal, since
   *  the boot pass writes nothing (see StartupReport.probed). */
  probed?: boolean;
  /** Which failure, so startupAdvice can offer the remedy that helps. Open string. */
  code?: string;
  /** The system's own message, verbatim and clamped. Never translated, so it
   *  stays searchable. */
  err?: string;
}

/** One whole pass of the start checks - startupcheck.Report. */
export interface StartupReport {
  /** "running" | "done" | "off". "off" means KL_STARTUP_CHECK=0, and the page
   *  says so rather than showing an empty list as a clean result. */
  state: string;
  startedAt: string;
  finishedAt?: string;
  /**
   * Whether this pass wrote test files: false at boot, true for a pass started
   * by the button. The boot only looks, because writing to a folder on an
   * Unraid array would wake its disk on every container restart.
   */
  probed: boolean;
  /** Never null. */
  checks: StartupCheck[];
}

/**
 * runStartupCheck runs the start checks again with test writes and answers a
 * fresh report. A POST because it writes, which a prefetch or link scanner must
 * never trigger. The boot reading in Diagnostics.startup is kept.
 */
export async function runStartupCheck(): Promise<StartupReport> {
  return json<StartupReport>(await fetch('/api/diagnostics/startup', { method: 'POST' }));
}

/**
 * One log line with the part of the app it came from and the download it
 * names. The server derives source and taskId, so the rules live beside the
 * log calls they describe.
 */
export interface LogLine {
  seq: number;
  line: string;
  source?: string;
  taskId?: string;
}

export interface LogTail {
  entries: LogLine[];
  /** Lines the memory buffer dropped between two polls. Non-zero means the
   *  follow view has a gap and must show it. */
  dropped: number;
  /** The cursor for the next poll. Resets on restart; the server handles a
   *  cursor from a process that is gone by starting over. */
  newest: number;
  capacity: number;
  /** The source buckets the server offers, in its own order. There are no
   *  log levels. */
  sources: string[];
}

export interface LogGeneration {
  /** 0 is the file being written; 1 the newest renamed one. */
  index: number;
  bytes: number;
  modifiedAt: string;
}

export interface LogFileState {
  /** Whether lines are reaching a file right now, which differs from the
   *  setting when the sink failed; `problem` then says why. */
  enabled: boolean;
  /** Where the file is or would be, answered even while off. Always empty in
   *  the diagnostics bundle. */
  path: string;
  bytes: number;
  maxBytes: number;
  keep: number;
  /** Never null. */
  generations: LogGeneration[];
  /** Empty while the file is being written; otherwise the sentence the card
   *  shows, with freeKnown and freeBytes for advice. */
  problem?: string;
  /** Only measured while `problem` is set. */
  freeBytes?: number;
  /** False means the platform could not be asked, which differs from zero bytes free. */
  freeKnown: boolean;
}

export interface TaskLog {
  lines: LogLine[];
  /** Where the lines were looked for. Always 'memory', so a double-click does
   *  not read rotated files off an array volume. */
  scanned: 'memory' | 'memory+file';
  /** Always true: only some log calls record which download they are about. */
  partial: boolean;
}

/**
 * fetchLogTail returns the log lines newer than `since` (0 for the whole
 * buffer) and what dropped out in between. `limit` takes the oldest matching
 * lines, so the cursor advances without skipping.
 */
export async function fetchLogTail(since: number, limit?: number): Promise<LogTail> {
  const q = new URLSearchParams({ since: String(since) });
  if (limit !== undefined) q.set('limit', String(limit));
  return json<LogTail>(await fetch(`/api/diagnostics/log?${q.toString()}`));
}

/** Whether the log is being written to disk, where, how big, and what to try
 *  when it is not. */
export async function fetchLogFileState(): Promise<LogFileState> {
  return json<LogFileState>(await fetch('/api/diagnostics/logfile'));
}

/**
 * fetchTaskLog returns the log lines that name one download. Local only:
 * neither the relay nor the federation proxy forwards /api/diagnostics,
 * because a log line can carry an indexer key in a feed URL. Check
 * isLocalBase first.
 */
export async function fetchTaskLog(id: string): Promise<TaskLog> {
  return json<TaskLog>(await fetch(`/api/diagnostics/task/${encodeURIComponent(id)}`));
}

/** logFileHref is the download address of one log file, used as a plain href
 *  so a file of up to a gigabyte never passes through a Blob. */
export function logFileHref(gen: number): string {
  return withBase(`/api/diagnostics/logfile/${gen}`);
}

/**
 * Who this instance writes files as, and what the environment asked for.
 * With `known` false (Windows has no unix owners) the numbers mean nothing,
 * not uid 0, and the UI has to say so.
 */
export interface FileOwnerIdentity {
  known: boolean;
  /** "container" | "desktop". PUID is a container idea; the desktop app runs
   *  as the person using it. */
  deployment: string;
  /** The effective ids, which the kernel stamps on a new file. */
  uid: number;
  gid: number;
  /** "" when the id has no passwd or group entry, which is normal under
   *  --user 99:100. */
  user: string;
  group: string;
  /** Four octal digits, "0022". Empty when umaskKnown is false. */
  umask: string;
  /** False on a kernel without the Umask: line in /proc/self/status (before
   *  Linux 4.7). Setting and restoring the umask to read it would race with
   *  the goroutines creating files. */
  umaskKnown: boolean;
  /** True when UMASK was set and the process took it as its umask at start.
   *  A set value it could not read leaves this false and the mask unchanged. */
  umaskApplied: boolean;
  /** What the operator set, verbatim. "" means unset, which is not 0. */
  env: { puid: string; pgid: string; umask: string };
  /**
   * True when the process started as root and switched to PUID and PGID (1000
   * each when unset). False when it was started as another account, with
   * --user for instance: then neither variable was read, and a PUID that is
   * set is shown as not read rather than as in force.
   */
  idsRead: boolean;
}

/** One folder as the probe measured it by creating, stat-ing and removing a
 *  real file and sub-folder. Computing it from uid and umask would be wrong on
 *  set-group-id folders, root-squashed NFS and mounts with their own umask. */
export interface FolderOwnerProbe {
  dir: string;
  /** "downloads" | "work" | "category" | "watch", translated locally. */
  role: string;
  exists: boolean;
  /** False where files have no owner. Every number below then means nothing. */
  known: boolean;
  dirUid: number;
  dirGid: number;
  dirUser: string;
  dirGroup: string;
  /** Four octal digits, so a set-group-id folder reads "2775". */
  dirMode: string;
  /** The probe file, which is what a finished download will look like. */
  fileUid: number;
  fileGid: number;
  fileUser: string;
  fileGroup: string;
  fileMode: string;
  /** What a new per-package folder comes out as. With a tight umask the files
   *  can be fine while their folder cannot be entered. */
  subdirMode: string;
  /** A stable id:
   *  ok | ownerMismatch | groupUnreadable | dirUnreadable | notWritable | missing | unknown */
  verdict: string;
  /** The raw OS error, present only for the verdicts that have one. */
  detail?: string;
}

export interface FolderOwnerReport {
  checkedAt: string;
  /** Never null. */
  folders: FolderOwnerProbe[];
}

/** One configured folder as a stat saw it, for the diagnostics bundle. No path
 *  and no raw error, since the bundle is attached to public reports. */
export interface FolderOwnership {
  role: string;
  exists: boolean;
  known: boolean;
  uid: number;
  gid: number;
  user: string;
  group: string;
  mode: string;
}

/** fetchFileOwner reports who this instance writes files as. It only reads,
 *  so a page may refresh it freely. */
export async function fetchFileOwner(): Promise<FileOwnerIdentity> {
  return json<FileOwnerIdentity>(await fetch('/api/fileowner'));
}

/**
 * checkFolderOwners measures what a file written into each configured folder
 * comes out as. A POST because it writes a probe file and sub-folder per
 * folder. `dirs` narrows the run to folders this instance already writes
 * into; anything else is refused with a 400 rather than skipped, so a report
 * is never silently partial.
 */
export async function checkFolderOwners(dirs?: string[]): Promise<FolderOwnerReport> {
  return json<FolderOwnerReport>(await post('/api/fileowner/check', dirs ? { dirs } : {}));
}

/**
 * internal/selftest.Status. `skipped` means nothing is configured to check;
 * `unknown` means it is configured and this build cannot find out. Neither is
 * "off".
 */
export type SelfTestStatus = 'pass' | 'warn' | 'fail' | 'skipped' | 'unknown';

/** One check, mirroring internal/selftest.Result field for field. */
export interface SelfTestResult {
  /** "ytdlp" | "folders" | "accounts" | "relay" | "clock" | "torrentPort",
   *  or inside `rows` the folder path or account key the row describes. */
  id: string;
  status: SelfTestStatus;
  /** The key of the sentence to render, such as "ytdlp.old". */
  code: string;
  /** That sentence's substitutions. Byte counts arrive as decimal strings and
   *  are formatted here with fmtBytes, in the reader's locale. */
  params?: Record<string, string>;
  /** The other side's own words (a Go error, a provider's refusal), left untranslated. */
  detail?: string;
  /** One level only: one row per debrid account, one per folder. */
  rows?: SelfTestResult[];
  /** RFC3339. */
  at: string;
}

export interface SelfTestRun {
  /** Empty when the instance has never been checked. */
  id: string;
  startedAt: string;
  /** Absent while the run is still going; the page polls until it appears. */
  finishedAt?: string;
  /** Every check id this run will report, in order, so all rows can show as
   *  waiting before the first result. */
  planned: string[];
  results: SelfTestResult[];
}

/**
 * What this instance saw of the request that asked, the server half of the
 * reverse-proxy card. The browser half is window.location plus a probe
 * websocket; a probe run on the server would only reach its own listener.
 */
export interface SelfTestRequestView {
  /** r.Host as received; sameOrigin compares the browser's Origin against it. */
  host: string;
  /** X-Forwarded-Host, "" when absent. */
  forwardedHost: string;
  /** X-Forwarded-Proto, lowercased, "" when absent. */
  forwardedProto: string;
  /** Whether the connection into this process was TLS, which differs from the
   *  browser being on https. */
  tls: boolean;
  /** r.URL.Path, as evidence that nothing rewrote the path on the way in. */
  path: string;
  /** X-Forwarded-Prefix without a trailing slash, "" when absent. The only
   *  trace a stripped path prefix leaves. */
  forwardedPrefix: string;
  /** The prefix the instance served this request under, KL_BASE_PATH or a
   *  usable X-Forwarded-Prefix, "" at the root. */
  basePath: string;
  /** How many hops X-Forwarded-For names. The addresses themselves are not
   *  sent, since they map someone's internal network. */
  forwardedForHops: number;
  /** The server's clock when it answered, RFC3339 with offset. Compare it
   *  with the midpoint of the round trip (see lib/selftest.ts). */
  now: string;
  /** time.Local's name ("UTC", "Europe/Berlin") and its offset right now. */
  zone: string;
  zoneOffsetSeconds: number;
  /** False only when $TZ names a zone the database lacks, so the process has
   *  fallen back to UTC. */
  zoneReadable: boolean;
  /** buildinfo.Deployment, so the page can hide the proxy rows on desktop. */
  deployment: string;
}

/**
 * startSelfTest starts a run and returns at once with a 202, since logging in
 * to every provider can outlast a reverse proxy's read timeout. Poll
 * fetchSelfTest until finishedAt appears. A call during a run joins it, so
 * providers are not asked twice and rate-limited.
 */
export async function startSelfTest(): Promise<SelfTestRun> {
  return json<SelfTestRun>(await fetch('/api/selftest', { method: 'POST' }));
}

/** fetchSelfTest returns the current or last run; an unchecked instance
 *  answers a run with an empty id rather than a 404. */
export async function fetchSelfTest(): Promise<SelfTestRun> {
  return json<SelfTestRun>(await fetch('/api/selftest'));
}

/** The caller times this for the clock comparison. no-store, because a cached
 *  timestamp would be reported as drift. */
export async function fetchRequestView(): Promise<SelfTestRequestView> {
  return json<SelfTestRequestView>(await fetch('/api/selftest/request', { cache: 'no-store' }));
}

/**
 * What the store and settings files cost, and where a compaction's scratch
 * copy would go. The paths are here and not in the diagnostics bundle: this
 * only reaches someone on their own settings pages, while the bundle is
 * attached to public reports.
 */
export interface StorageInfo {
  storePath: string;
  /** The .db plus any -journal/-wal/-shm beside it. */
  storeBytes: number;
  /** freelist_count * page_size. A floor, since compacting also repacks half-filled pages. */
  storeReclaimableBytes: number;
  settingsPath: string;
  settingsBytes: number;
  /** False until a settings page has been saved once; the server never writes settings.json by itself. */
  settingsPresent: boolean;
  /**
   * Where SQLite writes the second copy a compaction needs. The container
   * image sets no TMPDIR, so it lands in the container's writable layer rather
   * than on the data volume, and "database or disk is full" names the wrong disk.
   */
  tempDir: string;
  /** 0 when the platform cannot be asked, which is not 0 bytes free. Render it with tempDir, never alone. */
  tempFreeBytes: number;
}

/** One completed maintenance pass, exactly as the server recorded it. */
export interface MaintenanceRun {
  kind: 'check' | 'compact' | 'analyze';
  at: string;
  durationMs: number;
  /** False for a check that found damage and for one that could not run; `error` tells them apart. */
  ok: boolean;
  /** integrity_check's findings, one per entry, never null and never containing the bare word "ok". */
  problems: string[];
  /** The file's size either side of a compaction, and 0 for the two kinds that do not change it. */
  bytesBefore: number;
  bytesAfter: number;
  error: string;
  /** '' on a pass that ran; 'downloads-running' on a scheduled one that stood down. */
  skipped: string;
}

/**
 * GET /api/system/maintenance. `last` and `nextRunAt` are nullable, because
 * "nothing has run" must not render as a clean result.
 */
export interface MaintenanceState {
  storage: StorageInfo;
  /** '' when idle. The page polls while this is non-empty and stops when it clears. */
  running: '' | 'check' | 'compact' | 'analyze';
  intervalDays: number;
  compactOnSchedule: boolean;
  nextRunAt: string | null;
  last: MaintenanceRun | null;
}

export async function fetchMaintenance(): Promise<MaintenanceState> {
  return json<MaintenanceState>(await fetch('/api/system/maintenance'));
}

/**
 * startMaintenance starts one pass and returns at once with a 202, since a
 * compaction of a large store outlasts any request timeout. Poll
 * fetchMaintenance while `running` is non-empty. A pass already in progress
 * throws an ApiError with status 409, whose body is the state document rather
 * than a sentence: check the status and show settings.dbmaint.busy.
 */
export async function startMaintenance(action: 'check' | 'compact' | 'analyze'): Promise<MaintenanceState> {
  return json<MaintenanceState>(
    await fetch('/api/system/maintenance', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action }),
    }),
  );
}

/** Which build this is and what quit and restart do here. */
/** A library compiled into the server (buildinfo.Module). */
export interface BuiltModule {
  path: string;
  version: string;
  /** go.mod replaces it with a fork, and the version is the fork's. */
  fork?: boolean;
}

export interface DeploymentInfo {
  deployment: string;
  /** What the instance cards call this instance: "container", "server" or "desktop". */
  kind: string;
  canQuit: boolean;
  canRestart: boolean;
  note: string;
  /** Flatpak or a package manager installs this copy's updates, so the app never replaces itself. */
  updatesFromStore?: boolean;
  /** It is a package manager. */
  packaged?: boolean;
  /** The Components card offers to run the system's programs: the desktop app on Linux, outside a Flatpak. */
  systemPrograms?: boolean;
  /** The libraries the Updates card lists beside the programs, null when the build carries none of them. */
  engines: BuiltModule[] | null;
  /** The PommelPorter version the desktop build's installer carries, absent elsewhere. */
  installer?: string;
}

export async function fetchDeploymentInfo(): Promise<DeploymentInfo> {
  return json<DeploymentInfo>(await fetch('/api/system/deployment'));
}

export async function requestQuit(): Promise<{ status: string }> {
  return json(await fetch('/api/system/quit', { method: 'POST' }));
}

export async function requestRestart(): Promise<{ status: string }> {
  return json(await fetch('/api/system/restart', { method: 'POST' }));
}

/** downloadBackup fetches a backup archive, locked with the password while
 *  there is one, and the name the server gives it. */
export async function downloadBackup(): Promise<{ blob: Blob; name: string }> {
  const r = await ok(await post('/api/system/backup', {}));
  const name = /filename="([^"]+)"/.exec(r.headers.get('Content-Disposition') ?? '')?.[1] ?? 'knightloader-backup.zip';
  return { blob: await r.blob(), name };
}

/** One automatic backup in the data folder. */
export interface AutoBackupFile {
  name: string;
  bytes: number;
  createdAt: string;
}

/** The last scheduled backup: one it wrote, one that failed or one that waited for room. */
export interface AutoBackupRun {
  at: string;
  file?: string;
  error?: string;
  /** 'low-space' while the data folder is under the floor set on the Downloads page. */
  skipped?: string;
  freeBytes?: number;
  floorBytes?: number;
  /** Why a backup written while a backup password is set holds no stored passwords. */
  secretsLeftOut?: string;
}

export interface AutoBackupState {
  /** The folder on the server, to show, never to join a path onto. */
  dir: string;
  /** Where they go while backupDir is empty. */
  defaultDir: string;
  /** Newest first. */
  files: AutoBackupFile[];
  running: boolean;
  /** Null while the schedule is off. */
  nextRunAt: string | null;
  last: AutoBackupRun | null;
  /** Whether a backup password locks the stored passwords in each backup. */
  locked: boolean;
}

export async function fetchAutoBackups(): Promise<AutoBackupState> {
  return json<AutoBackupState>(await fetch('/api/system/backups'));
}

/** autoBackupHref is the download address of one automatic backup, used as a
 *  plain href like the manual one, so the archive never passes through a Blob. */
export function autoBackupHref(name: string): string {
  return withBase(`/api/system/backups/${encodeURIComponent(name)}`);
}

export interface RestoreResult {
  manifest: { version: string; deployment: string; createdAt: string };
  restarting: boolean;
}

/** What checkRestore finds in a backup before it is restored. */
export interface RestoreReport {
  /** Whether it comes from an instance in a pairing group, whose place the restore takes. */
  paired: boolean;
  /** restored: the backup's login password takes over. kept: this instance keeps
   *  its own. none: the instance has no login password after the restore. */
  login: 'restored' | 'kept' | 'none';
  /** Whether the backup was made without its stored passwords. */
  withoutSecrets?: boolean;
  /** What such a backup left out that this instance has nothing of to keep:
   *  'accounts' or a group of the settings. */
  reEnter?: string[];
}

/** How a backup is opened: the KL_APP_KEY of the instance that made one
 *  sealed under another key, and the password of one locked with a password. */
export interface RestoreKeys {
  appKey?: string;
  backupPassword?: string;
}

function restoreForm(file: File, keys: RestoreKeys): FormData {
  const body = new FormData();
  if (keys.appKey?.trim()) body.append('appKey', keys.appKey.trim());
  if (keys.backupPassword) body.append('backupPassword', keys.backupPassword);
  body.append('file', file);
  return body;
}

/** checkRestore validates a backup without staging it. */
export async function checkRestore(file: File, keys: RestoreKeys = {}): Promise<RestoreReport> {
  return json(await fetch('/api/system/restore/check', { method: 'POST', body: restoreForm(file, keys) }));
}

/** uploadRestore stages a backup. */
export async function uploadRestore(file: File, keys: RestoreKeys = {}): Promise<RestoreResult> {
  return json(await fetch('/api/system/restore', { method: 'POST', body: restoreForm(file, keys) }));
}

/** Why a JDownloader item stays behind or changes on the way in. `code` keys
 *  the sentence, `text` is the server's English. */
export interface JDImportReason {
  code: string;
  params?: Record<string, string>;
  text: string;
}

/** One thing a JDownloader import can write. Never carries a password. */
export interface JDImportItem {
  id: string;
  group: 'accounts' | 'settings' | 'packagizer' | 'filter' | 'downloads';
  kind: 'hoster' | 'debrid' | 'passwords' | 'folder' | 'rule' | 'exception' | 'package';
  name: string;
  /** The user name of an account, or the download folder stored here now. */
  detail?: string;
  /** The named account a debrid key goes to when the service already has one. */
  slot?: string;
  /** Links in a package, or archive passwords new here. */
  count?: number;
  /** Every archive password in JDownloader's list. */
  total?: number;
  off?: boolean;
  replaces?: boolean;
  same?: boolean;
  blocked?: JDImportReason;
  notes?: JDImportReason[];
  /** What the preview starts with ticked. */
  ticked: boolean;
}

/** What a JDownloader cfg folder would bring. The token applies it. */
export interface JDImportPreview {
  token: string;
  items: JDImportItem[];
  problems: JDImportReason[];
  files: string[];
}

export interface JDImportReport {
  imported: string[];
  failed: { id: string; reason: JDImportReason }[];
  /** Collector rows the download list became. */
  links: number;
  /** Links that went to the collector's rejected links instead. */
  held: number;
  /** The link filter was switched to stop at its first match. */
  filterStops: boolean;
}

/** readJDImportFile reads an uploaded zip of a JDownloader cfg folder. */
export async function readJDImportFile(file: File): Promise<JDImportPreview> {
  const body = new FormData();
  body.append('file', file);
  return json(await fetch('/api/jdimport/read', { method: 'POST', body }));
}

/** readJDImportPath reads a cfg folder, a JDownloader folder or a zip by its path on the server. */
export async function readJDImportPath(path: string): Promise<JDImportPreview> {
  return json(await post('/api/jdimport/read', { path }));
}

/** applyJDImport takes over the ticked items of a preview. A preview older
 *  than half an hour is refused with the code "jdimport.expired", one that
 *  newer reads pushed out with "jdimport.replaced", and one the server no
 *  longer holds, after a restart for instance, with "jdimport.unknown". */
export async function applyJDImport(token: string, ids: string[]): Promise<JDImportReport> {
  return json(await post('/api/jdimport/apply', { token, ids }));
}

export async function fetchInstances(): Promise<Instance[]> {
  return (await json<Instance[]>(await fetch('/api/instances'))) ?? [];
}

/** putAwayDroppedInstances puts away the note naming the instances that were
 *  added by their address before the update. */
export const putAwayDroppedInstances = async () =>
  ok(await fetch('/api/connect/dropped-instances', { method: 'DELETE' }));

/** putAwayOpenWords puts away the hint about the twelve words having been open
 *  to anybody before the first password. */
export const putAwayOpenWords = async () => ok(await fetch('/api/connect/open-words', { method: 'DELETE' }));

/** Which relay an instance uses. 'off' suits instances that all sit on one
 *  network and find each other through local discovery. */
export type RelayMode = 'project' | 'own' | 'off';

/** GET and PUT /api/relay/config. */
export interface RelayConfig {
  /** Always one of the three; the server resolves an empty stored value. */
  mode: RelayMode;
  relayUrl: string;
  /** Whether the socket to the relay is up right now, not merely configured. */
  connected: boolean;
  /** Whether this instance runs the relay itself, under /relay/connect. */
  serve: boolean;
  /** Instances connected to the relay this one serves, itself included when it
   *  dials its own. Zero while `serve` is false. */
  serveClients: number;
}

export async function fetchRelayConfig(): Promise<RelayConfig> {
  return json<RelayConfig>(await fetch('/api/relay/config'));
}

/**
 * saveRelayConfig stores the address and answers with what is now stored. An
 * unreachable relay is not a failure: the address is stored and the group
 * keeps dialling.
 */
export async function saveRelayConfig(relayUrl: string, serve?: boolean, mode?: RelayMode): Promise<RelayConfig> {
  // Fields left undefined stay off the wire, so a save from one control does
  // not reset the others to what they were when its form was drawn.
  const body: Record<string, unknown> = { relayUrl };
  if (serve !== undefined) body.serve = serve;
  if (mode !== undefined) body.mode = mode;
  return json<RelayConfig>(
    await fetch('/api/relay/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  );
}

/**
 * GET /api/connect. The connection phrase lets a person's own instances find
 * each other on the relay, whose address is compiled into the binary, so the
 * phrase carries only the secret. It does not give a public https address.
 */
export interface ConnectInfo {
  /** Whether this instance holds a connection secret at all. */
  active: boolean;
  /** Whether the relay socket is up; a stored phrase with an unreachable
   *  relay is active but not connected. */
  connected: boolean;
  /** Whether a login password is set. Without one anybody who opens this web
   *  interface can show the phrase, which the phrase card says. */
  passwordSet: boolean;
  /** Which relay this instance is pointed at. */
  relayUrl: string;
  /** Whether that is somebody's own relay rather than the default one. */
  selfHosted: boolean;
  /** The same three-way answer RelayConfig carries; `selfHosted` cannot say 'off'. */
  relayMode: RelayMode;
  /** Where the project relay is, whichever relay this instance uses. */
  projectRelayUrl: string;
  /** What the other instances of the group see this one as. */
  name: string;
  /** The other instances of the group reachable now. */
  members: GroupMember[];
  /** Every phone that joined the group with the phrase. */
  apps: GroupApp[];
  /** The other instances approved in the group that are not reachable now,
   *  such as a desktop app that was closed. */
  away: AwayMember[];
  /** The devices that had not followed the pairing into the fortress when the
   *  group on the old phrase closed. `away` and `apps` leave them out. */
  behind: BehindDevice[];
  /** Seconds since this instance generated or entered its phrase, 0 outside
   *  a group. */
  joinedAgo: number;
  /** Whether another instance has shown up in the group since. */
  memberSeen: boolean;
  /** Devices that entered the words and wait for approval here. */
  pending: PendingDevice[];
  /** Whether another instance said lately that this one waits for approval
   *  there. */
  awaiting: boolean;
  /** This instance's own key as the others list it while it waits for
   *  approval there, '' outside a group. */
  fingerprint: string;
  /** The id the group knows this instance by, '' outside a group. */
  id: string;
  /** Whether this instance was paired by a relay key typed in by hand, which
   *  the update took away, and has not paired with the phrase since. */
  relayKeyDropped: boolean;
  /** The instances that were added here by their address, which the update
   *  took away, until the owner puts the note away. */
  droppedInstances: string[];
  /** Set while anybody could read the words in force before the first
   *  password, until the owner puts the note away: the words of the fortress
   *  this instance joined, or of its own group. */
  openWords?: PairingWords;
}

/** A device whose key is pinned here but nobody approved yet. */
export interface PendingDevice {
  id: string;
  /** What it announced itself as, '' when it is not connected. */
  name: string;
  /** 'instance', 'mobile' or 'extension', as the device signs. */
  kind: string;
  /** The start of its key's hash, for comparing by eye. */
  fingerprint: string;
}

export interface GroupMember {
  id: string;
  name: string;
  /** "container", "server" or "desktop", '' when it never said. */
  deployment?: string;
  /** On this network, and on the same relay; a member can be both. */
  direct: boolean;
  relay: boolean;
  /** A link punched past the relay carries its calls over Yggdrasil. */
  linked?: boolean;
}

/** An instance of the group as it last announced itself. */
export interface AwayMember {
  id: string;
  /** '' when it announced no name of its own. */
  name: string;
  /** "container", "server" or "desktop", '' when it never said. */
  deployment: string;
  /** Unix seconds. */
  lastSeen: number;
}

/** A device of the pairing that did not follow it into the fortress. It
 *  carries no address: the owner knows it by its name. */
export interface BehindDevice {
  id: string;
  name: string;
  /** 'instance', 'mobile' or 'extension'. */
  kind: string;
  /** "container", "server" or "desktop" for an instance, '' when it never said. */
  deployment: string;
}

/** A phone or browser extension of the group. */
export interface GroupApp {
  id: string;
  name: string;
  /** "mobile" or "extension". */
  deployment: string;
  connected: boolean;
  /** Whether its key was let into the group; an extension between calls is
   *  approved without being connected. */
  approved: boolean;
  /** Unix seconds. */
  lastSeen: number;
  /** What a phone said it runs on its last call; absent for one too old to
   *  say or not heard from since the server started. */
  version?: string;
  /** The Android a phone runs on, such as "Android 16"; absent likewise. */
  system?: string;
  /** The version a phone heard from has to update to; absent when it needs
   *  none. */
  update?: string;
}

/**
 * pairedBetweenCalls is a browser extension that is in the group but not on
 * the relay right now. The extension opens its socket only for the length of
 * a call, so for it that is the normal state, not a fault.
 */
export function pairedBetweenCalls(app: Pick<GroupApp, 'deployment' | 'connected' | 'approved'>): boolean {
  return app.deployment === 'extension' && app.approved && !app.connected;
}

export async function fetchConnect(): Promise<ConnectInfo> {
  return json<ConnectInfo>(await fetch('/api/connect'));
}

/** activateConnect mints this instance's phrase and answers with it. This is
 *  the one time it comes back without the password. */
export async function activateConnect(): Promise<{ phrase: string; qr?: QRMatrix; info: ConnectInfo }> {
  return json(await fetch('/api/connect/activate', { method: 'POST' }));
}

/**
 * PhraseRejected is a phrase the server would not take. The server sends a
 * reason code and specifics so the message can be translated: `word` and
 * `position` for 'unknown_word', `count` for 'word_count'.
 */
export class PhraseRejected extends Error {
  reason: 'word_count' | 'unknown_word' | 'checksum';
  word: string;
  position: number;
  count: number;

  constructor(body: { error?: string; reason?: string; word?: string; position?: number; count?: number }) {
    super(body.error ?? 'phrase rejected');
    this.name = 'PhraseRejected';
    // An unknown code falls back to 'checksum', the one reason that needs no
    // specifics and is true of every rejected phrase.
    this.reason =
      body.reason === 'word_count' || body.reason === 'unknown_word' ? body.reason : 'checksum';
    this.word = body.word ?? '';
    this.position = body.position ?? 0;
    this.count = body.count ?? 0;
  }
}

/**
 * phraseRefusal reads a refused join. A rejected phrase answers with a
 * reason, a refusal such as a missing password with a code, and other
 * failures (an expired session, a proxy) with text.
 */
async function phraseRefusal(r: Response): Promise<Error> {
  const raw = await r.text();
  let body: { error?: string; code?: string; reason?: string } | null = null;
  try {
    body = JSON.parse(raw);
  } catch {
    return new Error(raw.trim() || `${r.status}`);
  }
  if (body?.reason) return new PhraseRejected(body);
  return new ApiError(body?.error ?? `${r.status}`, body?.code, undefined, r.status);
}

/** joinConnect is the other half: every instance after the first. */
export async function joinConnect(phrase: string): Promise<ConnectInfo> {
  const r = await post('/api/connect/join', { phrase });
  if (!r.ok) throw await phraseRefusal(r);
  return json(r);
}

/**
 * revealConnect shows the phrase again. It needs the password whenever one is
 * set, since the phrase is the key to every instance in the group.
 */
export async function revealConnect(password: string): Promise<{ phrase: string; qr?: QRMatrix }> {
  const r = await fetch('/api/connect/reveal', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password }),
  });
  return json(r);
}

/** removeApp takes a phone or browser extension out of the group on every
 *  instance of it; the phrase entered again brings it back as a new device
 *  that waits for approval. */
export async function removeApp(id: string): Promise<void> {
  await ok(await fetch(`/api/connect/apps/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** removeMember takes another instance out of the group on every instance of
 *  it. It forgets the phrase, and entered there again the phrase brings it
 *  back as a new device that waits for approval. */
export async function removeMember(id: string): Promise<void> {
  await ok(await fetch(`/api/connect/members/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** approveDevice lets a device that entered the words act in the group, on
 *  every instance of it. */
export async function approveDevice(id: string): Promise<void> {
  const r = await fetch(`/api/connect/devices/${encodeURIComponent(id)}/approve`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
  });
  await ok(r);
}

/** refuseDevice turns such a device away on every instance; its key is
 *  revoked there for good. */
export async function refuseDevice(id: string): Promise<void> {
  const r = await fetch(`/api/connect/devices/${encodeURIComponent(id)}/refuse`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
  });
  await ok(r);
}

/** leaveConnect forgets the secret and stops dialling the relay. */
export async function leaveConnect(): Promise<void> {
  await ok(await fetch('/api/connect', { method: 'DELETE' }));
}

/** Another instance of the fortress that said which app it runs. */
export interface FortressMember {
  id: string;
  /** Empty, as name is, for a member that never said which app it runs. */
  app: string;
  name: string;
  version: string;
  device: string;
  deployment: string;
  /** "instance", "mobile" or "extension". */
  kind: string;
  online: boolean;
  /** Reached through the relay alone. */
  relay: boolean;
  /** Unix seconds. */
  lastSeen?: number;
  /** The server it says it runs on. */
  host?: string;
  /** Its pages open through the fortress. */
  open: boolean;
  /** Its app's logo as a data URI. */
  icon?: string;
}

/** Whether one app of the fortress may run an action at another. */
export interface FortressPermissionState {
  from: string;
  to: string;
  action: string;
  on: boolean;
}

/** What GET /api/fortress answers. It never carries the phrase. */
export interface FortressState {
  /** In a fortress: one joined with its phrase, or the one the pairing's
   *  phrase puts every paired instance in. */
  joined: boolean;
  /** Stepped out of the fortress the phrase puts it in; the pairing goes on
   *  alone until it rejoins. */
  steppedOut: boolean;
  /** Whether the phrase can be shown and changed here, which is the case in
   *  a fortress joined with its own phrase. */
  phrase: boolean;
  /** The name the other members know this server by. */
  device: string;
  passwordSet: boolean;
  members: FortressMember[];
  /** The permissions that involve KnightLoader. */
  permissions: FortressPermissionState[];
  /** The devices of this instance's pairing, which moves into the fortress on
   *  joining and ends on leaving. */
  pairedWith: string[];
  /** The members of the pairing that have not followed it into the fortress yet. */
  left: string[];
  /** The devices that had not followed it when the group on the old phrase closed. */
  behind: BehindDevice[];
  /** The members taken out here since the phrase last changed. Until it
   *  changes, the fortress takes no new app. */
  removed: FortressRemoved[];
  /** Another member took this instance out. */
  removedHere: boolean;
  /** A member said the fortress has a new phrase, which nobody in reach
   *  hands over, so the owner enters it here. */
  phraseChanged: boolean;
}

/** A member taken out of the fortress, by its app and device. */
export interface FortressRemoved {
  app: string;
  name: string;
  device: string;
}

export async function fetchFortress(): Promise<FortressState> {
  return json(await fetch('/api/fortress'));
}

/** joinFortress joins the fortress of a phrase, and the pairing moves along.
 *  A phrase that does not decode throws PhraseRejected, as joinConnect does. */
export async function joinFortress(phrase: string): Promise<FortressState> {
  const r = await post('/api/fortress/join', { phrase });
  if (!r.ok) throw await phraseRefusal(r);
  return json(r);
}

/** showFortressPhrase shows the phrase again, for the login password where one is set. */
export async function showFortressPhrase(password: string): Promise<{ phrase: string; qr?: QRMatrix }> {
  return json(await post('/api/fortress/phrase/show', { password }));
}

/** A member the phrase change did not reach. `app` is empty for one that
 *  never said which app it runs. */
export interface FortressLeft {
  app: string;
  device: string;
}

/** changeFortressPhrase gives the fortress a new phrase. `left` names the
 *  members out of reach, which still hold the old one. */
export async function changeFortressPhrase(password: string): Promise<{ phrase: string; qr?: QRMatrix; left: FortressLeft[] }> {
  return json(await post('/api/fortress/phrase', { password }));
}

export async function setFortressPermission(p: FortressPermissionState): Promise<FortressState> {
  return json(
    await fetch('/api/fortress/permissions', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(p),
    }),
  );
}

/** removeFortressMember takes another member out of the fortress. */
export async function removeFortressMember(id: string): Promise<FortressState> {
  return json(await fetch(`/api/fortress/members/${encodeURIComponent(id)}`, { method: 'DELETE' }));
}

/** leaveFortress takes this instance out of the fortress for good, also after
 *  stepping out; its pairing ends with it. */
export async function leaveFortress(): Promise<FortressState> {
  return json(await fetch('/api/fortress', { method: 'DELETE' }));
}

/** stepOutOfFortress takes this instance out of the fortress until it rejoins.
 *  The members keep its place, and the pairing goes on. */
export async function stepOutOfFortress(): Promise<FortressState> {
  return json(await fetch('/api/fortress/step-out', { method: 'POST' }));
}

/** rejoinFortress brings this instance back after stepping out, without the phrase. */
export async function rejoinFortress(): Promise<FortressState> {
  return json(await fetch('/api/fortress/rejoin', { method: 'POST' }));
}

/** openInstanceWindow asks for the one-time address of an instance's remote
 *  window and returns it from the root. A refusal throws an ApiError. */
export async function openInstanceWindow(id: string): Promise<string> {
  const r = await fetch(`/api/connect/members/${encodeURIComponent(id)}/window`, { method: 'POST' });
  return withBase('/' + (await json<{ path: string }>(r)).path);
}

/** openFortressMember asks for a tab on a member's web interface and returns
 *  its path below the base path. A refusal throws an ApiError whose code GlimStone's
 *  openRefusalText has words for. */
export async function openFortressMember(id: string): Promise<string> {
  return (await json<{ path: string }>(await fetch(`/api/fortress/open/${encodeURIComponent(id)}`, { method: 'POST' }))).path;
}

/** A line of a member's log, as the status contract has it. */
export interface FortressLogEntry {
  at: string;
  level: string;
  text: string;
}

/** What a member of the fortress reports about itself, its texts in the asked language. */
export interface FortressMemberStatus {
  report: {
    state: string;
    needsYou: { severity: string; text: string }[] | null;
    work: { title: string; progress?: number }[] | null;
    next: { title: string; at: string }[] | null;
  };
  /** Newest first. */
  log: FortressLogEntry[];
}

/** fetchFortressMemberStatus reads how a member is doing, for a member without pages of its own. */
export async function fetchFortressMemberStatus(id: string, lang: string): Promise<FortressMemberStatus> {
  return json(await fetch(`/api/fortress/members/${encodeURIComponent(id)}/status?lang=${encodeURIComponent(lang)}`));
}

/**
 * connectWS opens the live event stream, reconnects on its own and returns a
 * closer. `kinds` subscribes to just those broadcast types, and is sent again
 * on every reconnect because a fresh socket starts unfiltered; omitted, the
 * connection gets everything. Direct sends such as 'snapshot' arrive
 * regardless.
 *
 * `reportVisibility` tells the server whenever the page goes to the background
 * or comes back, which decides whether somebody is watching the captcha prompt
 * (hub.Watched). A connection that never reports is not counted as a viewer.
 *
 * In the desktop window the stream comes over Wails events instead of a
 * WebSocket (openDesktopStream), with the same messages and frames.
 */
export function connectWS(
  onMessage: (type: string, data: any) => void,
  kinds?: string[],
  reportVisibility = false,
  onDown?: () => void,
): () => void {
  // The window's way to the other instance carries no socket, so its lists
  // poll from the start rather than knock every few seconds.
  if (inRemoteWindow()) {
    const down = setTimeout(() => onDown?.(), 0);
    return () => clearTimeout(down);
  }
  let stream: LiveStream | null = null;
  let closed = false;
  const sendVisibility = () => {
    stream?.send(JSON.stringify({ type: 'visibility', visible: document.visibilityState === 'visible' }));
  };
  const handlers: StreamHandlers = {
    onOpen: () => {
      if (kinds && kinds.length > 0) stream?.send(JSON.stringify({ type: 'subscribe', kinds }));
      if (reportVisibility) sendVisibility();
    },
    onMessage: (raw) => {
      try {
        const m = JSON.parse(raw);
        onMessage(m.type, m.data);
      } catch {
        /* ignore */
      }
    },
    onClose: () => {
      if (closed) return;
      onDown?.();
      setTimeout(open, 1500);
    },
  };
  const open = () => {
    // A reconnect timer can fire after the caller has closed the stream.
    if (closed) return;
    stream = openDesktopStream(handlers) ?? openSocket(handlers);
  };
  if (reportVisibility) document.addEventListener('visibilitychange', sendVisibility);
  open();
  return () => {
    closed = true;
    if (reportVisibility) document.removeEventListener('visibilitychange', sendVisibility);
    stream?.close();
  };
}

function openSocket(h: StreamHandlers): LiveStream {
  const ws = new WebSocket(socketURL('/api/ws'));
  ws.onopen = h.onOpen;
  ws.onmessage = (e) => h.onMessage(e.data);
  ws.onclose = h.onClose;
  return {
    send: (frame) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(frame);
    },
    close: () => {
      ws.onmessage = null;
      ws.onclose = null;
      // Closing a socket that is still connecting logs a browser warning, so
      // a page that unmounts early lets the handshake finish first.
      if (ws.readyState === WebSocket.CONNECTING) ws.onopen = () => ws.close();
      else ws.close();
    },
  };
}

// VPN connections for downloads (internal/vpnconn). Each kind of download
// switched on goes through the one provider in use, and while it is down it
// waits rather than leave over the machine's own connection.

/** A value a provider's connect form asks for. */
export type VpnField =
  | 'config'
  | 'privateKey'
  | 'address'
  | 'accountNumber'
  | 'token'
  | 'username'
  | 'password'
  | 'location';

export type VpnConnState = 'idle' | 'connecting' | 'connected' | 'failed';

export interface VpnProvider {
  id: string;
  name: string;
  /** What the connect form asks for, in order. location may stay empty. */
  fields: VpnField[];
  portForwarding: boolean;
  /** The provider forwards a port only once the user requests it in their
   *  account; forwardedPort is then the torrent settings' port to request. */
  portManual?: boolean;
  /** Whether a login is stored, so a connect may send no fields and reuse it. */
  configured: boolean;
  /** The stored location. The form starts with it and sends it only once
   *  edited, so an emptied field clears it. */
  location?: string;
  state: VpnConnState;
  /** The address traffic leaves the tunnel by, while connected. */
  exitIp?: string;
  /** The port the provider forwards to the torrent client, while connected. */
  forwardedPort?: number;
  /** Where the forwarded port is reached, where a NAT-PMP gateway says so;
   *  the exit address otherwise. */
  forwardedAddress?: string;
  /** Why the last connect failed or the tunnel dropped. English, from the server. */
  error?: string;
  /** `error` as a value the interface words itself: vpn-config-invalid,
   *  vpn-config-no-dns, vpn-login-refused, vpn-timeout, vpn-dropped, vpn-device-limit,
   *  vpn-account-expired, vpn-location-unknown or vpn-resume-failed. */
  errorCode?: string;
  /** The WireGuard files kept for a provider that takes them, by name. The
   *  files themselves never come back to the page. */
  configs?: VpnConfig[];
  /** The ID of the file the tunnel holds or starts with. */
  configInUse?: string;
}

/** One WireGuard file a provider keeps, under the name the user gave it. */
export interface VpnConfig {
  id: string;
  name: string;
}

/** Which downloads go through the VPN while a provider is in use. */
export interface VpnRoutes {
  torrents: boolean;
  hosters: boolean;
  ytdlp: boolean;
  debrid: boolean;
  usenet: boolean;
}

export interface VpnState {
  /** The provider in use; '' while downloads use the machine's own connection. */
  active: string;
  routes: VpnRoutes;
  providers: VpnProvider[];
}

/**
 * vpnRoute calls the instance's VPN routes, and in development the
 * browser-side stand-in (lib/vpnMock.ts) where the instance has none. The
 * stand-in keeps the logins it is given in the clear.
 */
async function vpnRoute(path: string, init?: RequestInit): Promise<VpnState> {
  const r = await fetch(`/api/vpn${path}`, init);
  if (import.meta.env.DEV && (r.status === 404 || r.status === 405)) {
    const { mockVpn } = await import('./vpnMock');
    return mockVpn(path, init);
  }
  return json<VpnState>(r);
}

export const fetchVpn = (): Promise<VpnState> => vpnRoute('');

/** What a connect sends: the form's fields and, with a WireGuard file, the name it is kept under. */
export type VpnConnectFields = Partial<Record<VpnField | 'name', string>>;

/**
 * connectVpn makes `id` the provider the VPN uses, ending any other
 * connection. Empty fields keep the stored login.
 */
export const connectVpn = (id: string, fields: VpnConnectFields): Promise<VpnState> =>
  vpnRoute(`/${encodeURIComponent(id)}/connect`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ fields }),
  });

/** disconnectVpn ends the connection; downloads then use the machine's own one. */
export const disconnectVpn = (): Promise<VpnState> => vpnRoute('/disconnect', { method: 'POST' });

/** forgetVpn deletes a provider's stored login, disconnecting it first. */
export const forgetVpn = (id: string): Promise<VpnState> =>
  vpnRoute(`/${encodeURIComponent(id)}`, { method: 'DELETE' });

const configPath = (id: string, config?: string) =>
  `/${encodeURIComponent(id)}/configs${config === undefined ? '' : `/${encodeURIComponent(config)}`}`;

/** addVpnConfig keeps another WireGuard file for a provider; the tunnel stays on the one in use. */
export const addVpnConfig = (id: string, name: string, config: string): Promise<VpnState> =>
  vpnRoute(configPath(id), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, config }),
  });

/** renameVpnConfig gives a kept file another name. */
export const renameVpnConfig = (id: string, config: string, name: string): Promise<VpnState> =>
  vpnRoute(configPath(id, config), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name }),
  });

/** pickVpnConfig picks the file a provider connects with, at once while it is in use. */
export const pickVpnConfig = (id: string, config: string): Promise<VpnState> =>
  vpnRoute(`${configPath(id, config)}/use`, { method: 'POST' });

/** removeVpnConfig drops a kept file; the last one takes the provider's login with it. */
export const removeVpnConfig = (id: string, config: string): Promise<VpnState> =>
  vpnRoute(configPath(id, config), { method: 'DELETE' });

/** setVpnRoutes says which downloads go through the VPN. */
export const setVpnRoutes = (routes: VpnRoutes): Promise<VpnState> =>
  vpnRoute('/routes', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(routes),
  });
