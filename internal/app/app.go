// Package app wires the store, engine, resolver registry and WebSocket hub into
// one coordinator. It owns task state; a download backend reports changes, the
// app persists them and broadcasts them.
//
// The package is split by subject: this file holds the App and its lifecycle,
// app_links.go the way a link becomes a task, app_queue.go the wait queue,
// app_dispatch.go the handover to a backend and what it reports back,
// app_tasks.go per-task edits and persistence, app_extract.go unpacking,
// app_bulk.go operations on a selection, app_boot.go restart recovery and
// housekeeping, app_mirror.go second copies of a file, and app_accounts.go the
// credentials and the backend routing they decide.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/browsercheck"

	"github.com/junkerderprovinz/knightloader/internal/access"
	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/afterdownload"
	"github.com/junkerderprovinz/knightloader/internal/apitoken"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/clipwatch"
	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/crawler"
	"github.com/junkerderprovinz/knightloader/internal/debriddrive"
	"github.com/junkerderprovinz/knightloader/internal/dedupe"
	"github.com/junkerderprovinz/knightloader/internal/engine"
	"github.com/junkerderprovinz/knightloader/internal/eventprog"
	"github.com/junkerderprovinz/knightloader/internal/federation"
	"github.com/junkerderprovinz/knightloader/internal/feed"
	"github.com/junkerderprovinz/knightloader/internal/fortress"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/hub"
	"github.com/junkerderprovinz/knightloader/internal/idleaction"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/knightloader/internal/mcpclient"
	"github.com/junkerderprovinz/knightloader/internal/mediahook"
	"github.com/junkerderprovinz/knightloader/internal/mediatools"
	"github.com/junkerderprovinz/knightloader/internal/netproxy"
	"github.com/junkerderprovinz/knightloader/internal/notify"
	"github.com/junkerderprovinz/knightloader/internal/pathvars"
	"github.com/junkerderprovinz/knightloader/internal/playback"
	"github.com/junkerderprovinz/knightloader/internal/protector"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
	"github.com/junkerderprovinz/knightloader/internal/reconnect"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
	"github.com/junkerderprovinz/knightloader/internal/resolver/hostheaders"
	"github.com/junkerderprovinz/knightloader/internal/resolver/mega"
	"github.com/junkerderprovinz/knightloader/internal/resolver/onefichier"
	"github.com/junkerderprovinz/knightloader/internal/resolver/remotefs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torbox"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
	"github.com/junkerderprovinz/knightloader/internal/rules"
	"github.com/junkerderprovinz/knightloader/internal/schedule"
	"github.com/junkerderprovinz/knightloader/internal/script"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
	"github.com/junkerderprovinz/knightloader/internal/socks5"
	"github.com/junkerderprovinz/knightloader/internal/store"
	"github.com/junkerderprovinz/knightloader/internal/throttle"
	"github.com/junkerderprovinz/knightloader/internal/update"
	"github.com/junkerderprovinz/knightloader/internal/vpnconn"
	"github.com/junkerderprovinz/knightloader/internal/watch"
	"github.com/junkerderprovinz/parleyport/kit/lan"
	"github.com/junkerderprovinz/parleyport/kit/signin"
)

// backend is a download backend, such as the embedded Gopeed engine. Every
// backend reports progress through the app's onUpdate callback.
type backend interface {
	Download(taskID, url string, headers map[string]string, conns int)
	Pause(taskID string)
	Resume(taskID string)
	Remove(taskID string, deleteFiles bool)
}

// probeTimeout bounds one collector HEAD. The user is waiting at the paste box,
// and a host that accepts the connection and then stalls must not decide how
// long staging takes.
const probeTimeout = 10 * time.Second

// ytdlpProbeTimeout bounds one yt-dlp title probe (probeYtdlpTitle). It is
// longer than probeTimeout because yt-dlp starts a process and often fetches
// and parses the whole page before it can answer. The figure is an estimate,
// not a measurement.
const ytdlpProbeTimeout = 20 * time.Second

// doer is the part of an HTTP client the probe uses, so a test can answer
// without leaving the machine.
type doer interface {
	Do(*http.Request) (*http.Response, error)
}

