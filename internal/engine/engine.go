// Package engine wraps the embedded Gopeed download library for HTTP and the
// torrent client for torrents, and reports task updates back to the app. They
// fetch bytes; the app owns state and UI.
package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
	"github.com/junkerderprovinz/knightloader/internal/collide"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/netproxy"
	"github.com/junkerderprovinz/knightloader/internal/proxycfg"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
	"github.com/junkerderprovinz/knightloader/internal/torrents"
)

type Engine struct {
	d   *download.Downloader
	dir string

	unreachable func(rawURL string) error // see ExplainBadGateway
	meter       string                    // see UseProxy

	mu       sync.Mutex
	toKL     map[string]string // gopeed task id -> KL task id
	toGopeed map[string]string // KL task id -> gopeed task id
	// reconnecting is every Reconnect under way, by gopeed task id, and
	// pausing the number of Pause calls under way.
	reconnecting map[string]*reconnect
	pausing      map[string]int
	// holds is every transfer stopped for its folder to be moved (see
	// hold.go), starting every start not yet handed to the library, and
	// parked every start paused before it got there, all by KL task id (see
	// start.go).
	holds    map[string]*hold
	starting map[string]*start
	parked   map[string]Job
	// files is where each gopeed task writes, keyed by gopeed id because the
	// start event that carries it can arrive before Start has mapped the id.
	files map[string]string
	// early holds the end of each transfer that finished or failed before
	// Create returned its gopeed id, until created maps the id.
	early map[string]*download.Event
	// jobs is each task's job as it was started, and mends the finished
	// transfers whose missing ranges are being fetched again (see mend.go).
	jobs    map[string]Job
	mends   map[string]*mend
	layouts *layoutStore
	// restored is the library id of every transfer the next Start of its task
	// carries on, by KL task id: a paused one handed back at boot, or one that
	// failed part way (see keepFailed). It holds it until a Start carries it on
	// or a Remove drops it (see resume.go).
	restored map[string]string
	// bt is the torrent client, runs every torrent handed to it by KL task id
	// (see torrent.go), targets the seeding targets they stop at and prefs
	// the settings they share. kick asks the stats loop for a reading now.
	bt      torrents.Client
	runs    map[string]*torrentRun
	targets seedTargets
	prefs   torrents.Prefs
	prefGen int
	// prefPush is held while the client takes the settings, so an older push
	// cannot land after a newer one.
	prefPush sync.Mutex
	kick     chan struct{}
	// roots is where each torrent lands (see torrent_root.go). rootMu is held
	// across the look at the disk and the note, so two torrents of one name
	// cannot both find it free.
	rootMu sync.Mutex
	roots  map[string]torrentRoot
	// pendingPicks is a selection made while its torrent was still being
	// handed over, by KL task id (see torrent_files.go). pickMu keeps two
	// changes to one selection from crossing inside the client.
	pendingPicks map[string][]int
	pickMu       sync.Mutex

	onUpdate func(taskID string, u core.Update)

	// ctx ends when Close begins, which stops every mend under way.
	ctx  context.Context
	stop context.CancelFunc

	// done is closed by Close, and wg counts every goroutine this engine
	// started, so Close can wait for them before tearing the library down.
	done      chan struct{}
	wg        sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
	pollOnce  sync.Once
	// closed is set under mu by Close before wg.Wait runs; see Start.
	closed bool
	// keeping holds a channel for each transfer Close pauses to keep for the
	// next start, by gopeed id, closed once the library has saved that pause.
	keeping map[string]chan struct{}

	// metadataTimeout overrides how long a magnet may wait for its file list.
	// Zero means defaultMetadataTimeout.
	metadataTimeout time.Duration
	// held reports whether torrents cannot reach anybody for now, such as
	// while the VPN that carries them is down; nil for never.
	held func() bool
	// watch gets every reading of the torrent client; nil for nobody.
	watch func(map[string]torrents.Reading)

	// cfgMu serialises updateConfig, so two setters cannot lose each other's
	// change.
	cfgMu sync.Mutex
}

// updateConfig hands gopeed a changed copy of its config, so a resolve reading
// the one in use never has its maps written under it. change reports whether
// it changed anything; when it did not, nothing is stored, since gopeed swaps
// the config pointer without a lock.
func (e *Engine) updateConfig(change func(cfg *base.DownloaderStoreConfig) bool) error {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	cur, err := e.d.GetConfig()
	if err != nil {
		return err
	}
	next := *cur
	next.ProtocolConfig = maps.Clone(cur.ProtocolConfig)
	if !change(&next) {
		return nil
	}
	return e.d.PutConfig(&next)
}

// SetMetadataTimeout caps how long a magnet may wait for the swarm to send
// its file list. Zero restores the default.
func (e *Engine) SetMetadataTimeout(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.metadataTimeout = d
}

// HoldTorrentsWhile has a magnet wait for its file list beyond its timeout
// for as long as held reports true, since no peer can answer then.
func (e *Engine) HoldTorrentsWhile(held func() bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = held
}

// WatchReadings hands f every reading of the torrent client, the torrents the
// engine runs and those it does not alike, as it is taken.
func (e *Engine) WatchReadings(f func(map[string]torrents.Reading)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.watch = f
}

// libraryRunning is the download library's own cap on running tasks.
const libraryRunning = 1 << 16

// newDownloaderMu is held around download.NewDownloader, which sets a zerolog
// package variable on every call, so two engines built at once would race.
var newDownloaderMu sync.Mutex

