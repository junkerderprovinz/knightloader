// Package core holds KnightLoader's shared domain types.
package core

import (
	"encoding/json"
	"time"
)

// Status is the lifecycle state of a download task.
type Status string

const (
	StatusCollected  Status = "collected" // staged in the link collector, not started
	StatusQueued     Status = "queued"
	StatusRunning    Status = "running"
	StatusPaused     Status = "paused"
	StatusExtracting Status = "extracting" // download finished, archive unpacking
	StatusDone       Status = "done"
	StatusError      Status = "error"
)

// Availability is what is known about the link itself, independent of any
// download attempt. A staged link can be known to be dead.
type Availability string

const (
	AvailUnknown Availability = ""        // not checked (or the resolver can't check)
	AvailOnline  Availability = "online"  // the host answered and the file is there
	AvailOffline Availability = "offline" // the host answered and the file is gone
	// AvailUncheckable is a host that was asked and would not say: a 429, a
	// 503, a transport error, or a resolver that cannot probe. Filing these as
	// offline would mark live links dead after one flaky minute.
	AvailUncheckable Availability = "uncheckable"
)

// DownloadMode is whether a transfer uses a paid account or goes out
// anonymously. It only applies to hoster links; for a plain file it is
// ModeUnknown and nothing is shown.
type DownloadMode string

const (
	// ModeUnknown means the question does not apply, as for a plain HTTP
	// file, a torrent or a media page.
	ModeUnknown DownloadMode = ""
	// ModeFree is a known hoster with no account behind it. An own client
	// handles the waiting and the captcha under the hoster's free limits.
	ModeFree DownloadMode = "free"
	// ModePremium is a hoster reached through an account: a debrid service, or
	// the user's own login at the hoster.
	ModePremium DownloadMode = "premium"
)

// Reason is why a task failed, as a value the app acts on; Error holds the
// sentence for people. A reconnect fires on an address-keyed limit and never
// on a 404. An unrecognised error stays ReasonUnknown rather than being
// guessed at.
type Reason string

// ReasonUnknown is an error nothing has classified.
const ReasonUnknown Reason = ""

// There is one value for each failure the app can really tell apart. The
// interface turns a reason into advice, and advice about the wrong problem
// gets acted on.
const (
	// ReasonGone is a 404 or 410.
	ReasonGone Reason = "gone"
	// ReasonAuth is missing or rejected credentials: a 401, a 403, or a 407
	// from a proxy.
	ReasonAuth Reason = "auth"
	// ReasonLimit is a used-up allowance: a 429, a 509, a spent daily
	// traffic quota. It is the one failure a new address can fix, which is
	// why reconnect keys on it.
	ReasonLimit Reason = "limit"
	// ReasonUnavailable is a host that is up but says "not now": a 502, 503
	// or 504, or maintenance.
	ReasonUnavailable Reason = "unavailable"
	// ReasonNetwork is the transport failing before an answer: DNS, a refused
	// or reset connection, a timeout.
	ReasonNetwork Reason = "network"
	// ReasonDiskFull is the destination out of space. Retrying is pointless
	// and the user can fix it, so it must not settle as a generic write
	// failure.
	ReasonDiskFull Reason = "diskFull"
	// ReasonUnsupported is no backend claiming the link.
	ReasonUnsupported Reason = "unsupported"
	// ReasonCaptcha is a backend stopping to ask a person.
	ReasonCaptcha Reason = "captcha"
	// ReasonCancelled is the run being called off from this side, by a
	// shutdown or a task removed mid-attempt.
	ReasonCancelled Reason = "cancelled"

	// The reasons below are set by the backend that hit them rather than by
	// the shared classifier (see Update.Reason and
	// internal/resolver/ytdlp/diagnose.go). Each has its own remedy.

	// ReasonBotCheck is a site refusing an address it thinks is automated.
	// Only a signed-in session clears it.
	ReasonBotCheck Reason = "botCheck"
	// ReasonMembersOnly is a video behind a membership the session lacks.
	ReasonMembersOnly Reason = "membersOnly"
	// ReasonSignInRequired is media the site shows a signed-in account only:
	// a private video, an age gate, a post behind a login.
	ReasonSignInRequired Reason = "signInRequired"
	// ReasonGeoBlocked is a site refusing this region. It is keyed to the
	// address, so no credential fixes it.
	ReasonGeoBlocked Reason = "geoBlocked"
	// ReasonDRM is encrypted media whose key only goes to a trusted player.
	ReasonDRM Reason = "drm"
	// ReasonExtractorBroken is the tool failing to read the page, almost
	// always because the site changed. A newer yt-dlp, which in the container
	// means a newer image, usually fixes it.
	ReasonExtractorBroken Reason = "extractorBroken"
	// ReasonUnsupportedPlayer is a page whose video plays in a player no
	// backend can read: all that was found on it were the page's own scripts,
	// styles and images.
	ReasonUnsupportedPlayer Reason = "unsupportedPlayer"
	// ReasonNoFFmpeg is a download that needs ffmpeg to merge, convert or embed
	// and finds none. Nothing on the site side changes that, so it waits for
	// ffmpeg to be installed.
	ReasonNoFFmpeg Reason = "noFFmpeg"
)