type App struct {
	Store    *store.Store
	Engine   *engine.Engine
	Hub      *hub.Hub
	Registry *resolver.Registry
	Accounts *accounts.Store
	// VPN is the connection the torrent engine goes through.
	VPN        *vpnconn.Manager
	Settings   *settings.Store
	Federation *federation.Manager
	// SignIn is the kit's sign-in: the password, two-factor, passkeys,
	// sessions and API tokens.
	SignIn    *signin.Auth
	signInEnd atomic.Pointer[signInEnding]
	// Ending is held for writing while KnightLoader ends its own ways in
	// after the kit ended its own, and for reading while a request makes
	// one, so nothing made slips past a reset.
	Ending sync.RWMutex
	// APITokens keeps the MCP clients' tokens, and until the kit ends one of
	// the old ways in, the tokens it took over from it.
	APITokens *apitoken.Store
	// MCPClients are the assistants set up to reach /mcp, each with a token
	// of its own.
	MCPClients *mcpclient.Store
	// Scripts runs the user's automation snippets in a goja sandbox (see
	// internal/script). It subscribes to Events like any other consumer.
	Scripts *script.Host
	// Events is the app's event bus; app_script.go is where the app publishes.
	Events *script.Bus
	// EventTargets turns a firing into an HTTP request to a configured
	// address. It owns one goroutine per enabled target and must be closed
	// (see app_notify.go).
	EventTargets *notify.Dispatcher
	// EventPrograms starts a configured program on an event. It owns one
	// goroutine per enabled program and must be closed (see app_eventprog.go).
	EventPrograms *eventprog.Dispatcher
	// FortressLog keeps the latest events for the members of the fortress and
	// the dashboards that read /api/fortress/v1/log.
	FortressLog *fortress.Log
	// Throttle is the shared bandwidth allowance for everything downloading
	// through the loopback proxy.
	Throttle *throttle.Limiter
	// Crawler turns a pasted page into the files it links to.
	Crawler crawler.Crawler
	// Reconnector asks the router for a new public address, which is the only
	// thing that lifts a hoster limit keyed to the one this box has.
	Reconnector *reconnect.Reconnector
	// reconnectedAt is the last reconnect a download's limit led to, and
	// reconnectedFor the same per host until a download from it finishes.
	// Guarded by mu.
	reconnectedAt  time.Time
	reconnectedFor map[string]time.Time

	// ClipWatch is the clipboard watchers sending their links here, so a watch
	// switched on anywhere in the group can name the others.
	ClipWatch *clipwatch.Registry

	// MediaHooks calls the address a category points at once a package filed
	// there has finished and its files are in place (see app_mediahook.go).
	MediaHooks *mediahook.Runner

	// AfterDownload starts the ArrowLoop job a category names once a package filed
	// there has landed (see app_afterdownload.go).
	AfterDownload *afterdownload.Runner
	// joined is the fortress this instance is in, nil until it joins one.
	joinedMu sync.Mutex
	joined   afterdownload.Fortress
	// ToHost turns a folder this process sees into the path the host knows it
	// by, for a job another container sets up on the same folder. Nil reads
	// this process's mount table (hostpath.ToHost).
	ToHost func(dir string) (string, error)

	// Playback asks the media servers what is playing and holds quiet mode
	// while something counts (see app_playback.go).
	Playback *playback.Watcher

	// Probe is the client the collector's HEAD requests use to learn a staged
	// link's size and whether it still exists. It is a field so tests that
	// stage links do not race a real DNS lookup.
	Probe doer

	// DebridDrive serves what is on the debrid accounts read-only over WebDAV
	// (see app_debriddrive.go).
	DebridDrive *debriddrive.Drive

	// DataDir is the directory New was given. Backup and restore need the
	// directory itself, since internal/backup stages a restore beside it.
	DataDir string

	// AppKey seals the secrets in DataDir; nil leaves them unsealed (see
	// app_appkey.go).
	AppKey *appkey.Key

	// Box keeps AppKey and ties it to the passwords (app_lockbox.go). It is
	// nil in an app opened with New or NewWithKey.
	Box *lockbox.Box

	// BackupLock is what every backup is locked with.
	BackupLock *backup.Lock

	// MasterLock locks the desktop app's window and API with the app's
	// password; nil on a server.
	MasterLock *masterkey.Guard

	// RequestExit is how the quit, restart and restore routes ask whatever
	// embeds this App to stop the process; App owns no server or signal loop.
	// Nil means not supported here, which is the case in tests and on the
	// desktop build, whose tray has its own path to Close.
	//
	// restart only changes the log line and the API's answer; the shutdown is
	// the same, since quit and restart cannot be told apart outside a
	// supervised deployment (see cmd/knightloader/main.go). It returns false
	// when a shutdown is already under way.
	RequestExit func(restart bool) bool

	// UpdateReady, set on the desktop build only, returns the version the
	// desktop app has put in place for its next start, or "" while there is
	// none. A container updates through its deployment instead (see
	// internal/update).
	UpdateReady func() string
	// InstallUpdate, set on the desktop build only, fetches the newest release
	// now rather than at the daily check, in the background, and
	// UpdateProgress says how far it has come.
	InstallUpdate  func() error
	UpdateProgress func() update.Progress
	// UpdateCheck, set on the desktop build only, asks the source its updates
	// come from whether a newer release is out. Without it the check asks
	// GitHub.
	UpdateCheck func(ctx context.Context) update.Info
	// RestartIntoUpdate, set on the desktop build only, ends the program and
	// starts the version UpdateReady names. It returns false when a shutdown
	// is already under way.
	RestartIntoUpdate func() bool
	// RequestSuspend, set on the desktop build only, puts the machine to sleep
	// for the end-of-queue "suspend" action. The per-OS calls live in
	// desktop/power_*.go.
	//
	// It is separate from RequestExit because sleeping is not quitting, and a
	// container that can exit cannot sleep its host. Which actions are offered
	// follows from which of these fields are wired
	// (internal/idleaction.Capabilities).
	//
	// The error carries the operating system's words verbatim: on Linux a
	// policy refusal reads "Interactive authentication required", which says
	// what to fix.
	RequestSuspend func() error

	// CnL is the Click'n'Load listener the embedding started, nil where it
	// started none. The server and the desktop build both set it. Its switch is
	// not persisted: KL_CNL is the deployment's decision, and switching the
	// listener off is an in-process pause on top of it.
	CnL *cnl.Listener

	// ctx is cancelled by Close. It bounds work that outlives its caller: a
	// reconnect can hold the line for its whole timeout, and a shutdown must
	// neither wait for a router nor fire a reboot command on its way out.
	ctx    context.Context
	cancel context.CancelFunc

	// sched applies the user's timetable to the queue. It owns one goroutine and
	// is the only writer of the speed limit, so a saved settings page cannot lift
	// a nightly cap that is still in force.
	sched *schedule.Runner
	// suspendMu makes a suspension's stored record and the runner's copy one
	// step, so two requests at once cannot leave the store saying one thing and
	// the running process doing the other until the next restart.
	suspendMu sync.Mutex

	// idleAction carries out the configured end-of-queue action after its
	// cancellable countdown (see app_idle.go). It owns one goroutine.
	idleAction *idleaction.Controller

	// idleRuns records what the last end-of-queue action did and holds the
	// runner the command action uses (see app_idle_command.go). Its zero value
	// is ready to use. It has its own lock rather than a.mu because it is
	// taken inside a spawned goroutine.
	idleRuns idleRunLog

	// delivering counts the finished downloads whose checksum or move out of
	// the working folder is still under way (see Working).
	delivering atomic.Int32

	// wg counts the long-lived goroutines this package starts. Close waits on
	// it because they write to the store, which closes on the way out.
	// Download goroutines are not counted; boot repairs what they leave.
	wg sync.WaitGroup

	// closeMu guards closing only. mu is held by callers that reach spawn on
	// the way out (dispatchLocked, unpackLocked), so registering work under mu
	// would deadlock. closing makes "still accepting work?" and "count me in"
	// one step; see track.
	closeMu sync.Mutex
	closing bool

	// rewireMu serializes rewireBackends. bmu cannot, since a rewire waits on
	// the network and every backendFor would wait with it.
	rewireMu sync.Mutex

	ytdlp backend // yt-dlp media backend, nil unless the yt-dlp binary is present
	// ytdlpRuns is the one yt-dlp backend, which ytdlp is while the binary
	// runs. Every rewire keeps it, since the downloads it started are paused
	// and removed through it.
	ytdlpRuns *ytdlp.Backend
	// torbox is the default TorBox account's backend, nil unless configured.
	// Every TorBox account is also in debrid under its slot id, which
	// backendFor reads first, so this only answers for a task recorded as the
	// bare "torbox".
	torbox backend
	// debrid holds one backend per configured debrid account, keyed by its
	// resolver slot id: "alldebrid" for the default account, "alldebrid#work"
	// for a second login (see resolver.SlotID).
	debrid map[string]backend
	// remotefs fetches ftp, ftps and sftp links and hands WebDAV ones to the
	// engine. It is never nil after rewireBackends, since an anonymous FTP
	// archive needs no credential or binary, and a rewire keeps the same one
	// so its running transfers stay within reach of Pause and Remove.
	remotefs *remotefs.Backend
	// mega downloads MEGA links itself. Like remotefs it lives across rewires,
	// and its resolver shares its API client.
	mega *mega.Backend
	// fichier fetches free 1fichier links. It too lives across rewires, and
	// its resolver shares its page client.
	fichier *onefichier.Backend
	// own are the hosters KnightLoader signs in to itself (see ownHoster).
	// They live across rewires, which hand them the logins.
	own []*ownHoster
	// xfsBackends fetch the links of the XFileSharing hosters, by resolver
	// id, on the user's login when it has premium. They too live across
	// rewires, and each resolver shares its backend's client.
	xfsBackends map[string]*xfs.Backend
	// hosters are the clients for Pixeldrain, Gofile, Mediafire, Krakenfiles,
	// Workupload and the cloud shares, by resolver id. They too live across
	// rewires.
	hosters map[string]hosterClient

	dlDir string           // where engine + yt-dlp downloads land (extraction source)
	proxy *netproxy.Server // loopback proxy the engine downloads through
	// vpnProxy is the loopback proxy into the VPN tunnel (app_vpn.go).
	vpnProxy *netproxy.Server
	// ytdlpProxy is the loopback proxy every run of yt-dlp goes through
	// (app_ytdlp_way.go).
	ytdlpProxy *netproxy.Server
	// torrentProxy is the SOCKS5 proxy into the VPN tunnel that qBittorrent
	// goes through while torrents go through the VPN (app_vpn.go).
	torrentProxy *socks5.Server
	// torrentsVPN is whether torrents went through the VPN when applyVPN
	// last ran.
	torrentsVPN atomic.Bool
	usenetDial  *usenetDialer
	// probesWaiting counts the yt-dlp look-ups waiting for a slot.
	probesWaiting atomic.Int32

	// vpnApply lets one applyVPN run at a time.
	vpnApply sync.Mutex
	// usenetVPN is whether Usenet went through the VPN when applyVPN last ran.
	usenetVPN atomic.Bool
	// hostersVPN and ytdlpVPN are the same for hosters and yt-dlp.
	hostersVPN, ytdlpVPN atomic.Bool
	// cnlContainer is set while a container posted through Click'n'Load is
	// being opened.
	cnlContainer atomic.Bool

	// wmu serialises changes to watcher, which is replaced whenever the watched
	// folders change. The pointer itself is atomic so that a reader never waits
	// behind a save whose Apply is probing a share.
	wmu     sync.Mutex
	watcher atomic.Pointer[watch.Watcher]
	// watchOverlaps is what applyWatchFolders last found (see WatchOverlaps).
	watchOverlaps atomic.Pointer[[]settings.WatchOverlap]

	// fmu guards feeds, the RSS/Atom subscriptions. It is separate from wmu
	// because applyWatchFolders probes shares and applyFeeds reads the store,
	// and neither should wait on the other.
	fmu   sync.Mutex
	feeds *feed.Runner

	// smu guards selfServe, this instance's fully wired HTTP handler. It is set
	// by api.Handler as its last step, so earlier readers see "not ready", and
	// the relay's inbound proxy (routes_relay.go) uses it to answer a sibling
	// exactly as this instance answers its own UI.
	smu       sync.RWMutex
	selfServe http.Handler
	// applyMu serializes afterSettingsChange.
	applyMu sync.Mutex
	// savedHooks run after every saved settings document; see OnSettingsSaved.
	hookMu     sync.Mutex
	savedHooks []func(settings.Settings)
	// discovery is the multicast announce/listen service, nil unless a main
	// package enabled it (buildinfo.DiscoveryEnabled).
	discovery *lan.Service

	// bmu guards the backend fields above. It is separate from mu because
	// re-wiring makes network calls, and task state must not wait for those.
	bmu sync.RWMutex

	// claims keeps the direct download, the HTTP fallback and yt-dlp off the
	// hosts they would fetch a page from (see app_claims.go).
	claims hostClaims

	// rmu guards the compiled rule sets, which are replaced wholesale whenever
	// the settings are saved and never edited in place. It is separate from mu
	// because the filter is consulted while a link is being staged, and that must
	// not queue behind whatever the task list is doing.
	rmu       sync.RWMutex
	pkgRules  *rules.Matcher
	pkgProb   []rules.Problem
	filtRules *rules.Matcher
	filtProb  []rules.Problem

	// saveMu orders the publishing of task copies, against removeTask's delete
	// and against each other (see publish). It is taken before mu, never under
	// it.
	saveMu sync.Mutex
	// saved and shown hold, per task, the revision of the newest copy written
	// to the store and of the newest one broadcast. Under saveMu.
	saved map[string]uint64
	shown map[string]uint64

	// folders keeps the dispatcher's answers about which folders lead into
	// the data folder (see dataFolderOfLocked).
	folders folderVerdicts

	mu sync.Mutex
	// halted stops the dispatcher from handing anything new to a backend.
	// Running downloads keep running: this is a queue switch, not a kill
	// switch, and a stop that abandons half-written bytes is a different
	// button with a different warning.
	halted bool
	// manualHalt is the halt the user set by hand, kept apart from halted because
	// a schedule window writes that one too. It is the base the timetable is
	// evaluated against, so a stop made at 03:00 is still in force when a window
	// ends at 06:00 instead of being lifted by it.
	manualHalt bool
	// scriptHalt marks a manualHalt a script made, which a script may lift
	// again. Every other write to manualHalt clears it.
	scriptHalt bool
	// budget is the speed limit shared out between the backends (see
	// app_budget.go).
	budget budget
	// limitInForce is the limit the timetable last put in force; a window can
	// carry its own. Negative means no window has spoken and settings decide,
	// since zero means unlimited.
	limitInForce int64
	// scheduleBaseHalt is the manualHalt scheduleBase last handed the schedule
	// runner, so applySchedule can tell an answer computed before a hard stop
	// from one computed after it.
	scheduleBaseHalt bool
	// quiet is the second set of limits and its switch (see app_quiet.go).
	quiet quietState
	// dupes answers "is this link already in the list". It is not safe for
	// concurrent use, so every call to it happens under mu.
	dupes *dedupe.Set
	// downloaded is the download history as a mirror set (see
	// app_downloaded.go). It has a lock of its own.
	downloaded downloadedIndex
	// picker chooses which configured connection carries a download. It is
	// rebuilt on every settings save, which also settles the bans against the
	// new rows (see proxycfg.NewPicker). Nil means this machine's own address.
	// Read under mu.
	picker *proxycfg.Picker
	// bans outlives every picker, so a connection refused by a host does not get
	// a clean slate every time the user saves an unrelated setting.
	bans *proxycfg.Bans
	// skipped is the trace of links that never became tasks, newest last.
	skipped []SkippedLink
	// stopMark is the task whose completion halts the queue: "finish this,
	// then stop".
	stopMark string
	tasks    map[string]*core.Task
	// revision is the last one copyLocked handed out.
	revision uint64
	queue    []string        // task IDs waiting for a slot, FIFO with per-host skip-ahead
	active   map[string]bool // dispatched and not yet terminal/paused
	// runningSent is the in-flight count the last announced queue state carried.
	runningSent int
	// queueSendMu keeps a queue state read before another from going out after
	// it.
	queueSendMu sync.Mutex
	started     map[string]bool // ever handed to a backend (Resume vs fresh Download)
	// rerouting holds the engine transfers being moved onto another route,
	// by engine id (see keepOnRoute).
	rerouting map[string]bool
	// fellBack holds the tasks a backend has handed down the chain in this
	// process, each with the backends ranked above where the chain led. Their
	// recorded backend is where the chain led rather than an earlier pick, so
	// dispatch keeps it and never goes back to those (see rerankLocked and
	// chainFromLocked). A backend wired since is not among them. It is not
	// stored: after a restart the backend that refused is asked once more.
	fellBack map[string]map[string]bool
	// browserHeaders holds the request headers a browser handed over with a
	// download it gave up, by task id (see app_browserheaders.go). Memory only.
	browserHeaders map[string]hostheaders.Set
	// renamed holds the finished downloads a rename moved off the path their
	// backend recorded, where another download's file may have landed since.
	// Their backend is not left to delete files by that record (see
	// removeTask). Memory only, since the engine forgets its downloads on a
	// restart. Built on first use.
	renamed map[string]bool
	// preflights holds, by task id, the start whose header preflight runs off
	// the lock, and preflightSeq numbers those starts (see resolveLocked).
	preflights   map[string]uint64
	preflightSeq uint64
	// moving holds the tasks being taken off their old backend, by
	// PinResolver or by a fallback down the chain (see handOnLocked).
	// Dispatch leaves them where they are until that backend has let go, so
	// the next one cannot start beside it.
	moving map[string]bool
	// relocating holds the tasks whose folder a package rename is moving,
	// placing counts per task the deliveries out of the working folder under
	// way, and handing the starts on their way to a backend, which handed
	// signals the end of (see app_packagefolder.go). All are built on first
	// use.
	relocating map[string]bool
	placing    map[string]int
	handing    map[string]int
	handed     *sync.Cond
	// movedFiles holds the finished downloads whose file the app moved off the
	// path their backend recorded: renamed, delivered, or moved with their
	// package's folder. Another download may land on that path, so their
	// backend does not delete files by that record (see removeTask). Memory
	// only, since the backends forget the record on a restart. Built on first
	// use.
	movedFiles map[string]bool
	// startNow holds the links "Start now" was pressed for, until their
	// download ends or somebody pauses, resumes or removes them. They alone
	// leave a stopped queue. Forced
	// cannot say it, since it is stored: a queue held at boot or by the hard
	// stop would let every forced link out.
	startNow map[string]bool
	// seedSaved is when each seeding torrent's figures were last written to
	// the store, which a poll does only once in seedSaveEvery. Built on first
	// use.
	seedSaved map[string]time.Time
	// tally counts what the torrent engine moves, for the overview.
	tally *torrentTally
	// siteBench is when a service may be asked about a site again after it
	// said it has switched that site off or used up its volume for it (see
	// benchSiteLocked). Under mu.
	siteBench map[serviceSite]siteBan
	// quotaHold is a host whose own daily allowance is spent, keyed by its
	// canonical site. Its own client waits until the time;
	// other hosts are not in the map. Under mu.
	quotaHold map[string]ownQuota
	// quotaResumed is a host whose downloads were put back once this process
	// saw traffic, so a later reading does not start them all again. Under mu.
	quotaResumed map[string]bool
	// listLoaded is set once the boot has put every stored task into tasks,
	// for an account check that answers sooner. Under mu.
	listLoaded bool
	// quotaTimer is the armed release of each held host. Under mu.
	quotaTimer map[string]*time.Timer
	// stamps hands out the CreatedAt of every link that enters the list. It
	// has its own lock.
	stamps stagedAt
	// unpack is the extraction worker: the jobs, their order and the goroutine
	// that runs them. It is built on first use (see unpackLocked).
	unpack *unpackState
	// probed is the last yt-dlp format list per link URL, so a quality picked
	// after the probe gets its own extension and size without asking the host
	// again. Read and written under mu, built on first use.
	probed map[string][]ytdlp.FormatEntry
	// reprobing holds the links reprobeYtdlp is asking about, under mu.
	reprobing map[string]bool
	// linkProbes are the yt-dlp probes under way or answered lately, per link
	// URL, under mu (see linkProbe).
	linkProbes map[string]*probeCall
	// iconCache is the hoster-icon cache (app_hostericons.go), embedded so its
	// fields stay in that file. It is built on first use.
	iconCache
	// offlineHosterState is which offline hosters answer again
	// (app_offlinehosters.go), the same way.
	offlineHosterState
	// trackerListState is the public tracker list (app_torrentrules.go), the
	// same way.
	trackerListState
	// torrentPickState orders changes to a torrent's files
	// (app_torrentselect.go), the same way.
	torrentPickState
	// mediaToolsState describes yt-dlp and ffmpeg on this machine
	// (app_mediatools.go). It is built on first use.
	mediaToolsState
	// componentsState is when each component was last asked after, and
	// how far Update now has come (app_components.go).
	componentsState
	// qbitState is the qBittorrent this app runs (app_qbitengine.go).
	qbitState
	// crossSeedState seeds finished torrents on more trackers
	// (app_crossseed.go).
	crossSeedState
	// resealing lets one Reseal run at a time.
	resealing sync.Mutex
	// autoBackup is the backup schedule's run in this process
	// (app_backup.go).
	autoBackup autoBackupRunner
	// torrentFiles routes the engine's reports on the files of a torrent a
	// debrid service fetched (app_debridtorrents.go).
	torrentFiles torrentParts
	// serviceRuns holds what each account's torrent backend is fetching, so a
	// rewire's new backend carries on with it (app_debridtorrents.go).
	serviceRuns serviceRuns
	// debridHandovers and torboxHandovers hold which links each account's
	// backend has handed to the engine, so a rewire's new backend can still
	// pause and remove them (app_accounts.go).
	debridHandovers perSlot[debrid.Handovers]
	torboxHandovers perSlot[torbox.Handovers]
	// protectorOnce builds protectors, which opens Filecrypt and Keeplinks
	// pages (app_protector.go).
	protectorOnce sync.Once
	protectors    *protector.Opener
	// browsing is the protected page the sign-in browser opens, while one
	// waits for a person to bring it up past its browser check.
	browsing atomic.Pointer[string]
	// browserCheckOnce builds browserChecks, which the hoster clients read
	// the pages of a site behind a browser check through
	// (app_browsercheck.go).
	browserCheckOnce sync.Once
	browserChecks    *browsercheck.Transport
	// browserCheckWindow is the window it reads them in, nil without a browser.
	browserCheckWindow atomic.Pointer[signinbrowser.Manager]
}