// New boots an embedded Gopeed downloader that saves into dir and reports
// per-task changes through onUpdate.
func New(dir string, onUpdate func(taskID string, u core.Update)) (*Engine, error) {
	return Open(dir, "", onUpdate)
}

// Open is New with a folder to keep paused HTTP transfers in, which then carry
// on after a restart instead of starting over (see resume.go).
func Open(dir, stateDir string, onUpdate func(taskID string, u core.Update)) (*Engine, error) {
	layouts := &layoutStore{
		Storage: download.NewMemStorage(),
		want:    map[string][]byte{},
		watched: map[string]*watchedLayout{},
	}
	restored := map[string]string{}
	if stateDir != "" {
		layouts.kept = newKeptTransfers(stateDir)
		var err error
		if restored, err = layouts.kept.load(layouts.Storage); err != nil {
			return nil, err
		}
	}
	cfg := (&download.DownloaderConfig{
		RefreshInterval: 500, // ms between progress events
		Storage:         layouts,
		DownloaderStoreConfig: &base.DownloaderStoreConfig{
			DownloadDir: dir,
			MaxRunning:  5,
		},
	}).Init()
	newDownloaderMu.Lock()
	d := download.NewDownloader(cfg)
	newDownloaderMu.Unlock()
	if err := d.Setup(); err != nil {
		return nil, err
	}
	// Setup reloads the stored config, overriding the values above. The
	// library's own cap goes far above what the app's scheduler starts, forced
	// downloads included, since at the cap the library queues new tasks and
	// pauses running ones on its own.
	if sc, err := d.GetConfig(); err == nil && sc.MaxRunning < libraryRunning {
		sc.MaxRunning = libraryRunning
		_ = d.PutConfig(sc)
	}
	e := &Engine{
		d:            d,
		dir:          dir,
		toKL:         map[string]string{},
		toGopeed:     map[string]string{},
		reconnecting: map[string]*reconnect{},
		pausing:      map[string]int{},
		holds:        map[string]*hold{},
		starting:     map[string]*start{},
		parked:       map[string]Job{},
		files:        map[string]string{},
		early:        map[string]*download.Event{},
		jobs:         map[string]Job{},
		mends:        map[string]*mend{},
		layouts:      layouts,
		restored:     restored,
		roots:        map[string]torrentRoot{},
		pendingPicks: map[string][]int{},
		runs:         map[string]*torrentRun{},
		kick:         make(chan struct{}, 1),
		onUpdate:     onUpdate,
		done:         make(chan struct{}),
	}
	e.ctx, e.stop = context.WithCancel(context.Background())
	d.Listener(e.onEvent)
	return e, nil
}

// UseProxy routes every engine download through a proxy. KnightLoader points
// it at its own loopback proxy, which applies the speed limit, since the
// library has no rate-limit hook.
func (e *Engine) UseProxy(hostPort string) error {
	proxy := &base.DownloaderProxyConfig{}
	if hostPort != "" {
		host, _, splitErr := net.SplitHostPort(hostPort)
		if splitErr != nil || host == "" {
			return fmt.Errorf("engine: bad proxy address %q", hostPort)
		}
		proxy = &base.DownloaderProxyConfig{Enable: true, Scheme: "http", Host: hostPort}
	}
	e.mu.Lock()
	e.meter = hostPort
	e.mu.Unlock()
	return e.updateConfig(func(cfg *base.DownloaderStoreConfig) bool {
		if cfg.Proxy != nil && *cfg.Proxy == *proxy {
			return false
		}
		cfg.Proxy = proxy
		return true
	})
}

// ExplainBadGateway lets the engine name why the loopback proxy answered a 502:
// unreachable returns the failure to reach the server of a link, or nil.
func (e *Engine) ExplainBadGateway(unreachable func(rawURL string) error) {
	e.unreachable = unreachable
}

// failure is what the task shows for err: the reason the loopback proxy could
// not reach j's server when err is the 502 the proxy answered then, and
// otherwise err without the address, since an unlocked link works for anyone.
func (e *Engine) failure(j Job, err error) string {
	msg := httpx.StripURL(err).Error()
	if e.unreachable == nil || j.Route.Proxied() || !badGateway(msg) {
		return msg
	}
	if err := e.unreachable(j.URL); err != nil {
		return err.Error()
	}
	return msg
}

// badGateway reports whether msg is a 502 in the words of the library
// ("code:502"), probeRest ("HTTP 502") or a refused CONNECT ("Bad Gateway").
func badGateway(msg string) bool {
	return strings.Contains(msg, "code:502") || strings.Contains(msg, "HTTP 502") || strings.Contains(msg, "Bad Gateway")
}

// TorrentConfig is what the torrent client takes from the settings. The zero
// value is any port, no seeding target, no upload limit, DHT and PEX on, and
// any network interface.
type TorrentConfig struct {
	Port        int
	SeedRatio   float64
	SeedSeconds int
	// UploadLimit is in bytes per second; 0 is unlimited.
	UploadLimit int64
	DisableDHT  bool
	DisablePEX  bool
	// Interface is the network interface every torrent's traffic is tied to,
	// empty for any.
	Interface string
	// Proxy carries every torrent's traffic, nil for none.
	Proxy *torrents.Proxy
}