// Waiting is why a healthy queued task has not started. It is not a Reason,
// which belongs to a task that failed.
//
// Empty means nothing is holding it back. dispatchLocked sets it and
// recomputes it on every pass, so a cause that stops applying disappears on
// its own. WaitingPremium alone is also put on a collected link, see there.
type Waiting string

const (
	WaitingNone Waiting = ""
	// WaitingSlot is the global concurrency limit being full.
	WaitingSlot Waiting = "slot"
	// WaitingHost is this host's own limit being full while others are free.
	WaitingHost Waiting = "host"
	// WaitingForced is the smaller pool for forced downloads being full.
	// Raising MaxConcurrent does not move it.
	WaitingForced Waiting = "forced"
	// WaitingDisabled is the task's own switch being off.
	WaitingDisabled Waiting = "disabled"
	// WaitingSpare is a par2 recovery volume held back until a repair needs
	// it (see app.HeldSpare).
	WaitingSpare Waiting = "spare"
	// WaitingCaptcha is a challenge waiting for a person.
	WaitingCaptcha Waiting = "captcha"
	// WaitingAccount is every backend that claims the link having a benched,
	// invalid or expired account.
	WaitingAccount Waiting = "account"
	// WaitingQuota is the host's daily traffic being spent: its own login and
	// its free client wait for the refill. The account is fine, so it is not
	// WaitingAccount. The download starts by itself at the refill.
	WaitingQuota Waiting = "quota"
	// WaitingHalted is the queue being stopped, by the button or a timetable
	// window. Every queued task carries it.
	WaitingHalted Waiting = "halted"
	// WaitingDisk is the destination volume lacking room, either below the
	// configured floor or too small for this file plus the reserve. The fix
	// is the same either way, so there is one value. Nothing has failed; the
	// download starts once there is room.
	WaitingDisk Waiting = "disk"
	// WaitingVolume is the volume allowance for the period being used up with
	// the cap set to hold the queue. It differs from WaitingHalted because it
	// ends when the period restarts or the cap is raised, not on play.
	WaitingVolume Waiting = "volumeCap"
	// WaitingModule is the backend the link needs (yt-dlp, the torrent
	// engine, a hoster's own client) being switched off by its module switch. Falling through
	// to the direct download instead would save the hoster's web page.
	WaitingModule Waiting = "module"
	// WaitingPremium is premium only holding a link that nothing can fetch on
	// an account: an own client would fetch it in free mode. It ends once an
	// account for the hoster, or a debrid service carrying it, is added. A
	// collected link carries it too, so the collector says what starting it
	// would do.
	WaitingPremium Waiting = "premium"
	// WaitingFFmpeg is a yt-dlp download that failed for want of ffmpeg while
	// the desktop app was fetching one. It starts again once the fetch is
	// over, and settles as ReasonNoFFmpeg if the fetch failed.
	WaitingFFmpeg Waiting = "ffmpeg"
	// WaitingConnection is every proxy that may carry the task's host being
	// at its download limit. Going out over the machine's own address instead
	// would bypass the proxy the user chose for that host.
	WaitingConnection Waiting = "connection"
	// WaitingConflict is a file of the download's name already in its folder
	// while the collision policy is to ask. Task.Conflict describes that file,
	// and the download starts once a person has answered or the file is gone.
	WaitingConflict Waiting = "conflict"
)

// Conflict is the file a download would replace, as it stood when the
// dispatcher found it in the way.
type Conflict struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	// BothName is the name the download is written under if both are kept,
	// empty when every numbered name is taken.
	BothName string `json:"bothName,omitempty"`
}

// Origin is the intake path a link arrived by: the paste box, the watch
// folder, Click'n'Load, a container upload. Rules and the list use it; no
// download depends on it.
type Origin string

// DownloadedCheck says whether one link is checked against what this
// instance has downloaded before (see Task.DownloadedCheck).
type DownloadedCheck string

const (
	// DownloadedCheckSetting leaves it to the instance's switch.
	DownloadedCheckSetting DownloadedCheck = ""
	// DownloadedCheckOn checks the link with the switch off as well.
	DownloadedCheckOn DownloadedCheck = "on"
	// DownloadedCheckOff adds the link with the switch on as well.
	DownloadedCheckOff DownloadedCheck = "off"
)

// UnpackResult is how the last unpacking of a file's archive ended, as the
// task keeps it once the job that says so is gone.
type UnpackResult string

const (
	// UnpackNone is no unpacking that has ended since the file finished, or
	// since the last one started.
	UnpackNone UnpackResult = ""
	UnpackDone UnpackResult = "done"
	// UnpackFailed is a failure other than a missing password.
	UnpackFailed UnpackResult = "error"
	// UnpackPassword is a failure for want of the right password, kept apart
	// because it is the one with an obvious remedy.
	UnpackPassword UnpackResult = "password"
)

// UnpackOutput is one file or folder an unpacking created, with every file the
// unpacking wrote there. A file it holds later that is not among them, or not
// of that size, was put there by something else.
type UnpackOutput struct {
	Path string `json:"path"`
	// Files is the size of each file, by its path relative to Path: "." for an
	// output that is a file itself.
	Files map[string]int64 `json:"files"`
	// KeptBy names the tasks that recorded what lies in or around Path and
	// left the list with their files kept. While it names any, the output
	// stays: those files are the user's to keep.
	KeptBy []string `json:"keptBy,omitempty"`
}