// New opens the app in dataDir without an app key.
func New(dataDir string) (*App, error) {
	return NewWithKey(dataDir, nil)
}

// NewWithKey opens the app in dataDir, sealing its secrets with key when key
// is not nil.
func NewWithKey(dataDir string, key *appkey.Key) (*App, error) {
	return open(dataDir, key, nil)
}

// open opens the app in dataDir. box is nil for a key without a lockbox.
func open(dataDir string, key *appkey.Key, box *lockbox.Box) (*App, error) {
	noteKeyFailures(dataDir, key)
	if err := keepCopiesBeforeSealing(dataDir, key); err != nil {
		return nil, err
	}
	removeBackupSnapshots(dataDir)
	if err := resealAtStart(dataDir, logDir(dataDir)); err != nil {
		return nil, err
	}
	st, err := store.OpenWithKey(filepath.Join(dataDir, databaseFile), key)
	if err != nil {
		return nil, err
	}
	cfg, err := settings.LoadWithKey(dataDir, key)
	if err != nil {
		st.Close()
		return nil, err
	}
	fed, err := federation.Load(dataDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	a := &App{
		Store:        st,
		Hub:          hub.New(),
		Registry:     resolver.NewRegistry(),
		Settings:     cfg,
		Federation:   fed,
		ClipWatch:    clipwatch.Open(filepath.Join(dataDir, "clipwatch.json"), time.Now()),
		DataDir:      dataDir,
		AppKey:       key,
		BackupLock:   backup.OpenLock(dataDir, key),
		dlDir:        filepath.Join(dataDir, settings.DownloadsDirName),
		Throttle:     throttle.New(),
		tasks:        map[string]*core.Task{},
		saved:        map[string]uint64{},
		shown:        map[string]uint64{},
		active:       map[string]bool{},
		started:      map[string]bool{},
		rerouting:    map[string]bool{},
		fellBack:     map[string]map[string]bool{},
		moving:       map[string]bool{},
		startNow:     map[string]bool{},
		siteBench:    map[serviceSite]siteBan{},
		quotaHold:    map[string]ownQuota{},
		quotaResumed: map[string]bool{},
		quotaTimer:   map[string]*time.Timer{},
		debrid:       map[string]backend{},
	}
	a.usenetDial = &usenetDialer{a}
	a.latestYtdlp = mediatools.CheckLatest
	a.installYtdlp = func(ctx context.Context, dataDir string) (mediatools.ManagedRecord, error) {
		return mediatools.Install(ctx, dataDir, nil)
	}
	a.updateFFmpeg = func(ctx context.Context, dataDir string) (mediatools.FFmpegRecord, bool, error) {
		return mediatools.UpdateFFmpeg(ctx, dataDir, nil)
	}
	a.updateDeno = func(ctx context.Context, dataDir string) (mediatools.DenoRecord, bool, error) {
		return mediatools.UpdateDeno(ctx, dataDir, nil)
	}
	a.initQBit()
	// Every outbound client comes from internal/httpx, so proxy, user agent,
	// redirect rule and pooling are one policy. Each subsystem gets its own
	// client so a router holding connections open cannot starve a crawl.
	a.Crawler = crawler.HTML{Client: httpx.New(httpx.Options{Class: httpx.ClassHosters})}
	a.Probe = httpx.New(httpx.Options{Timeout: probeTimeout, Class: httpx.ClassHosters})
	a.DebridDrive = a.newDebridDrive()
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.Registry.Register(resolver.Direct{Leave: a.claims.pageOnly})
	a.Registry.Register(resolver.HTTPFallback{Leave: a.claims.pageOnly})
	// Torrents need no account, so unlike the resolvers in app_accounts.go this
	// one is registered unconditionally.
	a.Registry.Register(torrent.Resolver{})

	eng, err := engine.Open(filepath.Join(dataDir, settings.DownloadsDirName), filepath.Join(dataDir, "transfers"), a.engineUpdate)
	if err != nil {
		st.Close()
		return nil, err
	}
	a.Engine = eng
	eng.UseTorrents(newTorrentClient(a))
	eng.WatchReadings(a.tallyTwins)
	// Seeded here so the configured limit applies before the schedule's first
	// pass takes over.
	a.limitInForce = -1
	a.Throttle.Set(cfg.Get().SpeedLimit)

	s := cfg.Get()
	a.applyRuleSets(s)
	// At boot as well as on every save, or a restart would send downloads out
	// by the machine's own address until the next save.
	a.applyConnections(s)
	a.applyTorrentConfig(s.Torrent)
	a.dupes = dedupe.New(dedupe.ParsePolicy(s.MirrorPolicy))
	// Read through a closure so a reconnect uses the router password as last
	// saved.
	rc, err := reconnect.New(reconnect.Options{
		Config: func() reconnect.Config { return a.Settings.Get().Reconnect },
		// The shared redirect rule keeps a LiveHeader script that redirects off
		// the router from carrying the router password along. The router, the
		// gateway and the address check are all reached over the line being
		// reconnected, never through an operator's HTTP_PROXY.
		HTTP: httpx.New(httpx.Options{Proxy: httpx.NoProxy}),
		// A gateway may only be asked at the address it was found at.
		Gateway: httpx.New(httpx.Options{Proxy: httpx.NoProxy, MaxRedirects: -1}),
	})
	if err != nil {
		st.Close()
		return nil, err
	}
	a.Reconnector = rc
	a.sched, err = schedule.NewRunner(schedule.Options{
		Entries:    s.Schedule,
		Base:       a.scheduleBase,
		Apply:      a.applySchedule,
		Confirm:    a.confirmScheduled,
		Suspension: a.storedSuspension(time.Now()),
	})
	if err != nil {
		st.Close()
		return nil, err
	}
	a.idleAction, err = idleaction.NewController(idleaction.Options{
		Config:   func() idleaction.Config { return a.Settings.Get().IdleAction },
		Idle:     a.queueIdleForAction,
		Fire:     a.fireIdleAction,
		OnChange: func() { a.Hub.Broadcast("idleAction", a.IdleActionState()) },
		// Zero and nil outside tests, which keeps idleaction's defaults (see
		// idleActionPoll).
		Poll:  idleActionPoll,
		Clock: idleActionClock,
	})
	if err != nil {
		st.Close()
		return nil, err
	}

	// All engine traffic goes through a loopback proxy, the only place the
	// download library lets bytes be metered. Without it downloads still work,
	// just unthrottled.
	if px, err := netproxy.Start(a.Throttle); err != nil {
		log.Printf("speed limiter unavailable (%v); downloads run unthrottled", err)
	} else if err := eng.UseProxy(px.Addr()); err != nil {
		log.Printf("speed limiter not applied (%v); downloads run unthrottled", err)
		_ = px.Close()
	} else {
		eng.ExplainBadGateway(px.Unreachable)
		a.proxy = px
	}

	acc, err := accounts.OpenWithKey(dataDir, key)
	if err != nil {
		st.Close()
		return nil, err
	}
	a.Accounts = acc
	linksnappySessions.store.Store(acc)
	a.forgetPastedJars()
	if err := a.openVPN(); err != nil {
		st.Close()
		return nil, err
	}

	tokens, err := apitoken.Open(dataDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	a.APITokens = tokens

	mcpClients, err := mcpclient.Open(dataDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	a.MCPClients = mcpClients

	// A nil *lockbox.Box in the interface would count as codes.
	var codes signin.RecoveryCodes
	if box != nil {
		codes = box
	}
	access.RemoveResetCode(dataDir)
	signIn, err := access.Open(context.Background(), access.Options{
		Dir: dataDir, Store: st, AppKey: key, Tokens: tokens, MCP: mcpClients,
		Public:   a.publicURL,
		Base:     buildinfo.BasePath,
		Proxies:  func() []netip.Prefix { return a.Settings.Get().TrustedProxyPrefixes() },
		Ended:    a.signInEnded,
		Codes:    codes,
		Password: a.passwordUsed,
		Logger:   access.Logger(dataDir, access.Console(buildinfo.Deployment == "desktop")),
	})
	if err != nil {
		st.Close()
		return nil, err
	}
	a.SignIn = signIn

	// The bus belongs to the app rather than the script host, so other
	// subscribers do not depend on the host and closing it leaves the bus
	// alone.
	a.Events = script.NewBus()
	// The instance name is read at delivery time, since it can be renamed while
	// running.
	a.EventTargets = notify.New(notify.Options{InstanceName: func() string { return cfg.Get().InstanceName }})
	a.Events.Subscribe("eventtargets", a.EventTargets.On)
	a.EventPrograms = a.newEventPrograms(nil)
	a.Events.Subscribe("eventprograms", a.EventPrograms.On)
	a.FortressLog = fortress.NewLog(fortressLogSize)
	a.Events.Subscribe("fortress", a.FortressLog.On)
	scripts, err := script.NewHost(script.Options{DataDir: dataDir, Actions: scriptActions{a}, Hub: a.Hub, Bus: a.Events})
	if err != nil {
		st.Close()
		return nil, err
	}
	a.Scripts = scripts
	if err := a.retireAutomationSwitches(); err != nil {
		st.Close()
		return nil, err
	}

	// After the bus and the credential store, both of which it needs.
	a.startMediaHooks()
	a.startAfterDownload()

	a.switchOffUnorderedSolvers()
	mediatools.UseSystem(a.SystemPrograms())
	trustedYtdlp := mediatools.LastAnswer(dataDir)
	a.rewireTrusting(trustedYtdlp)
	a.applyWatchFolders(cfg.Get())
	// At boot as well as on save, so an enabled log file is written from the
	// start. logring.OpenFile replays the lines logged before this point.
	a.applyLogFile(cfg.Get().LogFile)

	// Every stored row belonged to a process that is gone, so reviveOnBoot
	// decides what each task comes back as.
	existing, err := st.All()
	if err != nil {
		return nil, err
	}
	// Checked before any row is rewritten: whether the last process was
	// downloading decides the resume policy. A queue whose downloads waited
	// only on a spent daily allowance was playing too.
	holds := a.readQuotaHolds()
	queueWasLive := slices.ContainsFunc(holds, func(r quotaHoldRecord) bool { return r.Waited })
	for _, t := range existing {
		if t.Status == core.StatusRunning {
			queueWasLive = true
			break
		}
	}
	a.recheckSeed = handOverTorrents(dataDir, existing)
	stillPending := unfinishedPackages(existing)
	resume := settings.ParseResumeOnStart(s.ResumeOnStart)
	var revived []core.Task
	var requeue []string
	for _, t := range existing {
		unlocking := dropUnlockNote(t)
		named := cutStoredName(t) || unlocking
		named = restoreVolumeName(t) || named
		changed, enqueue := a.reviveOnBoot(t, resume, queueWasLive)
		// A row a container or a watched list named before Filename existed
		// keeps that name explicitly from here on, so the engine writes it from
		// the start instead of the hoster's shorter answer. Finished rows are
		// left alone; renaming those is not what a boot should do.
		if t.Filename == "" && t.Status != core.StatusDone && t.Status != core.StatusError &&
			arrivedNameIsFinal(t) && t.Name != "" && t.Name != t.URL {
			t.Filename = t.Name
			changed = true
		}
		// A host saved under one of a hoster's other domains shows under its
		// main one, as a link added now does.
		if h := hostalias.Canonical(t.Host); h != t.Host {
			t.Host = h
			changed = true
		}
		if changed || named {
			revived = append(revived, *t)
		}
		if enqueue {
			requeue = append(requeue, t.ID)
		}
		countTorrentFiles(t)
		// An account check started by the rewire above can already be running,
		// and its pass over the list (refreshPremiumHolds) walks this map. The
		// lock keeps that walk, and anything it files in dupes, from meeting a
		// write here, which the runtime treats as fatal.
		a.mu.Lock()
		a.tasks[t.ID] = t
		// Only live tasks are filed: pasting a finished or failed download again
		// is a second attempt, not a duplicate.
		if t.Status != core.StatusDone && t.Status != core.StatusError {
			a.dupes.Add(linkEntry(t))
		}
		a.mu.Unlock()
		a.restoreServiceJob(t)
	}
	stored := make(map[string]bool, len(existing))
	for _, t := range existing {
		stored[t.ID] = true
	}
	a.Engine.PruneRestored(func(id string) bool { return stored[id] })
	// Written back so the store and the retention sweep agree. Nothing is
	// broadcast; no client can be connected yet.
	for i := range revived {
		c := revived[i]
		if err := st.Save(&c); err != nil {
			log.Printf("could not write back the boot state of %s: %v", c.ID, err)
		}
	}
	a.dropProbes()
	a.tally = openTorrentTally(filepath.Join(dataDir, torrentTotalsFile), a.heldTorrentBytes, time.Now())
	// Housekeeping runs once now so the list is trimmed when first opened. It
	// runs before the queue is filled and the scheduler starts, since removing
	// a task dispatches and could ignore a pause window.
	a.openCrossSeed(cfg.Get().Torrent.CrossSeed)
	a.sweep()
	// Under the lock because the watcher started above is already running.
	a.mu.Lock()
	a.queue = append(a.queue, requeue...)
	a.listLoaded = true
	// The queue comes up stopped when the resume policy says nothing should
	// start by itself. manualHalt is set too, since the schedule's first pass
	// recomputes halted from it.
	if len(requeue) > 0 && holdOnBoot(resume, queueWasLive) {
		a.halted = true
		a.manualHalt = true
	}
	a.mu.Unlock()
	// A spent daily allowance outlives the process that noticed it. The holds
	// are read back before the scheduler's first pass, so the queue does not
	// start on a hoster whose allowance is still gone.
	a.restoreQuotaHolds(holds)
	// After the list is whole, so an account check that already saw traffic
	// can put back the downloads it had nothing to put back earlier.
	a.resumeHeldQuotas()
	// Everything below starts only now that the task list is whole.
	//
	// The schedule's first pass halts or throttles at once, and it is also what
	// dispatches the requeued tasks, so a restart cannot slip past a pause
	// window.
	a.sched.Start()
	// The finished torrents seed on as they did before the restart. A halt
	// does not stop seeding, so the schedule has no say in it.
	a.resumeSeeding()
	a.startCrossSeed(cfg.Get().Torrent.CrossSeed)
	a.settleRetiredImport()
	a.spawn(func() { removeRetiredDirs(dataDir) })
	if a.SystemPrograms() {
		a.spawn(a.removeOwnPrograms)
	}
	// idleAction would otherwise see an empty queue and arm its countdown.
	a.idleAction.Start()
	// Feeds come up after a.dupes is seeded, unlike drop folders: a poller
	// hands links over the moment it starts, and an unseeded set would let a
	// listed link in twice.
	a.applyFeeds(cfg.Get())
	// Targets may fire on queue.idle, which is reported within two seconds.
	a.applyEventTargets(cfg.Get())
	a.applyEventPrograms(cfg.Get())
	// upkeep and budgetLoop call a.wg.Done themselves, so they use track and a
	// bare go rather than a.spawn. Nothing can race Close here, but every
	// a.wg.Add goes through track.
	if a.track() {
		go a.upkeep()
	}
	if a.track() {
		go a.budgetLoop()
	}
	a.spawn(a.watchQueueIdleForScripts)
	// Its first pass records which packages are already complete, so it must
	// not see a half-loaded list.
	a.spawn(func() { a.watchPackagesForScripts(stillPending) })
	// The speed record starts at boot so the first visitor already sees a
	// curve (see app_speedhistory.go).
	a.spawn(a.sampleSpeedLoop)
	// After the list is loaded: a stream found at boot holds the unpacking
	// queue, which has to exist by then.
	a.startPlayback()
	// Rows staged under a preset that differs from the saved one are sorted
	// before anybody opens the collector.
	a.applyVariantPresets()
	// Last, with the list whole and the presets applied, so a batch that fell
	// due while the app was down confirms what the collector shows after the
	// restart.
	a.rearmAutoConfirm()
	// Spawned so the boot does not wait on yt-dlp calls.
	a.spawn(a.backfillYtdlpProbes)
	a.resumeBenchProbes()
	a.startUsenet()
	if key != nil {
		a.spawn(a.sweepKeyCopies)
	}
	// Last, because a yt-dlp that no longer starts rewires the backends.
	a.spawn(func() { a.recheckYtdlp(trustedYtdlp) })
	return a, nil
}

// applyRuleSets compiles both rule lists and keeps what Compile could not use.
// A broken rule costs only that rule, and its problem is kept for the settings
// form, where it can be fixed.
func (a *App) applyRuleSets(s settings.Settings) {
	pkg, pkgProb := rules.Compile(s.Packagizer)
	filt, filtProb := rules.Compile(s.LinkFilter)
	a.rmu.Lock()
	a.pkgRules, a.pkgProb = pkg, pkgProb
	a.filtRules, a.filtProb = filt, filtProb
	a.rmu.Unlock()
}

// matchers returns the two compiled rule sets. They are replaced wholesale, so
// a caller that reads them once has a consistent pair even if a save lands
// mid-paste.
func (a *App) matchers() (packagizer, filter *rules.Matcher) {
	a.rmu.RLock()
	defer a.rmu.RUnlock()
	return a.pkgRules, a.filtRules
}

// RuleProblems is what Compile had to leave out of each rule list.
type RuleProblems struct {
	Packagizer []rules.Problem `json:"packagizer"`
	LinkFilter []rules.Problem `json:"linkFilter"`
}

// RuleProblems reports the rules that could not be compiled, so the settings
// response can show a filter rule that is silently not blocking anything.
func (a *App) RuleProblems() RuleProblems {
	a.rmu.RLock()
	defer a.rmu.RUnlock()
	return RuleProblems{Packagizer: problemList(a.pkgProb), LinkFilter: problemList(a.filtProb)}
}

// problemList is never nil, so a client reads an empty list rather than null.
func problemList(in []rules.Problem) []rules.Problem {
	if in == nil {
		return []rules.Problem{}
	}
	return in
}

// taskDir answers "where does this task download to" for backends that spawn a
// process per task and need the folder at spawn time.
func (a *App) taskDir(taskID string) string {
	a.mu.Lock()
	var c *core.Task
	if t := a.tasks[taskID]; t != nil {
		x := *t
		c = &x
	}
	a.mu.Unlock()
	return a.dirFor(c)
}

// TaskFolder is taskDir for callers outside this package, so nobody has to
// reproduce the folder rules. An empty id answers the default folder, which
// the SABnzbd bridge reports as complete_dir
// (internal/api/routes_downloadclient.go).
func (a *App) TaskFolder(id string) string { return a.taskDir(id) }

// spawn runs f on its own goroutine and makes Close wait for it, since many of
// these goroutines write to the store Close is about to shut. After Close has
// begun, f does not start at all (see track).
func (a *App) spawn(f func()) {
	if !a.track() {
		return
	}
	go func() {
		defer a.wg.Done()
		f()
	}()
}

// Context ends when Close begins, for what a caller outside this package has
// to stop with the instance.
func (a *App) Context() context.Context { return a.ctx }

// Go is spawn for callers outside this package whose background work writes
// to the instance's data folder, such as leaving the group.
func (a *App) Go(f func()) { a.spawn(f) }

// track counts the caller in as work Close has to wait for, or reports false
// once Close has begun, in which case the caller must not touch a.wg. Every
// a.wg.Add in this package goes through here; the caller keeps the Done.
//
// The check and the Add happen under one lock. A separate check would leave a
// gap in which Close reaches Wait at zero before the Add runs, which
// sync.WaitGroup calls misuse: Close returns with work still running, or the
// process panics.
//
// Nothing is called while closeMu is held, since spawn's callers hold locks of
// their own.
func (a *App) track() bool {
	a.closeMu.Lock()
	defer a.closeMu.Unlock()
	if a.closing {
		return false
	}
	a.wg.Add(1)
	return true
}

// SetSelfServeHandler stores this instance's fully wired HTTP handler, so the
// relay's inbound proxy (routes_relay.go) answers a sibling through the same
// auth guard and routes as a browser. api.Handler calls it as its last step;
// until then SelfServeHandler returns nil, read as "not ready".
func (a *App) SetSelfServeHandler(h http.Handler) {
	a.smu.Lock()
	a.selfServe = h
	a.smu.Unlock()
}

// SetDiscovery stores the network-discovery service so Close can stop it; a
// shutting-down instance must stop announcing itself.
func (a *App) SetDiscovery(svc *lan.Service) {
	a.smu.Lock()
	a.discovery = svc
	a.smu.Unlock()
}

// Discovery is the network-discovery service, nil where it does not run.
func (a *App) Discovery() *lan.Service {
	a.smu.Lock()
	defer a.smu.Unlock()
	return a.discovery
}

// SelfServeHandler returns whatever SetSelfServeHandler last stored, or nil
// before that has ever run.
func (a *App) SelfServeHandler() http.Handler {
	a.smu.RLock()
	defer a.smu.RUnlock()
	return a.selfServe
}

// CallOff ends the requests and the background work under way and leaves the
// rest of the shutdown to Close, for a caller that first has to wait for work
// it gave the app.
func (a *App) CallOff() {
	if a.cancel != nil {
		a.cancel()
	}
}

// Close shuts the app down. It waits for the goroutines this package owns, the
// intake watcher, the feed runner and the schedule runner, whose Close blocks
// on an in-flight Apply.
//
// Running transfers are abandoned without a drain: waiting on a large download
// would keep a container from restarting, and stopping keeps the bytes already
// written. A backend reporting after the store is closed has its write
// discarded, which is why boot reconciles the list.
//
// The order is the contract: refuse new work and cancel, wait for owned
// goroutines, close the subsystems, and the store last since they all write to
// it. Calling it twice is harmless.
func (a *App) Close() error {
	// Flipped under track's lock so no spawn can Add past the Wait below.
	// The flag refuses new work; cancel stops work under way.
	a.closeMu.Lock()
	a.closing = true
	a.closeMu.Unlock()
	a.CallOff()
	a.stopQuotaReleases()
	// After the releases stop, or one could write the holds back unmarked.
	a.markQuotaWaits()
	a.leaveGroup()
	// Before the engine and the store, since a sweep in flight removes tasks
	// from both.
	a.wg.Wait()
	// Again, since a regroup it waited for can have opened a group meanwhile.
	a.leaveGroup()
	// yt-dlp runs as a process of its own, which would go on writing a file
	// the next start downloads again.
	a.bmu.RLock()
	yr := a.ytdlpRuns
	a.bmu.RUnlock()
	if yr != nil {
		yr.HaltAll()
	}
	// Before qBittorrent, which an injection under way talks to.
	a.stopCrossSeed()
	a.stopQBit()
	a.wmu.Lock()
	if w := a.watcher.Swap(nil); w != nil {
		_ = w.Close()
	}
	a.wmu.Unlock()
	// Waits for a poll in flight so no entry is still being added. cancel has
	// already aborted any fetch, so this is bounded by the afterdownload.
	a.fmu.Lock()
	if a.feeds != nil {
		_ = a.feeds.Close()
		a.feeds = nil
	}
	a.fmu.Unlock()
	// Each of the following Close calls waits for work in flight (an Apply, a
	// tick, a script, a request) before what it calls into is torn down.
	if a.sched != nil {
		_ = a.sched.Close()
	}
	if a.idleAction != nil {
		_ = a.idleAction.Close()
	}
	if a.Scripts != nil {
		_ = a.Scripts.Close()
	}
	if a.EventTargets != nil {
		_ = a.EventTargets.Close()
	}
	// Before the store and the engine go: a program's worker reads the task
	// list to find a file.
	if a.EventPrograms != nil {
		_ = a.EventPrograms.Close()
	}
	// Pending media hook calls are dropped rather than flushed: their files
	// were never moved into place.
	a.stopMediaHooks()
	if a.AfterDownload != nil {
		_ = a.AfterDownload.Close()
	}
	// Before the engine and the store: a torrent on a debrid service has its
	// files fetched by the one and its job noted in the other.
	a.serviceRuns.stop()
	// The own Usenet servers' files have no boot reconcile, so one that
	// finishes during shutdown is saved as done here or downloaded again.
	a.usenetStateFor().articles.Stop()
	// The engine keeps its transfers in memory only, so seeding ends here,
	// until the next start takes it up again.
	a.endSeeding()
	a.saveTorrentTally(true)
	if a.ClipWatch != nil {
		a.ClipWatch.Close(time.Now())
	}
	// Before the engine, whose torrent sockets it carries.
	a.closeVPN()
	if a.Engine != nil {
		a.Engine.Close()
	}
	// After the engine, whose closing torrent client still reaches HTTP
	// trackers through it to announce stopped.
	if a.proxy != nil {
		_ = a.proxy.Close()
	}
	if a.SignIn != nil {
		_ = a.SignIn.Close()
	}
	if a.Box != nil {
		a.Box.Wait()
	}
	return a.Store.Close()
}

// leaveGroup leaves the group and stops announcing on the network.
func (a *App) leaveGroup() {
	if a.Federation != nil {
		a.Federation.SetGroup(nil)
		a.Federation.SetRetired(nil, time.Time{})
	}
	a.smu.Lock()
	disc := a.discovery
	a.discovery = nil
	a.smu.Unlock()
	if disc != nil {
		_ = disc.Close()
	}
}

// endSeeding records the end of seeding on every torrent still seeding, with
// the figures it has reached. SeedingOver stays as it is: a shutdown is not
// one of the targets.
func (a *App) endSeeding() {
	ended := time.UnixMilli(time.Now().UnixMilli())
	var copies []taskCopy
	a.mu.Lock()
	for _, t := range a.tasks {
		if t.Seeding {
			t.Seeding, t.SeedingEnded, t.UploadSpeed = false, ended, 0
			copies = append(copies, a.copyLocked(t))
		}
	}
	a.mu.Unlock()
	a.publishTasks(copies)
}

// dirFor decides where a task's file goes: the task's own folder if set, else
// its category's folder, else the configured download folder (or the built-in
// default), optionally with a per-package subfolder. A task's own folder is
// used as is; appending to it would nest duplicates.
func (a *App) dirFor(t *core.Task) string {
	if t == nil {
		return a.defaultDir()
	}
	if t.Dir != "" {
		return t.Dir
	}
	cfg := a.Settings.Get()
	vars := pathvars.Vars{
		Package: t.Package,
		Host:    hostOf(t.URL),
		Name:    t.Name,
		Date:    t.CreatedAt,
	}
	// The category sits between the task's folder and the instance's. A
	// Packagizer rule writes its folder into t.Dir, so a rule, which looked at
	// this link, beats a category, which labels a batch.
	//
	// A templated category folder gets no per-package level appended, like a
	// templated DownloadDir below.
	if raw := cfg.CategoryFor(t.Category).Dir; raw != "" {
		if d := cfg.CategoryDir(t.Category, vars); d != "" {
			if pathvars.HasVars(raw) {
				return d
			}
			return a.withPackageSubfolder(cfg, t, d)
		}
	}
	// A configured folder may be a template, expanded here where the task's
	// package and hoster are known.
	if pathvars.HasVars(cfg.DownloadDir) {
		if expanded := pathvars.Expand(cfg.DownloadDir, vars); filepath.IsAbs(expanded) {
			return expanded
		}
	}
	return a.withPackageSubfolder(cfg, t, a.defaultDir())
}

// withPackageSubfolder appends the per-package level when the setting asks for
// one, for both the category folder and the instance folder.
func (a *App) withPackageSubfolder(cfg settings.Settings, t *core.Task, dir string) string {
	if cfg.SubfolderByPackage && strings.TrimSpace(t.Package) != "" {
		return filepath.Join(dir, sanitizeSegment(t.Package))
	}
	return dir
}

// defaultDir is the configured download folder, or the one inside the data
// directory when none is set.
func (a *App) defaultDir() string {
	if d := strings.TrimSpace(a.Settings.Get().DownloadDir); d != "" {
		return d
	}
	return a.dlDir
}

// InsideDownloadFolders reports whether dir lies in the download folder or in
// a category's folder, the places downloads go without anybody picking one.
// A ".." anywhere in it is outside, since a placeholder in front of one decides
// where it climbs to.
func (a *App) InsideDownloadFolders(dir string) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return true
	}
	if !filepath.IsAbs(dir) || slices.Contains(strings.FieldsFunc(dir, isSlash), "..") {
		return false
	}
	return slices.ContainsFunc(a.DownloadFolders(), func(root string) bool { return settings.InsideTemplate(root, dir) })
}

// DownloadFolders are the folders InsideDownloadFolders measures against, the
// download folder first and then each category's, as they were set up and
// each once.
func (a *App) DownloadFolders() []string {
	roots := []string{a.defaultDir()}
	for _, c := range a.Settings.Get().Categories {
		roots = append(roots, strings.TrimSpace(c.Dir))
	}
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if root != "" && filepath.IsAbs(root) && !slices.Contains(out, root) {
			out = append(out, root)
		}
	}
	return out
}