// SetTorrentConfig takes c for every torrent: the seeding targets at the next
// reading, the rest as soon as the torrent client takes them. Call it at boot
// and on every settings save. The client gets the settings in the background,
// since it may still be starting; see TorrentPrefs for its own start.
func (e *Engine) SetTorrentConfig(c TorrentConfig) error {
	e.mu.Lock()
	e.targets = seedTargets{ratio: c.SeedRatio, seconds: int64(c.SeedSeconds)}
	e.prefs = torrents.Prefs{
		Port:        c.Port,
		UploadLimit: c.UploadLimit,
		DHT:         !c.DisableDHT,
		PEX:         !c.DisablePEX,
		Interface:   c.Interface,
		Proxy:       c.Proxy,
	}
	e.mu.Unlock()
	e.pushPrefs()
	return nil
}

// TorrentPrefs is the settings of the last SetTorrentConfig as the torrent
// client takes them, for a client that has just started.
func (e *Engine) TorrentPrefs() torrents.Prefs {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.prefs
}

// pushPrefs hands the client the settings in the background until it takes
// them, unless a later push has overtaken it by its turn.
func (e *Engine) pushPrefs() {
	e.mu.Lock()
	if e.bt == nil || e.closed {
		e.mu.Unlock()
		return
	}
	e.prefGen++
	gen, bt := e.prefGen, e.bt
	e.wg.Add(1)
	e.mu.Unlock()
	go func() {
		defer e.wg.Done()
		for told := false; ; {
			e.prefPush.Lock()
			e.mu.Lock()
			p, current := e.prefs, gen == e.prefGen
			e.mu.Unlock()
			if !current {
				e.prefPush.Unlock()
				return
			}
			ctx, cancel := context.WithTimeout(e.ctx, prefsWait)
			err := bt.Configure(ctx, p)
			cancel()
			e.prefPush.Unlock()
			// A client that is off gets the settings when it starts.
			if err == nil || errors.Is(err, torrents.ErrOff) || e.ctx.Err() != nil {
				return
			}
			if !told {
				log.Printf("the torrent settings did not reach the torrent client and are sent again every %s: %v", prefsRetry, err)
				told = true
			}
			select {
			case <-e.ctx.Done():
				return
			case <-time.After(prefsRetry):
			}
		}
	}()
}

// prefsWait bounds how long a push of the settings waits for the client.
const prefsWait = time.Minute

// prefsRetry is the pause after a push that failed. A var so the tests do not
// sit it out.
var prefsRetry = 10 * time.Second

// Close stops every goroutine this engine started and then shuts the download
// library down, in that order, so nothing of ours is calling into it while it
// is torn down. It is idempotent, since the app shuts down from more than one
// place.
//
// The wait is capped at closeGrace. An HTTP resolve already inside the
// library takes no context and cannot be interrupted; closing the library is
// what releases it, and a shutdown that hung on one slow host would be worse.
func (e *Engine) Close() error {
	e.closeOnce.Do(func() {
		e.mu.Lock()
		e.closed = true
		var creating []chan struct{}
		for _, s := range e.starting {
			if s.creating && !s.torrent {
				creating = append(creating, s.ready)
			}
		}
		e.mu.Unlock()
		e.stop()
		close(e.done)
		// A transfer still being created would start after keepRunning has
		// paused the others, and write on after Close returns.
		for _, ready := range creating {
			<-ready
		}
		e.keepRunning()
		waited := make(chan struct{})
		go func() {
			e.wg.Wait()
			close(waited)
		}()
		select {
		case <-waited:
		case <-time.After(closeGrace):
		}
		e.closeErr = e.d.Close()
	})
	return e.closeErr
}

// closeGrace is how long Close waits for its own goroutines before shutting
// the download library down anyway.
const closeGrace = 10 * time.Second

// keepRunning pauses every HTTP transfer still running and waits, for up to
// keepWait, until the library has saved each pause, which writes the record
// the next start carries on from (see resume.go), and writes that record for
// every mend. The library's own Close pauses them as well, but saves those
// pauses after its store has closed.
func (e *Engine) keepRunning() {
	if e.layouts.kept == nil {
		return
	}
	var gids, mending []string
	e.mu.Lock()
	for _, gid := range e.toGopeed {
		gids = append(gids, gid)
	}
	for id := range e.mends {
		mending = append(mending, id)
	}
	e.mu.Unlock()
	// A mended transfer is finished as far as the library goes, so it
	// pauses nothing for it.
	for _, id := range mending {
		e.keepMend(id)
	}
	if len(gids) == 0 {
		return
	}
	running := e.d.GetTasksByFilter(&download.TaskFilter{IDs: gids, Statuses: []base.Status{base.DownloadStatusRunning}})
	if len(running) == 0 {
		return
	}
	waits := make(map[string]chan struct{}, len(running))
	ids := make([]string, 0, len(running))
	for _, t := range running {
		waits[t.ID] = make(chan struct{})
		ids = append(ids, t.ID)
	}
	e.mu.Lock()
	e.keeping = waits
	e.mu.Unlock()
	_ = e.d.Pause(&download.TaskFilter{IDs: ids})
	timeout := time.After(keepWait)
	for _, saved := range waits {
		select {
		case <-saved:
		case <-timeout:
			return
		}
	}
}

// keepWait bounds how long Close waits for the pauses of keepRunning. A
// container is killed ten seconds after it is asked to stop.
const keepWait = 3 * time.Second

// Download starts url into the engine's own folder, with no collision policy.
// It is what the app's backend interface asks of every backend; the app
// starts its own engine jobs with Start.
func (e *Engine) Download(taskID, url string, headers map[string]string, conns int) {
	e.Start(Job{TaskID: taskID, URL: url, Headers: headers, Conns: conns})
}