// Update is a change to a task reported by a download backend. Empty fields
// are left untouched.
type Update struct {
	Status Status
	Name   string
	Size   int64
	Loaded int64
	Speed  int64
	Err    string
	// Retry, when set on an error, asks for another attempt after the delay
	// instead of settling the task.
	Retry time.Duration
	// KeepAddress says that a new address was already asked for on account of
	// this limit, so another reconnect would only cut the line again.
	KeepAddress bool
	// Final says on an error that another try would only repeat it and cost
	// something each time, such as an answered captcha that led nowhere.
	Final bool
	// Unsupported says the backend does not handle this link at all, as
	// opposed to failing to fetch it. Only this hands the task to the next
	// backend.
	Unsupported bool
	// HostDown says a service has switched off this link's site for a while.
	// The task moves on like Unsupported, and the service is passed over for
	// that site alone instead of being benched for every site.
	HostDown bool
	// BrowserCheck names the hoster whose own client met a browser check it
	// cannot pass, on an Unsupported that takes the task along.
	BrowserCheck string
	// Reason is a cause the backend itself recognised, and it wins over the
	// shared classifier in internal/app. Only the backend has seen its tool's
	// full output; Err is cut short. Empty means no opinion.
	Reason Reason
	// Code is how the backend words a failure the shared classifier cannot
	// place, such as a debrid service's refusal, and Params holds the values
	// that wording needs. A failure the classifier does place keeps the code
	// of its Reason, so the badge and the sentence agree.
	Code   ErrorCode
	Params map[string]string
	// Note is what the backend is doing now for a running task that is not
	// moving bytes, such as "Captcha recognition (rapidgator.net)". It is not
	// an error, so it is kept out of Err.
	Note string
	// Torrent carries swarm numbers, or nil from any other backend. It is a
	// pointer so an ordinary update does not overwrite a torrent's readings
	// with zeros.
	Torrent *TorrentStats
	// Remote is a debrid service's progress on a torrent it is still fetching
	// for this task. Like Note it describes the moment, so every update that
	// leaves it nil clears it.
	Remote *RemoteFetch
	// Declined says why a debrid service passed the torrent on, on an
	// Unsupported that takes the task along.
	Declined *Declined
	// Job is the job a debrid service holds for the task, sent whenever it
	// changes. A zero ServiceJob says the task holds none any more.
	Job *ServiceJob
	// File is the path the bytes are being written to. It is only set by a
	// backend that writes on this machine, and it can differ from Name when
	// the backend had to step around a file that was already there.
	File string
	// MagnetFiles is a magnet's file list, which comes with File once the
	// swarm has sent it (see Task.MagnetFiles).
	MagnetFiles []string
	// WorkFile is a file yt-dlp wrote on its way to the task's file (see
	// Task.WorkFiles).
	WorkFile string
	// OtherFiles are what a finished row wrote besides File, the further
	// languages of a subtitle row. They stay on the task as its WorkFiles.
	OtherFiles []string
	// TorrentFiles is every file of a torrent the torrent engine has
	// resolved, with the selection it runs with. It comes once, with the
	// resolve, so a torrent whose files nobody chose by hand keeps the choice
	// the file rules made.
	TorrentFiles []TorrentFile
}

// TorrentStats is one reading of a torrent's swarm, taken from gopeed's
// bt.Stats for the task.
type TorrentStats struct {
	Peers    int
	Seeds    int
	Ratio    float64
	Uploaded int64
	// SeedSeconds is how long the torrent has seeded since it finished.
	SeedSeconds int64
	// Seeding is derived: gopeed's Task.Uploading is set at creation for
	// every torrent, so seeding means that flag and a finished download.
	Seeding bool
	// AtTarget says the seeding stopped because it reached a seeding target,
	// as opposed to a start only to seed that failed.
	AtTarget bool
	// NotSeeded says why a torrent taken up only to seed was not seeded: a
	// file is missing, short or does not match the torrent, and the library
	// would have fetched it again. Its seeding is over.
	NotSeeded string
}

// RemoteFetch is a debrid service fetching a torrent onto its own servers
// before any byte of it comes here. Progress runs from 0 to 1.
type RemoteFetch struct {
	Progress float64 `json:"progress"`
	Speed    int64   `json:"speed,omitempty"`
	Seeds    int     `json:"seeds,omitempty"`
}

// Declined is a debrid service passing a torrent on to the next backend
// instead of fetching it, and why.
type Declined struct {
	// Service is the service's id, such as "realdebrid".
	Service string `json:"service"`
	// Code is why, for an interface to word in the reader's language. Empty
	// leaves it to Reason, which is in the service's own words then.
	Code   DeclineCode `json:"code,omitempty"`
	Reason string      `json:"reason,omitempty"`
}

// DeclineCode is why a debrid service passed a torrent on.
type DeclineCode string