func isSlash(r rune) bool { return r == '/' || r == '\\' }

// sanitizeSegment turns a package name into something safe to use as one path
// segment on any platform.
func sanitizeSegment(s string) string {
	// Anything that cannot appear in one path segment on some platform becomes
	// a dash; control characters become spaces.
	const bad = `/\:*?"<>|`
	out := strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		if strings.ContainsRune(bad, r) {
			return '-'
		}
		return r
	}, s)
	out = strings.Trim(strings.TrimSpace(out), ". ")
	if out == "" {
		return "package"
	}
	return pathvars.Cut(out)
}

// hostOf returns the scheduling host bucket for a URL.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// titleProber is implemented by a backend that can look up a link's name and
// available formats without downloading it, the yt-dlp counterpart to the
// collector's HEAD probe (analyze). It is optional because other backends learn
// the name from their progress stream once a download starts.
type titleProber interface {
	ProbeTitle(ctx context.Context, url string, sent map[string]string) (ytdlp.ProbeResult, error)
}

// ApplySettings persists new settings and applies what can change at runtime:
// raised limits dispatch waiting tasks immediately, and yt-dlp picks the limit
// up on its next spawn. The embedded engine
// has no rate-limit API (Gopeed v1.9.x), so it is metered through the
// loopback proxy instead.
func (a *App) ApplySettings(s settings.Settings) (settings.Settings, error) {
	applied, err := a.Settings.Set(s)
	if err != nil {
		return applied, err
	}
	a.afterSettingsChange()
	return applied, nil
}