// Job is one download as the engine takes it.
type Job struct {
	TaskID  string
	URL     string
	Headers map[string]string
	Conns   int
	// Dir is where the file lands; empty means the engine's own folder.
	Dir string
	// Name is the file name to write under, for a caller that knows it better
	// than the server's answer does. Empty takes the server's.
	Name string
	// WorkDir is where the bytes are written while they arrive, when the
	// caller keeps that apart from Dir; empty writes straight into Dir.
	//
	// With a working folder no .part file appears at the destination, and the
	// collision policy is not applied here: the working folder is the wrong
	// place to decide a name, and whoever moves the file into Dir applies it
	// (see internal/workdir). Moving the file is the caller's job, since only
	// it knows whether a checksum or an extraction still needs the file where
	// it is.
	WorkDir string
	// Route is the outbound connection the download goes over. A route with a
	// proxy of its own bypasses the loopback proxy, which is the only place
	// bytes are metered, so a routed download is not throttled.
	Route proxycfg.Route
	// Within is how far inside the network the download may lead when that is
	// less far than the server of URL. Nil leaves it at that server.
	Within *httpx.Scope

	// TorrentSelect names which files of a multi-file torrent to fetch, by
	// index in the resolved file list. Nil fetches all of them, or what
	// FileRules choose.
	TorrentSelect []int
	// FileRules choose the files of a torrent whose TorrentSelect is nil: an
	// upload's from its own file list, a magnet's once the swarm has sent it.
	FileRules torrent.FileRules
	// Trackers are extra announce URLs for a torrent. The library leaves them
	// out for a private .torrent file, but adds them to a magnet before its
	// metadata can say it is private, so for a magnet the caller decides.
	Trackers []string
	// TorrentRoot is where an earlier start of the same task put the torrent,
	// its folder or its single file, which this start takes up again when it
	// lands in the same folder. TorrentName is the torrent's name as far as the
	// caller knows it, which a magnet's link may not carry.
	TorrentRoot, TorrentName string
	// Seed takes a finished torrent up again where its files are, only to seed
	// it: neither its start nor its finish is reported, which are the
	// download's and already happened, only the swarm readings, which count on
	// from SeedFrom's upload and ratio (see seed.go). Its targets count from
	// SeedMark.
	Seed     bool
	SeedFrom core.TorrentStats
	SeedMark core.SeedMark
	// Verify checks every piece of a Seed job's files against the torrent
	// before the client gets it, for files that did not come from the swarm
	// (see seed.go). Recheck checks them as well, and has the client check
	// them itself rather than end the run when they do not pass.
	Verify, Recheck bool

	// Collision is what to do when the resolved name is taken. Empty means no
	// policy at all, unlike collide, where empty means Rename; the older entry
	// points set none and must not get a silent rename.
	Collision collide.Policy
	// MaxCollisionAttempts caps how many counted names a rename tries. Zero
	// means collide's own cap.
	MaxCollisionAttempts int

	// Relink asks whoever handed over URL for a fresh link to the same file,
	// for the ranges a link that stopped working part way left missing (see
	// mend.go). Nil asks URL again.
	Relink func(ctx context.Context) (string, error)
	// RelinkHeaders is Relink for a link bound to headers that come with it,
	// such as a session cookie, which then go with the rest of the requests.
	// It takes Relink's place.
	RelinkHeaders func(ctx context.Context) (string, map[string]string, error)

	// Sources asks for further links to the same file, for a transfer spread
	// over several sources (see multisource.go). Nil fetches from URL alone.
	Sources func(ctx context.Context) []string

	// Once is set for a link that answers a single request, such as a free
	// 1fichier download's. The file is read whole from the response its
	// resolve opened, over one connection, and cannot resume part way.
	Once bool

	// PassOnPlaylists is set for a link taken for a file by its look alone. A
	// stream playlist arriving there fails the job as unsupported, so the app
	// hands the link to the next backend. Only the first bytes tell, since a
	// server can send a playlist under any name, such as master.txt.
	PassOnPlaylists bool

	// RefusePages is set for the HTTP fallback, which gets a link when no
	// backend could do more with it. A web page arriving there is the page
	// itself rather than a download, so the job fails with
	// core.ReasonUnsupportedPlayer and the page is deleted.
	RefusePages bool
}

// writeDir is the folder this job's bytes are written into.
func (j Job) writeDir() string {
	if j.WorkDir != "" {
		return j.WorkDir
	}
	return j.Dir
}

// placed reports whether this job's collision policy is decided here; see
// Job.WorkDir.
func (j Job) placed() bool { return j.Collision != "" && j.WorkDir == "" }

// Start resolves the URL to learn the name, size and kind of resource,
// settles where the file lands, and starts the task.
func (e *Engine) Start(j Job) {
	// Checking closed and calling wg.Add under one lock keeps Close's Wait
	// from starting between the two, which panics with "WaitGroup misuse".
	// The window was hit under the race detector with a live torrent swarm.
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		e.emit(j.TaskID, core.Update{Status: core.StatusError, Err: "shutting down"})
		return
	}
	e.wg.Add(1)
	e.mu.Unlock()

	if j.Dir == "" {
		j.Dir = e.dir
	}
	// The scheme decides the protocol, as it does inside the library, so the
	// caller does not state it a second time.
	isTorrent := torrent.IsURI(j.URL)
	s := e.beginStart(j, isTorrent)
	if isTorrent {
		e.startTorrent(j, s)
		return
	}
	go func() {
		defer e.wg.Done()
		defer e.startEnded(j.TaskID, s)
		if e.takeUp(j, s) {
			return
		}
		rr, again := e.resolveStart(&j, s)
		for again {
			rr, again = e.resolveStart(&j, s)
		}
		if rr == nil {
			return
		}
		gid, err := e.d.Create(rr.ID)
		if err != nil {
			e.emit(j.TaskID, core.Update{Status: core.StatusError, Err: err.Error()})
			return
		}
		e.created(j, gid)
	}()
}