const (
	// DeclinedPrivate is a torrent from a private tracker, whose passkey
	// must not reach the service.
	DeclinedPrivate DeclineCode = "private"
	// DeclinedNotCached is a torrent the service had not cached while only
	// cached ones may go there.
	DeclinedNotCached DeclineCode = "notCached"
	// DeclinedStalled is a service that made no progress on the torrent for
	// as long as the Torrents page allows.
	DeclinedStalled DeclineCode = "stalled"
)

// RepairStage is where the par2 check of a release stands.
type RepairStage string

const (
	// RepairWaiting is a check waiting for the release's other files, or for
	// another release's check to end.
	RepairWaiting   RepairStage = "waiting"
	RepairVerifying RepairStage = "verifying"
	// RepairFetching is a check waiting for the recovery files a repair needs,
	// which are being downloaded.
	RepairFetching  RepairStage = "fetching"
	RepairRepairing RepairStage = "repairing"
)

// RepairProgress is one reading of a release's par2 check. Progress runs from
// 0 to 1 within the stage. Damaged counts the blocks to rebuild once the
// check has found them, and Recovery the recovery blocks at hand for it,
// those being downloaded included.
type RepairProgress struct {
	Stage    RepairStage `json:"stage"`
	Progress float64     `json:"progress,omitempty"`
	Damaged  int         `json:"damaged,omitempty"`
	Recovery int         `json:"recovery,omitempty"`
}

// ServiceJob is the job a debrid service holds for a task while the files come
// here: the torrent it fetched.
type ServiceJob struct {
	// Slot is the account holding the job (resolver.SlotID).
	Slot string `json:"slot"`
	ID   string `json:"id"`
	// Owned says this instance added the job, so it deletes the job there
	// once the task has no more use for it. A job the account held before is
	// left alone.
	Owned bool `json:"owned,omitempty"`
	// Done counts the files of the job already here.
	Done int `json:"done,omitempty"`
	// Partial is where the next file was being written, so a restart can tell
	// what is left of it from somebody else's file.
	Partial string `json:"partial,omitempty"`
	// Probe says the job was added only to see whether the service has the
	// torrent cached, and is deleted unless the service has it ready at once.
	Probe bool `json:"probe,omitempty"`
}

// SeedMark is a torrent's ratio and seeding time at the moment its seeding
// targets start to count.
type SeedMark struct {
	Ratio       float64
	SeedSeconds int64
}

// Since is what a torrent's totals add up to from the mark on.
func (m SeedMark) Since(s TorrentStats) TorrentStats {
	s.Ratio -= m.Ratio
	s.SeedSeconds -= m.SeedSeconds
	return s
}

// ApplyTo writes one reading onto a task, zeros included.
func (s TorrentStats) ApplyTo(t *Task) {
	t.Peers = s.Peers
	t.Seeds = s.Seeds
	t.Ratio = s.Ratio
	t.Uploaded = s.Uploaded
	t.SeedSeconds = s.SeedSeconds
	t.Seeding = s.Seeding
}

// TorrentFile is one file inside a multi-file torrent and whether it is
// selected. The list hangs off Task because StatusCollected already means
// "staged, not started", and because a magnet's file list only arrives after
// the task exists.
//
// Path is the path inside the torrent, as the torrent states it. It comes
// from a stranger's file and must not be joined onto a local path without
// the containment check in internal/resolver/torrent.
type TorrentFile struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Selected bool   `json:"selected"`
}

// SelectedTorrentIndices returns the selected positions in files, the form
// gopeed takes. It returns nil both for no list and for everything selected,
// since gopeed reads an empty selection as "fetch all", and an empty list when
// nothing is selected, which a start refuses for the same reason.
func SelectedTorrentIndices(files []TorrentFile) []int {
	if len(files) == 0 {
		return nil
	}
	out := make([]int, 0, len(files))
	for i, f := range files {
		if f.Selected {
			out = append(out, i)
		}
	}
	if len(out) == len(files) {
		return nil
	}
	return out
}