// PatchSettings is ApplySettings for a partial update: patch names only the
// top-level fields to change, and settings.Store.SetPartial merges them under
// the lock that writes the result. Everything after the save runs as for a
// full update.
func (a *App) PatchSettings(patch map[string]json.RawMessage) (settings.Settings, error) {
	applied, err := a.Settings.SetPartial(patch)
	if err != nil {
		return applied, err
	}
	a.afterSettingsChange()
	return applied, nil
}

// afterSettingsChange applies every runtime effect of a saved settings
// document. ApplySettings and PatchSettings share it so they cannot drift
// apart. It applies the stored document, one save at a time, so of two saves
// that overlap the later one stays in force.
func (a *App) afterSettingsChange() {
	a.applyMu.Lock()
	defer a.applyMu.Unlock()
	applied := a.Settings.Get()
	a.applyRuleSets(applied)
	// The speed limit goes through the timetable, never straight to the
	// limiter, so a save cannot lift a nightly cap still in force. Set
	// re-evaluates at once.
	a.sched.Set(applied.Schedule)
	// Now rather than at the next poll, so toggling the action on an idle
	// queue takes effect at once.
	a.idleAction.Refresh()
	a.applyWatchFolders(applied)
	a.applyFeeds(applied)
	a.applyEventTargets(applied)
	a.applyEventPrograms(applied)
	a.applyLogFile(applied.LogFile)
	a.applyConnections(applied)
	a.applyTorrentConfig(applied.Torrent)
	a.applyQBit(applied)
	a.applySystemPrograms()
	a.applyCrossSeed(applied.Torrent.CrossSeed, false)
	a.applyQuiet(applied)
	// The Usenet servers and the priority card that ranks them against the
	// debrid services are both in the document.
	a.rewireUsenet()
	// The torrent module may be back on.
	a.resumeSeeding()
	a.mu.Lock()
	if p := dedupe.ParsePolicy(applied.MirrorPolicy); p != a.dupes.Policy() {
		// The policy is fixed at construction, so a change needs a new set,
		// re-seeded from the list.
		a.dupes = dedupe.New(p)
		for _, t := range a.tasks {
			if t.Status != core.StatusDone && t.Status != core.StatusError {
				a.dupes.Add(linkEntry(t))
			}
		}
	}
	a.dispatchLocked()
	a.mu.Unlock()
	// Premium only and the host rules decide what the collector's links would
	// wait for once started.
	a.refreshPremiumHolds()
	// Both preset editors save through here, so the collector follows either
	// of them at once.
	a.applyVariantPresets()
	// An auto-confirm countdown under way follows a new delay at once, and
	// ends when auto-confirm was switched off. After the presets, so a
	// countdown the save makes due leaves out the rows it set aside.
	a.wakeAutoConfirm()
	a.hookMu.Lock()
	hooks := slices.Clone(a.savedHooks)
	a.hookMu.Unlock()
	for _, fn := range hooks {
		fn(applied)
	}
	// The queue state carries the upload limit, which only a save changes.
	a.broadcastQueue()
	// Other open tabs reload their settings pages and the modules list.
	a.Hub.Broadcast("settings", nil)
}