// resolveStart resolves the link of start s and settles where the file lands.
// It returns the resolve for Create, or nil when the start ends here, having
// reported a failure unless it was paused or removed. again asks for another
// call, after a pause closed the resolve and a Resume took the pause back.
func (e *Engine) resolveStart(j *Job, s *start) (rr *download.ResolveResult, again bool) {
	rr, req, opts, err := e.resolve(s.ctx, j)
	if err != nil {
		onward, again := e.resolved(s, *j)
		if onward {
			e.emit(j.TaskID, core.Update{Status: core.StatusError, Err: e.failure(*j, err)})
		}
		return nil, again
	}
	_, size := metaOf(rr.Res)
	// Settled before Create, which starts the transfer.
	name, err := place(*j, rr.Res, opts)
	if err != nil {
		// Report the name with the failure, so the app can pre-empt the
		// collision on a retry.
		if e.proceed(s, *j) {
			u := core.Update{Status: core.StatusError, Name: name, Err: err.Error()}
			if errors.Is(err, collide.ErrNeedsDecision) {
				u.Code, u.Params = core.CodeFileExists, map[string]string{"file": name}
			}
			e.emit(j.TaskID, u)
		}
		return nil, false
	}
	e.emit(j.TaskID, core.Update{Status: core.StatusRunning, Name: name, Size: size})
	// Like the name, read by the library only once Create starts the
	// transfer. Resolve has already filled in the connection count, and each
	// source gets that many.
	if mirrors := e.vetSources(s.ctx, *j, rr.Res); len(mirrors) > 0 {
		req.Extra.(*fhttp.ReqExtra).Mirrors = mirrors
		opts.Extra.(*fhttp.OptsExtra).Connections *= 1 + len(mirrors)
	}
	onward, again := e.resolved(s, *j)
	if !onward {
		return nil, again
	}
	return rr, false
}

// errHungUp stands in for the bare EOF a server that hangs up leaves behind.
var errHungUp = errors.New("the server closed the connection")

// resolve asks the library about j's link. Some servers hang up at once on the
// browser agent the library sends by default, so a link that hangs up is asked
// once more as KnightLoader, and j keeps that agent for the task's later
// requests. An agent the caller set is kept either way.
func (e *Engine) resolve(ctx context.Context, j *Job) (*download.ResolveResult, *base.Request, *base.Options, error) {
	rr, req, opts, err := e.resolveAs(ctx, *j)
	if err == nil || !httpx.HungUp(err) {
		return rr, req, opts, err
	}
	if !hasUserAgent(j.Headers) {
		ours := asKnightLoader(*j)
		rr, req, opts, err = e.resolveAs(ctx, ours)
		if err == nil {
			*j = ours
			return rr, req, opts, nil
		}
		if !httpx.HungUp(err) {
			return rr, req, opts, err
		}
	}
	return nil, nil, nil, errHungUp
}

// resolveAs also returns the request and options, which the library keeps and
// reads again when Create starts the transfer. Once ctx ends, the library
// closes a resolve that Create has not taken, which stops the copy of the file
// it reads ahead into the temp folder.
func (e *Engine) resolveAs(ctx context.Context, j Job) (*download.ResolveResult, *base.Request, *base.Options, error) {
	req := &base.Request{
		URL:    j.URL,
		Extra:  &fhttp.ReqExtra{Method: "GET", Header: j.Headers, Once: j.Once},
		Labels: map[string]string{taskLabel: j.TaskID},
		Proxy:  e.proxyFor(ctx, j),
	}
	opts := &base.Options{Path: j.writeDir(), Name: j.Name, Extra: &fhttp.OptsExtra{Connections: j.Conns}}
	rr, err := e.d.ResolveContext(ctx, req, opts)
	return rr, req, opts, err
}

// asKnightLoader is j sending KnightLoader's agent, on a copy of its headers.
func asKnightLoader(j Job) Job {
	h := make(map[string]string, len(j.Headers)+1)
	maps.Copy(h, j.Headers)
	h["User-Agent"] = httpx.UserAgent()
	j.Headers = h
	return j
}

func hasUserAgent(h map[string]string) bool {
	for k := range h {
		if strings.EqualFold(k, "User-Agent") {
			return true
		}
	}
	return false
}