// Task is one download in the queue. It is what the UI renders and the store persists.
type Task struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Name      string    `json:"name"`
	Package   string    `json:"package"`
	Resolver  string    `json:"resolver"`
	Size      int64     `json:"size"`   // total bytes, 0 = unknown
	Loaded    int64     `json:"loaded"` // bytes downloaded so far
	Speed     int64     `json:"speed"`  // bytes/s (0 when not running)
	Status    Status    `json:"status"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	// QueuedAt is when the link left the collector, the same moment for every
	// link of one start. Zero while it is still collected, and on a link that
	// was queued before this was recorded.
	QueuedAt time.Time `json:"queuedAt,omitzero"`

	// Dir overrides the download destination for this task; empty means the
	// folder derived from settings and package.
	Dir string `json:"dir,omitempty"`
	// Password is tried first when extracting this task's archive.
	Password string `json:"password,omitempty"`
	// Online is what a check said about the link.
	Online Availability `json:"online,omitempty"`
	// Retries counts attempts already made after a failure.
	Retries int `json:"retries,omitempty"`
	// NextTry is when an automatic retry is due (zero = none pending).
	NextTry time.Time `json:"nextTry,omitempty"`
	// MaxTries is how many automatic retries this failure gets, as
	// settings.RetryFor answered when it settled; Retries counts against it.
	// Zero means nobody has said, and the denominator is not shown. It is a
	// snapshot: raising the setting does not change rows that already failed.
	// Not persisted, since the policy may change while the process is gone.
	MaxTries int `json:"maxTries,omitempty"`
	// GaveUp marks a failure the app will not retry on purpose (a captcha, a
	// full disk, a "never" rule), as opposed to one that ran out of attempts.
	// It is a flag beside StatusError because a new Status would break every
	// exhaustive mapping, the store round trip and a rollback. The next
	// dispatch pass that meets the task clears it. Not persisted.
	GaveUp bool `json:"gaveUp,omitempty"`
	// StalledSince is when a running download last moved a byte, set once it
	// has stood still for settings.StallTimeout and zero otherwise. It is an
	// instant rather than a duration so it does not need rebroadcasting every
	// second. A stalled task is still running. Not persisted.
	StalledSince time.Time `json:"stalledSince,omitempty"`
	// StallRestarts counts the automatic stall restarts spent on this task,
	// against settings.StallMaxRestarts.
	StallRestarts int `json:"stallRestarts,omitempty"`
	// Priority lifts a task in the wait queue; higher runs first.
	Priority int `json:"priority"`
	// Position orders tasks of equal priority.
	Position int `json:"position"`
	// Checksum is what verification said about the finished file: empty when
	// nothing was checked, "ok" or "failed".
	Checksum string `json:"checksum,omitempty"`

	// Comment is a note a Packagizer rule attached for the person reading the
	// list. Nothing in the app reads it.
	Comment string `json:"comment,omitempty"`
	// Chunks is this download's connection count, from a rule or the row.
	// Zero means the global setting decides; a resolver's figure is a ceiling
	// on it, not a replacement.
	Chunks int `json:"chunks,omitempty"`
	// AutoExtract overrides the global extraction switch for this task. Nil
	// means no rule had an opinion, which differs from false.
	AutoExtract *bool `json:"autoExtract,omitempty"`
	// MatchedRules names the Packagizer rules that shaped this task, in the
	// order they fired.
	MatchedRules []string `json:"matchedRules,omitempty"`

	// FinishedAt is when the download settled as done, zero until then. Only
	// the store sets it, and clears it when a task leaves the done state, so a
	// restarted download does not keep its first finish time. See
	// store.stampFinish.
	FinishedAt time.Time `json:"finishedAt,omitempty"`
	// SeedingEnded is when a finished torrent last stopped seeding, at its
	// targets or at a shutdown, zero while it seeds and for anything that never
	// did. SeedingOver tells the two apart. The qBittorrent door reports the
	// time from FinishedAt to it as the torrent's seeding time when SeedSeconds
	// has nothing to say.
	SeedingEnded time.Time `json:"seedingEnded,omitzero"`
	// Enabled is the one way to park a link. A disabled link keeps its place
	// and progress, and nothing starts it, "resume everything" included, until
	// it is enabled again. It defaults to true in the column too, because a
	// false default would disable the whole queue on upgrade, and every place
	// that builds a Task sets it explicitly.
	Enabled bool `json:"enabled"`
	// Skipped parks a link without failing it. It is a flag rather than a
	// Status for the same reason as GaveUp.
	Skipped bool `json:"skipped,omitempty"`
	// SkipReason is why, in the app's own words.
	SkipReason string `json:"skipReason,omitempty"`
	// SkipCode is SkipReason as a value, for an interface that words it in the
	// reader's language, and SkipParams holds the values that wording needs.
	// Empty for a reason somebody wrote. Only a later hold replaces them, as
	// when the history holds a link the user restored past the filter.
	SkipCode   string            `json:"skipCode,omitempty"`
	SkipParams map[string]string `json:"skipParams,omitempty"`
	// Forced starts a task now, past the concurrency and per-host limits.
	Forced bool `json:"forced,omitempty"`
	// ConfirmDue is when the auto-confirm countdown holding this collected
	// link runs out, zero when none is. It is persisted so a restart counts
	// down again rather than leaving an unattended batch in the collector.
	ConfirmDue time.Time `json:"confirmDue,omitzero"`
	// DownloadPassword is the password a hoster asks for before handing over
	// the file. It is not Password, which is the archive password.
	DownloadPassword string `json:"downloadPassword,omitempty"`
	// ExpectedHash is a checksum supplied with the link, for when no sums
	// file comes with the download.
	ExpectedHash string `json:"expectedHash,omitempty"`
	// Connection is the outbound connection this download is routed over, by
	// the id proxycfg assigns. Empty is the machine's own connection.
	Connection string `json:"connection,omitempty"`
	// Host is the file host the link is on, which through a debrid service
	// differs from the resolver that fetched it.
	Host string `json:"host,omitempty"`
	// Source is the page a crawl found this link on.
	Source string `json:"source,omitempty"`
	// MirrorOf names the task this one is a second copy of, when
	// settings.KeepMirrors staged it rather than folding it away. Such a task
	// is staged disabled (see app.stageSibling).
	MirrorOf string `json:"mirrorOf,omitempty"`
	// Resumable is whether an interrupted transfer can continue. Nil means
	// nobody has asked yet, so no data-loss warning is shown for a transfer
	// that resumes fine.
	Resumable *bool `json:"resumable,omitempty"`
	// Filename is the name to write the file under when it is not the one the
	// backend would choose, which is how a rename rule reaches the disk.
	Filename string `json:"filename,omitempty"`
	// File is where this task's bytes are on disk, as the engine reported it
	// and as the app moved it since. It is what makes a leftover from an
	// earlier attempt this task's own to delete, and where the file is when
	// the engine could not use Name. Empty when nothing local was written.
	File string `json:"file,omitempty"`
	// WorkFiles are what yt-dlp wrote for a download that has not finished:
	// the streams it merges, which carry their .part and .ytdl files under
	// the same names, and the files it wrote beside them. yt-dlp names each
	// one once, so after a restart this is all that says what a removal with
	// files deletes. A finished download has none, apart from the further
	// languages of a subtitle row (see Update.OtherFiles). Not sent to the
	// interface.
	WorkFiles []string `json:"-"`
	// Variant is which form of the resource was picked, such as a yt-dlp
	// format, so a re-run fetches the same one.
	Variant string `json:"variant,omitempty"`
	// Media is the video a yt-dlp row downloads, as yt-dlp's download archive
	// names it (see dedupe.MediaKey), once its link or its probe has said. A
	// finished row is filed under it in the store's media archive, which is
	// how the same video is known again under another link. Side rows
	// (thumbnail, subtitles, description) have none, since fetching them is
	// not having the video.
	Media string `json:"-"`
	// DownloadedCheck is whether a link already downloaded is rejected, where
	// the way the link came decides that rather than the instance's switch:
	// a subscription checks its entries unless it allows repeats. It is
	// asked again once a probe names the file or the video. Not persisted,
	// as a restart asks nothing again.
	DownloadedCheck DownloadedCheck `json:"-"`
	// PickSent is what a variant row was sent to fetch, before a probe turned
	// its pick into one of the source's own tracks, so the same pick sent
	// again is known as this row and not downloaded twice.
	PickSent string `json:"pickSent,omitempty"`
	// VariantOff sets aside a collected variant row whose kind its host's
	// preset leaves out: kept, switched off and out of the collector's view,
	// so ticking the kind again brings the row back with its own pick.
	VariantOff bool `json:"variantOff,omitempty"`
	// Ext is a display-only file extension shown next to Name before a
	// download starts, since Name never carries one for a yt-dlp task. It is
	// set only where the extension is certain in advance (see
	// app_ytdlp_variants.go's applyProbeFormats); the backend's real name
	// supersedes it once the download runs.
	Ext string `json:"ext,omitempty"`
	// AvailableQualities is what the quality picker offers a probed yt-dlp
	// video source when no format is chosen: best and the resolution caps that
	// download a track of their own (see ytdlp.SourceQualities). Empty means
	// not probed yet.
	AvailableQualities []string `json:"availableQualities,omitempty"`
	// AvailableVideoFormats lists the containers and codecs a probed source's
	// video comes in, "best" first (see ytdlp.VideoContainers), for the format
	// picker. AvailableVideoTracks is every track in them by resolution, frame
	// rate and format (see ytdlp.VideoTracks), which the quality picker offers
	// once a format is chosen.
	AvailableVideoFormats []string `json:"availableVideoFormats,omitempty"`
	AvailableVideoTracks  []string `json:"availableVideoTracks,omitempty"`
	// AvailableAudioFormats lists the codecs a probed source's audio comes in,
	// "best" first (see ytdlp.AudioFormatsOf), so a lossy source is not
	// offered as flac. Empty means not probed yet. AvailableAudioTracks
	// is every audio track by format and bitrate (see ytdlp.AudioTracks), which
	// the bitrate picker offers once a format is chosen.
	AvailableAudioFormats []string `json:"availableAudioFormats,omitempty"`
	AvailableAudioTracks  []string `json:"availableAudioTracks,omitempty"`
	// AvailableAudioBitrates narrows the bitrates a conversion is offered at
	// to what the source's best audio track supports. Empty means not probed
	// yet.
	AvailableAudioBitrates []string `json:"availableAudioBitrates,omitempty"`
	// ProbeError is why a collected yt-dlp link's formats could not be read,
	// in yt-dlp's words, on its video and audio rows. Their pickers then offer
	// best alone rather than qualities the source may not have. A probe that
	// answers clears it.
	ProbeError string `json:"probeError,omitempty"`
	// AudioBitrate is the bitrate of an audio row whose format the source has
	// no track in and which is converted to it (yt-dlp's --audio-quality, e.g.
	// "192"), or a host preset's bitrate the probe has not matched to a track
	// yet (see ytdlp.ResolveAudioPick). Empty leaves it to the track or to
	// ffmpeg.
	AudioBitrate string `json:"audioBitrate,omitempty"`
	// AudioLang is the spoken language an audio row was asked for, where the
	// source has its audio in several (see ytdlp.Options.AudioLang). Empty
	// leaves it to the instance's setting.
	AudioLang string `json:"audioLang,omitempty"`
	// SponsorBlock is a yt-dlp row's own SponsorBlock choice, as the JSON of
	// a ytdlp.SponsorBlock, which this package cannot name. Nil leaves it to
	// the instance's setting.
	SponsorBlock json.RawMessage `json:"-"`
	// Series files a yt-dlp video row as an episode of a show, as the JSON of
	// a ytdlp.Series. Nil files it under its title.
	Series json.RawMessage `json:"-"`
	// Category is the id of the settings.Category this link is filed under,
	// or empty for the instance defaults.
	//
	// It is a reference, not a copy, so a category edit reaches every task not
	// yet started, and a deleted one leaves its tasks behaving as untagged
	// (settings.CategoryFor answers the zero category). The dead id is kept so
	// a category re-created under it picks its tasks back up. Only the folder
	// is copied, into Dir when the download starts.
	//
	// It lives on the task because a package is only a shared string here,
	// and one package often spans categories.
	Category string `json:"category,omitempty"`
	// ExtractDir is where the extracted content goes when a Packagizer rule
	// or the user named a folder. Empty falls back to Settings.ExtractMoveTo
	// (see app.extractMoveTarget). Dir is where the archive lands; this is
	// where its content goes.
	ExtractDir string `json:"extractDir,omitempty"`
	// ManualPackage marks a package the user chose by hand, which automatic
	// re-packaging must leave alone.
	ManualPackage bool `json:"manualPackage,omitempty"`
	// Reason is the typed cause of the current failure; Error is the sentence
	// beside it.
	Reason Reason `json:"reason,omitempty"`
	// RejectCode is Error as a value when the link filter or the tracker ban
	// refused to start the task, for an interface that words it in the
	// reader's language, and RejectParams holds the values that wording needs.
	// ClearFailure clears them with Error.
	RejectCode   string            `json:"rejectCode,omitempty"`
	RejectParams map[string]string `json:"rejectParams,omitempty"`
	// ErrorCode is Error as a value (see ErrorCode), and ErrorParams holds the
	// values its wording needs. SetError writes all three together, so a code
	// never outlives the sentence it was set for.
	ErrorCode   ErrorCode         `json:"errorCode,omitempty"`
	ErrorParams map[string]string `json:"errorParams,omitempty"`
	// Waiting is why a queued task has not started. It is recomputed by every
	// dispatch pass.
	Waiting Waiting `json:"waiting,omitempty"`
	// Conflict is the file in the way while Waiting is WaitingConflict, and
	// nil otherwise. Not persisted: the next dispatch pass looks again.
	Conflict *Conflict `json:"conflict,omitempty"`
	// Collision is a person's answer to that conflict, as a collide.Policy's
	// string form, and it outranks the category's policy for this task. Not
	// persisted, so a restart asks again about a file still in the way.
	Collision string `json:"-"`
	// Note is the backend's own word for what is happening now, such as
	// "Captcha recognition". See Update.Note.
	Note string `json:"note,omitempty"`
	// BrowserCheck names the hoster whose browser check made its own client
	// give this download to the next backend (see Update.BrowserCheck), until
	// it is done.
	BrowserCheck string `json:"browserCheck,omitempty"`
	// Mode says whether the download uses a paid account, for display only;
	// routing does not read it. It is not a Reason, which is
	// failure-only and cleared on requeue.
	Mode DownloadMode `json:"mode,omitempty"`
	// ResolverPin fixes this task to a backend; empty leaves the choice to
	// the dispatcher's ranking.
	//
	// It is separate from Resolver, which records where the task is now and
	// changes on every fallback; this is what the person asked for, and the
	// app never changes it. It names a service ("alldebrid") or one account
	// slot ("alldebrid#work"), as settings.ResolverOrder does.
	//
	// A pin does not outrank account health: a task pinned to a benched
	// account fails visibly rather than going out through another backend
	// (see app.pinFailureLocked).
	ResolverPin string `json:"resolverPin,omitempty"`
	// Origin is the intake path this link arrived by.
	Origin Origin `json:"origin,omitempty"`
	// AddedByAdmin records that somebody with every right added the link: the
	// signed-in owner, an admin token or the owner's browser extension. Only
	// such a task's downloads may carry the site sessions of the owner's
	// browsers, which a token that may only add and read must not reach.
	AddedByAdmin bool `json:"addedByAdmin,omitempty"`
	// FromClipboard records that a clipboard watch added the link with nobody
	// asked. A web page can write to the clipboard, so the task counts as the
	// owner's own only once the owner starts it (see app.OwnClipboardLinks).
	FromClipboard bool `json:"-"`
	// Reach is how far inside the network the requests for the link may go,
	// as the entrance that brought it allowed: an httpx.Scope plus one, or 0
	// for a link that may go as far as its own address.
	Reach int `json:"-"`
	// BrowserFile says the link is a plain file: one a browser was
	// downloading, or one yt-dlp's probe found nothing in but the file. It
	// is fetched as a plain file on every start, and under the browser's
	// name when it gave one (see app.LinkBatchOptions.File).
	BrowserFile bool `json:"browserFile,omitempty"`
	// ChangedAt is when this task last changed, for sorting by recent
	// activity.
	ChangedAt time.Time `json:"changedAt,omitempty"`
	// ArchivePart is the volume number inside a multi-volume set, or 0.
	ArchivePart int `json:"archivePart,omitempty"`
	// Unpack is how the last unpacking of this file's archive ended, on every
	// part of the set. It is persisted because the extraction jobs live in
	// memory, and after a restart it is all that says an archive was unpacked.
	Unpack UnpackResult `json:"unpack,omitempty"`
	// Unpacked is what unpacking this file's archive created, on every part of
	// the set, for a removal with files to take along. It can list thousands
	// of files, so the interface asks what such a removal would erase rather
	// than being sent it with every row.
	Unpacked []UnpackOutput `json:"-"`

	// The torrent fields stay zero for every other task. Peers, Seeds and
	// Seeding are live readings and not persisted. Ratio, Uploaded and
	// SeedSeconds are readings too, but they are saved, since the download
	// library forgets them on a restart and a torrent taken up again to seed
	// counts its targets from them.

	// Peers is how many peers the swarm has shown, seeding or not.
	Peers int `json:"peers,omitempty"`
	// Seeds is how many of those are connected and complete.
	Seeds int `json:"seeds,omitempty"`
	// Ratio is uploaded over downloaded.
	Ratio float64 `json:"ratio,omitempty"`
	// Uploaded is bytes sent to the swarm.
	Uploaded int64 `json:"uploaded,omitempty"`
	// UploadSpeed is bytes a second sent to the swarm now, a live reading like
	// Speed. It means something only while the torrent downloads or seeds.
	UploadSpeed int64 `json:"uploadSpeed,omitempty"`
	// SeedSeconds is how long the torrent has seeded, over every run.
	SeedSeconds int64 `json:"seedSeconds,omitempty"`
	// Seeding is a finished torrent still uploading. It is a flag beside
	// StatusDone, for the same reason as GaveUp, and a seeding task reads as
	// done everywhere.
	Seeding bool `json:"seeding,omitempty"`
	// SeedingOver says a finished torrent seeds no more: it reached a seeding
	// target, its files are gone, or somebody stopped its seeding. A shutdown
	// or a crash does not set it, so the next start takes the torrent up again
	// to seed.
	SeedingOver bool `json:"seedingOver,omitempty"`
	// SeedMark is where the seeding targets count from. It is zero until
	// somebody starts a torrent's seeding by hand, which seeds it to the
	// targets once more from the figures it had then.
	SeedMark SeedMark `json:"-"`
	// TorrentFiles is the multi-file selection. It is persisted, since it is
	// the user's decision and forgetting it would fetch excluded files. It is
	// not sent with the task: a torrent can list thousands of files, and every
	// progress tick would carry them all. The interface asks for them when a
	// row is opened (GET /api/tasks/{id}/torrent-files).
	TorrentFiles []TorrentFile `json:"-"`
	// TorrentFileCount is how many files the torrent has, once that is known,
	// which is what the interface needs to offer the row's files. Not
	// persisted; the app works it out from TorrentFiles or the link.
	TorrentFileCount int `json:"torrentFileCount,omitempty"`
	// TorrentMedia is the kind of file Play opens in a torrent of several
	// files, empty when it has none to open. It is set wherever TorrentFiles
	// changes, and the interface offers Play for such a torrent only with it.
	TorrentMedia string `json:"torrentMedia,omitempty"`
	// MagnetFiles is every file of a magnet's torrent, by its path inside the
	// torrent, as the swarm listed it. A .torrent keeps its list in its link,
	// but after a restart nothing else knows a magnet's, and removing it with
	// its files takes exactly these. It is not sent to the interface, which
	// has no use for a list that can run to thousands of paths.
	MagnetFiles []string `json:"-"`
	// Remote is set while a debrid service fetches this torrent for the task.
	// A service can take hours over a torrent it has not cached, and nothing
	// arrives here meanwhile. Not persisted.
	Remote *RemoteFetch `json:"remote,omitempty"`
	// Declined is the debrid service that passed this torrent on to the
	// backend that has it now, and why, until it is done.
	Declined *Declined `json:"declined,omitempty"`
	// Repair is set on the files of a release from the own Usenet servers
	// while its par2 check is not over, and nothing of the release is
	// unpacked or moved meanwhile. Not persisted: the Usenet job keeps how the
	// check ended, and a restart runs an unfinished one again.
	Repair *RepairProgress `json:"repair,omitempty"`
	// ServiceJob is the job a debrid service holds for this task. It is
	// persisted, so a restart carries on with that job and the files already
	// here rather than adding the torrent a second time.
	ServiceJob *ServiceJob `json:"serviceJob,omitempty"`
	// InfoHash and Trackers identify the torrent. They are set once at stage
	// time and persisted.
	InfoHash string   `json:"infoHash,omitempty"`
	Trackers []string `json:"trackers,omitempty"`
}

// ClearFailure forgets the current failure: its sentence, its typed cause and
// every code, so none of them labels the next attempt.
func (t *Task) ClearFailure() {
	t.SetError("", "", nil)
	t.Reason = ReasonUnknown
	t.RejectCode, t.RejectParams = "", nil
}

// SetError replaces the failure's sentence and the code it is worded by.
func (t *Task) SetError(text string, code ErrorCode, params map[string]string) {
	t.Error, t.ErrorCode, t.ErrorParams = text, code, params
}