// OnSettingsSaved adds fn to what runs after every saved settings document,
// whichever route, import or switch saved it, for state the interface keeps
// beside the settings.
func (a *App) OnSettingsSaved(fn func(settings.Settings)) {
	a.hookMu.Lock()
	defer a.hookMu.Unlock()
	a.savedHooks = append(a.savedHooks, fn)
}

// ytdlpTitleProber returns the yt-dlp backend as a titleProber, and false when
// no yt-dlp backend is wired or it does not implement one.
func (a *App) ytdlpTitleProber() (titleProber, bool) {
	a.bmu.RLock()
	b := a.ytdlp
	a.bmu.RUnlock()
	tp, ok := b.(titleProber)
	return tp, ok
}

// applyConnections rebuilds the connection picker from the saved rows. Building
// it also settles the bans against the new rows; the Bans instance itself is
// kept so refusals survive unrelated saves. An empty list, or the module
// switched off, leaves the picker nil: use this machine's own address.
func (a *App) applyConnections(s settings.Settings) {
	rows := s.Connections
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(rows) == 0 || s.ModuleOff("connections") {
		a.picker = nil
		return
	}
	if a.bans == nil {
		a.bans = proxycfg.NewBans()
	}
	a.picker = proxycfg.NewPicker(rows, proxycfg.Options{Bans: a.bans})
}