// place applies the collision policy to the resolved resource, writes the
// chosen name into opts and returns the name to show. It runs here because
// the resolve is the first moment the real name exists, and not at all for a
// job with a working folder.
//
// opts is the struct the download runs with: Resolve keeps the pointer and
// Create takes no options, so a name set here is what the fetcher uses. Its
// path placeholders have been expanded by then, so the reservation happens in
// the folder that is actually written to.
func place(j Job, res *base.Resource, opts *base.Options) (string, error) {
	name, _ := metaOf(res)
	if res != nil && res.Name == "" && j.Name != "" {
		name = j.Name
	}
	resolved := name
	name = fileName(name)
	if !j.placed() || res == nil {
		// The library would write a control character from the link as it
		// is, and flatten a path into one long name.
		if res != nil && res.Name == "" && name != resolved {
			opts.Name = name
		}
		return name, nil
	}
	if res.Name != "" {
		// A resource with its own name is a folder, and Options.Name then
		// names the folder. A file name there would produce a directory
		// called "movie (2).mkv".
		return name, placeFolder(j, res, opts)
	}
	if len(res.Files) == 0 || name == "" {
		// Nothing named, so nothing to reserve; the library picks the name.
		return name, nil
	}
	// The library joins the file's relative path onto opts.Path, and a torrent
	// writes that path itself.
	rel := filepath.FromSlash(res.Files[0].Path)
	if rel != "" && !filepath.IsLocal(rel) {
		return name, fmt.Errorf("not downloaded: the file's folder %q is outside the download folder", res.Files[0].Path)
	}
	dir := filepath.Join(opts.Path, rel)
	r, err := collide.Options{MaxAttempts: j.MaxCollisionAttempts}.
		Handover(filepath.Join(dir, name), j.Collision)
	if err != nil {
		return name, err
	}
	if r.Action == collide.Skipped {
		return filepath.Base(r.Path), fmt.Errorf("not downloaded: %s already exists", r.Path)
	}
	opts.Name = filepath.Base(r.Path)
	return opts.Name, nil
}

// placeFolder is place for a multi-file resource. The task keeps the first
// file's name.
func placeFolder(j Job, res *base.Resource, opts *base.Options) error {
	// The question is asked about one file, by the name the task shows, and a
	// folder in the way is not that file.
	policy := j.Collision
	if policy == collide.Ask {
		policy = collide.Rename
	}
	r, err := collide.Options{MaxAttempts: j.MaxCollisionAttempts}.
		HandoverFolder(filepath.Join(opts.Path, fileName(res.Name)), policy)
	if err != nil {
		return err
	}
	if r.Action == collide.Skipped {
		return fmt.Errorf("not downloaded: %s already exists", r.Path)
	}
	opts.Name = filepath.Base(r.Path)
	return nil
}

// fileName is the single name a resolved name is written under, since a name
// from a server or a torrent can carry a path. A name with no last element,
// such as "..", becomes "_".
func fileName(name string) string {
	if name == "" {
		return ""
	}
	return collide.SafeName(cmp.Or(collide.BaseName(name), "_"))
}

// requestProxy is the route as gopeed reads it. A route without a proxy
// returns nil, which gopeed reads as "use the global config", the metered
// loopback proxy.
//
// RequestProxyModeNone looks right for a direct route but removes the proxy
// handler altogether, which would silently drop the speed limit. socks4 needs
// no check here, since proxycfg refuses it before a Route exists.
func requestProxy(r proxycfg.Route) *base.RequestProxy {
	if !r.Proxied() {
		return nil
	}
	return &base.RequestProxy{
		Mode:   base.RequestProxyModeCustom,
		Scheme: r.Scheme,
		Host:   r.Host,
		Usr:    r.Username,
		Pwd:    r.Password,
	}
}

// proxyFor is the proxy gopeed uses for j. Where that is the loopback proxy it
// is told how far inside the network j may lead, so neither a redirect nor a
// changed DNS answer takes the download into the home network.
func (e *Engine) proxyFor(ctx context.Context, j Job) *base.RequestProxy {
	if p := requestProxy(j.Route); p != nil {
		return p
	}
	e.mu.Lock()
	meter := e.meter
	e.mu.Unlock()
	u, err := url.Parse(j.URL)
	if meter == "" || err != nil {
		return &base.RequestProxy{Mode: base.RequestProxyModeFollow}
	}
	limit := httpx.LimitOfHost(ctx, u.Hostname())
	if j.Within != nil {
		limit = min(limit, *j.Within)
	}
	user, pass := netproxy.Within(limit)
	return &base.RequestProxy{Mode: base.RequestProxyModeCustom, Scheme: "http", Host: meter, Usr: user, Pwd: pass}
}

// Pause stops the task, or the start still resolving its link before the
// library ever runs it. It waits for a Reconnect of the same task to finish
// first, or the resume half of it would undo this pause. No Reconnect starts
// while it runs: one that began after the look would pause the task first,
// leave this pause nothing to do, and then resume it. A held task stays
// stopped when it is released.
func (e *Engine) Pause(taskID string) {
	e.mu.Lock()
	if h := e.holds[taskID]; h != nil {
		h.stopped = true
	}
	e.mu.Unlock()
	if e.pauseMend(taskID) || e.markStart(taskID, (*start).pause) {
		return
	}
	if run := e.runOf(taskID); run != nil {
		e.pauseTorrent(run)
		return
	}
	e.mu.Lock()
	gid := e.toGopeed[taskID]
	if gid == "" {
		e.mu.Unlock()
		return
	}
	r := e.reconnecting[gid]
	e.pausing[gid]++
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.pausing[gid]--
		if e.pausing[gid] == 0 {
			delete(e.pausing, gid)
		}
		e.mu.Unlock()
	}()
	if r != nil {
		<-r.done
		// A reconnect that finds its file gone starts the task over.
		if e.markStart(taskID, (*start).pause) {
			return
		}
	}
	e.filterOp(taskID, e.d.Pause)
}

func (e *Engine) Resume(taskID string) {
	if e.resumeMend(taskID) || e.unpark(taskID) || e.markStart(taskID, func(s *start) { s.paused = false }) {
		return
	}
	if run := e.runOf(taskID); run != nil {
		e.resumeTorrent(run)
		return
	}
	if e.startOver(taskID) {
		return
	}
	e.filterOp(taskID, e.d.Continue)
}

// reconnect is one Reconnect under way. paused and started are closed when
// the library reports that step done, done when Reconnect returns. pausing is
// set once the task was found still running: a pause the library reports
// before that is a Pause that came first. resumed is set once the task is
// continued: a start the library reports before that belongs to the run being
// paused. Guarded by Engine.mu.
type reconnect struct {
	paused, started, done chan struct{}
	pausing, resumed      bool
}

// closeOnce closes ch unless it is closed already, and reports whether it did.
// The caller holds e.mu, which makes the check and the close one step.
func closeOnce(ch chan struct{}) bool {
	select {
	case <-ch:
		return false
	default:
		close(ch)
		return true
	}
}

// reconnectWait bounds each of Reconnect's two waits. Either step only waits
// for the transfer's own goroutines, so this is for a library that has lost
// track of one, not a delay anybody should see.
const reconnectWait = 30 * time.Second

// Reconnectable reports whether the engine is fetching the task over HTTP,
// which is what Reconnect can pick up again.
func (e *Engine) Reconnectable(taskID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.toGopeed[taskID] != ""
}

// Connections reports how many of an HTTP transfer's connections are still
// fetching and how many retries they have needed so far.
func (e *Engine) Connections(taskID string) (open, retries int, ok bool) {
	e.mu.Lock()
	gid := e.toGopeed[taskID]
	e.mu.Unlock()
	if gid == "" {
		return 0, 0, false
	}
	sr, err := e.d.Stats(gid)
	st, isHTTP := sr.(*fhttp.Stats)
	if err != nil || !isHTTP {
		return 0, 0, false
	}
	for _, c := range st.Connections {
		if !c.Completed && !c.Failed {
			open++
		}
		retries += c.RetryTimes
	}
	return open, retries, true
}

// Reconnect drops the task's connections and opens new ones that ask for the
// rest of the file, keeping every byte already written unless the server can
// only send the whole file. It is a pause and a resume, and the app hears of
// neither. It reports false when there is nothing to reconnect: the engine is
// not fetching the task over HTTP, or the task has stopped or is being paused.
//
// The library pauses and resumes on goroutines of its own, and whichever of
// two gets there second wins. A resume overtaken by its own pause leaves a
// transfer that never moves again while the library calls it running, so
// every step waits for the one before it to land.
func (e *Engine) Reconnect(taskID string) bool {
	return e.reconnect(taskID, nil)
}

// reconnect is Reconnect, with between run on the library task while it is
// paused. A failed between still resumes the task, as it was.
func (e *Engine) reconnect(taskID string, between func(gid string) error) bool {
	e.mu.Lock()
	gid := e.toGopeed[taskID]
	if gid == "" || e.closed || e.reconnecting[gid] != nil || e.pausing[gid] > 0 || e.holds[taskID] != nil {
		e.mu.Unlock()
		return false
	}
	r := &reconnect{paused: make(chan struct{}), started: make(chan struct{}), done: make(chan struct{})}
	e.reconnecting[gid] = r
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.reconnecting, gid)
		e.mu.Unlock()
		close(r.done)
	}()

	landed := func(step chan struct{}) bool {
		select {
		case <-step:
			return true
		case <-time.After(reconnectWait):
			return true
		case <-e.done:
			return false
		}
	}
	// A Pause that looked before r was in place has stopped the task by now,
	// though the library may report it only later.
	stopped := []base.Status{base.DownloadStatusPause, base.DownloadStatusError, base.DownloadStatusDone}
	if len(e.d.GetTasksByFilter(&download.TaskFilter{IDs: []string{gid}, NotStatuses: stopped})) == 0 {
		return false
	}
	e.mu.Lock()
	r.pausing = true
	e.mu.Unlock()
	if e.d.Pause(&download.TaskFilter{IDs: []string{gid}}) != nil || !landed(r.paused) {
		return false
	}
	ok := between == nil || between(gid) == nil
	if e.startOver(taskID) {
		return ok
	}
	e.mu.Lock()
	r.resumed = true
	e.mu.Unlock()
	if e.d.Continue(&download.TaskFilter{IDs: []string{gid}}) != nil {
		return false
	}
	return landed(r.started) && ok
}

// Remove drops the task. deleteFiles also erases what was already written,
// which a restart needs; tidying the list does not.
func (e *Engine) Remove(taskID string, deleteFiles bool) {
	e.dropMend(taskID)
	var pending *start
	e.markStart(taskID, func(s *start) {
		s.removed = true
		s.cancel()
		pending = s
	})
	e.mu.Lock()
	delete(e.parked, taskID)
	gid := cmp.Or(e.toGopeed[taskID], e.restored[taskID])
	r := e.reconnecting[gid]
	run := e.runs[taskID]
	delete(e.restored, taskID)
	delete(e.toGopeed, taskID)
	delete(e.toKL, gid)
	delete(e.files, gid)
	delete(e.jobs, taskID)
	delete(e.runs, taskID)
	delete(e.pendingPicks, taskID)
	e.mu.Unlock()
	root, isTorrent := e.takeRoot(taskID)
	// A torrent still being handed over is taken out of the client by its
	// start, which ends with the start's context, before its files go.
	if pending != nil && pending.torrent && deleteFiles {
		select {
		case <-pending.ready:
		case <-e.done:
		}
	}
	// A reconnect's resume would start the transfer again after the delete
	// had paused it, and that transfer, known to nobody, would keep its
	// connection and its file open; Windows then refuses to delete the file.
	if r != nil {
		select {
		case <-r.done:
		case <-e.done:
		}
	}
	if run != nil {
		e.removeTorrent(run)
	}
	if gid != "" {
		_ = e.d.Delete(&download.TaskFilter{IDs: []string{gid}}, deleteFiles)
	}
	if isTorrent && deleteFiles {
		root.remove()
	}
}