// applyTorrentConfig pushes the Torrents page into the engine; see
// Engine.SetTorrentConfig for when each value takes effect. A failure is
// logged rather than failing the save or the boot. It also fetches the public
// tracker list when that is due.
func (a *App) applyTorrentConfig(t settings.Torrent) {
	if err := a.pushTorrentConfig(); err != nil {
		log.Printf("torrent config not applied (%v); torrents seed at the engine's own defaults", err)
	}
	a.refreshTrackerList(t.TrackerListURL)
}

// pushTorrentConfig hands the engine the Torrents page as it applies now: with
// the VPN's interface and port, and with quiet mode's upload cap in place of
// the page's while the mode is on.
func (a *App) pushTorrentConfig() error {
	cfg := a.Settings.Get()
	c := torrentConfig(cfg.Torrent)
	a.mu.Lock()
	quiet := a.quiet.on()
	a.mu.Unlock()
	if quiet {
		c.UploadLimit = cfg.UploadUnderQuiet()
	}
	return a.Engine.SetTorrentConfig(a.withVPN(c))
}

func torrentConfig(t settings.Torrent) engine.TorrentConfig {
	return engine.TorrentConfig{
		Port:        t.Port,
		SeedRatio:   t.SeedRatioTarget,
		SeedSeconds: t.SeedDurationSeconds,
		UploadLimit: t.UploadLimit,
		DisableDHT:  !t.DHTEnabled,
		DisablePEX:  !t.PEXEnabled,
		Interface:   t.Interface,
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// freshIDLocked returns an ID no live task holds. A collision is very unlikely,
// but it would silently replace a task in the map and orphan its download.
// Caller holds a.mu.
func (a *App) freshIDLocked() string {
	for {
		id := newID()
		if _, taken := a.tasks[id]; !taken {
			return id
		}
	}
}