func (e *Engine) filterOp(taskID string, op func(*download.TaskFilter) error) {
	e.mu.Lock()
	gid := e.toGopeed[taskID]
	e.mu.Unlock()
	if gid != "" {
		_ = op(&download.TaskFilter{IDs: []string{gid}})
	}
}

func (e *Engine) onEvent(ev *download.Event) {
	if ev.Task == nil {
		return
	}
	if ev.Key == download.EventKeyStart {
		e.mu.Lock()
		if p := settledFile(ev.Task); p != "" {
			e.files[ev.Task.ID] = p
		}
		if r := e.reconnecting[ev.Task.ID]; r != nil && r.resumed {
			closeOnce(r.started)
		}
		e.mu.Unlock()
		return
	}
	e.mu.Lock()
	taskID, ok := e.toKL[ev.Task.ID]
	if !ok && (ev.Key == download.EventKeyDone || ev.Key == download.EventKeyError) && e.creatingLocked() {
		e.early[ev.Task.ID] = ev
		e.mu.Unlock()
		return
	}
	// The pauses Reconnect and Hold make are not pauses of the task, so they
	// are not passed on.
	var own bool
	if r := e.reconnecting[ev.Task.ID]; r != nil && r.pausing && ev.Key == download.EventKeyPause {
		own = closeOnce(r.paused)
	}
	// A resume that failed is as far as the reconnect gets.
	if r := e.reconnecting[ev.Task.ID]; r != nil && r.resumed && ev.Key == download.EventKeyError {
		closeOnce(r.started)
	}
	if h := e.holds[taskID]; h != nil && h.pausing && ok && ev.Key == download.EventKeyPause {
		own = closeOnce(h.paused)
	}
	// A transfer Close keeps is still running as far as the app knows, so it
	// is taken up again after the restart.
	if saved := e.keeping[ev.Task.ID]; saved != nil {
		switch ev.Key {
		case download.EventKeyPause:
			closeOnce(saved)
			own = true
		case download.EventKeyDone, download.EventKeyError:
			closeOnce(saved)
		}
	}
	file := e.files[ev.Task.ID]
	job := e.jobs[taskID]
	e.mu.Unlock()
	if !ok || own {
		return
	}
	switch ev.Key {
	case download.EventKeyProgress:
		if pr := ev.Task.Progress; pr != nil {
			e.emit(taskID, core.Update{Status: core.StatusRunning, Loaded: pr.Downloaded, Speed: pr.Speed, File: file})
		}
	case download.EventKeyPause:
		e.emit(taskID, core.Update{Status: core.StatusPaused, File: file})
	case download.EventKeyDone:
		// A short transfer can finish before its start event is out.
		u := core.Update{Status: core.StatusDone, File: cmp.Or(file, settledFile(ev.Task))}
		if gaps, short := e.missing(ev.Task); short {
			e.startMend(taskID, ev.Task, u.File, gaps)
			return
		}
		if job.PassOnPlaylists || job.RefusePages {
			head := fileHead(u.File)
			if job.PassOnPlaylists && streamPlaylist(head) {
				// The app removes the task with its file before the next
				// backend starts, so the playlist is not left behind as the
				// download.
				e.emit(taskID, core.Update{Status: core.StatusError, Err: errPlaylist, Unsupported: true, File: u.File})
				return
			}
			if job.RefusePages && webPage(head) {
				// No backend comes after the fallback to take the task and
				// its file away.
				e.Remove(taskID, true)
				e.emit(taskID, core.Update{Status: core.StatusError, Err: errPage, Reason: core.ReasonUnsupportedPlayer})
				return
			}
		}
		if pr := ev.Task.Progress; pr != nil {
			u.Loaded = pr.Downloaded
		}
		e.emit(taskID, u)
	case download.EventKeyError:
		// The app classifies the message, the same way for every backend.
		msg := "download error"
		if ev.Err != nil {
			msg = e.failure(job, ev.Err)
		}
		// Before the app hears of the failure, which may start the task
		// again at once.
		e.keepFailed(taskID, ev.Task)
		// With the file, so a restart before the next attempt still knows
		// which leftover is this task's.
		e.emit(taskID, core.Update{Status: core.StatusError, Err: msg, File: file})
	}
}

func (e *Engine) emit(taskID string, u core.Update) {
	if e.onUpdate != nil {
		e.onUpdate(taskID, u)
	}
}

// settledFile is where the library writes a plain HTTP download, with the name
// it settled on. Without a collision policy it renames around any file already
// there, and this is the only place that name can be read, so a task that kept
// the resolved name would otherwise point at somebody else's file. It is empty
// for torrents and folder resources, which are not one file.
//
// It is read from the start event, which the library sends on the goroutine
// that wrote the name, and from the done event, which comes after the transfer
// that started once the name was written. A progress event can come before.
func settledFile(t *download.Task) string {
	m := t.Meta
	if t.Protocol != "http" || m.Res.Name != "" || len(m.Res.Files) == 0 {
		return ""
	}
	f := m.Res.Files[0]
	return filepath.Join(m.Opts.Path, filepath.FromSlash(f.Path), cmp.Or(m.Opts.Name, f.Name))
}

func metaOf(res *base.Resource) (name string, size int64) {
	if res == nil {
		return "", 0
	}
	size = res.Size
	if len(res.Files) > 0 && res.Files[0].Name != "" {
		return res.Files[0].Name, size
	}
	return res.Name, size
}
