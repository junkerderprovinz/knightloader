// Command knightloader runs the KnightLoader server: the download engine, the
// REST and WebSocket API, the embedded web UI and the Click'n'Load listener, all
// in one process.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/api"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/bridge"
	"github.com/junkerderprovinz/knightloader/internal/browserhost"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/filemode"
	"github.com/junkerderprovinz/knightloader/internal/fileowner"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/privdrop"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// shutdownGrace bounds how long a graceful stop waits for in-flight HTTP
// requests, so a backup download running at that moment can still finish.
// Docker kills the process ten seconds after it asks it to stop, and a.Close,
// which pauses the downloads and keeps them for the next start, has to fit in
// what is left.
const shutdownGrace = 5 * time.Second

func main() {
	if len(os.Args) > 1 && os.Args[1] == browserhost.Arg {
		if err := browserhost.Main(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	// Bridge mode downloads nothing and keeps no data. It exists because every
	// Click'n'Load site posts to 127.0.0.1, so a NAS install cannot be reached
	// from the browser any other way.
	remote := flag.String("bridge", "", "run as a Click'n'Load bridge to a remote KnightLoader (e.g. http://nas:8749)")
	remotePw := flag.String("bridge-password", "", "the remote instance's UI password, when it has one (KL_BRIDGE_PASSWORD keeps it out of the process list)")
	// Also needs the bridgeclipboard build tag; see internal/bridge/clipboard.go.
	watchClipboard := flag.Bool("bridge-clipboard", false, "watch the OS clipboard for hoster links while bridging (build with -tags bridgeclipboard)")
	resetTwoFactor := flag.Bool("reset-2fa", false, "gone: the password reset on the sign-in page turns the second factor off with it")
	version := flag.Bool("version", false, "print the version and commit, then exit")
	flag.Parse()

	if *version {
		fmt.Println(buildinfo.Describe("knightloader"))
		return
	}

	// First, so nothing below runs as root: the reset, the bridge, the store
	// and the listener all start as PUID:PGID. A bridge keeps no
	// data, so it has no folders to hand over.
	serving := *remote == "" && flag.NArg() == 0 && !*resetTwoFactor
	dropRoot(*remote == "", serving)

	// Beside the running server, whose data it only reads.
	if flag.Arg(0) == "unseal" {
		if err := unseal(env("KL_DATA", defaultDataDir()), flag.Args()[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
			log.Fatalf("unseal: %v", err)
		}
		return
	}

	if flag.Arg(0) == "allow-host" {
		base, err := api.ParseBasePath(os.Getenv("KL_BASE_PATH"))
		if err == nil {
			err = allowHost(env("KL_ADDR", ":8749"), base, flag.Args()[1:], os.Stdout)
		}
		if err != nil {
			log.Fatalf("allow-host: %v", err)
		}
		return
	}

	// Before anything creates a file or starts a helper program, which
	// inherits the mask.
	if v := os.Getenv("UMASK"); v != "" {
		if err := filemode.Apply(v); err != nil {
			log.Printf("UMASK ignored: %v", err)
		} else {
			log.Printf("UMASK=%s applied: new files come out %04o, new folders %04o",
				v, filemode.File&^filemode.Mask(), filemode.Dir&^filemode.Mask())
		}
	}

	if *remote != "" {
		runBridge(*remote, cmp.Or(*remotePw, os.Getenv("KL_BRIDGE_PASSWORD")), *watchClipboard)
		return
	}

	dataDir := env("KL_DATA", defaultDataDir())

	if *resetTwoFactor {
		log.Fatal("reset-2fa: this is gone. Ask for a reset code on the sign-in page instead: it shows in this log, " +
			"and the reset that takes it sets a new password and turns the second factor off")
	}

	// Checked before anything is opened, so a typo stops the start at once.
	base, err := api.ParseBasePath(os.Getenv("KL_BASE_PATH"))
	if err != nil {
		log.Fatalf("KL_BASE_PATH: %v", err)
	}
	buildinfo.BasePath = base

	// An unwritable data directory otherwise fails later as a bare "permission
	// denied" from SQLite. This names the owner, our uid and the chown to run.
	// dropRoot only hands over empty folders: chowning one with something in
	// it, a mounted share say, would rewrite the ownership of somebody's
	// library.
	if line, ok := fileowner.Advise(dataDir); ok {
		log.Print(line)
	}

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}

	box, err := lockbox.Open(dataDir, lockbox.Options{Env: os.Getenv(appkey.EnvVar), Machine: privdrop.MachineIDs})
	if err != nil {
		log.Fatalf("start: %v", err)
	}

	addr := env("KL_ADDR", ":8749")
	var on *front
	var gate *api.StartGate
	if box.Locked() {
		if on, err = listen(addr); err != nil {
			log.Fatalf("listen: %v", err)
		}
		gate = api.NewStartGate(box.Unlock)
		on.serve(gate)
		log.Printf("the data in %s is locked: open KnightLoader on %s and enter the password or a recovery code", dataDir, addr)
		if err := on.waitFor(gate.Unlocked()); err != nil {
			on.shutdown()
			log.Printf("stopped before the data was unlocked: %v", err)
			return
		}
		log.Printf("the data in %s is unlocked, starting", dataDir)
	}

	// A staged restore has to land before anything opens the store or
	// settings.json; see internal/backup.
	if applied, manifest, err := backup.ApplyPending(dataDir, box.Key()); errors.Is(err, backup.ErrHalfRestored) {
		log.Fatalf("start: %v; the next start tries to put them back", err)
	} else if err != nil {
		// Either every live file is as it was or only the cleanup is left, so
		// starting up is safe.
		log.Printf("a staged restore could not be fully applied (%v); starting with the data already on disk", err)
	} else if applied {
		log.Printf("restored from a backup made by %s (%s build) on %s",
			manifest.Version, manifest.Deployment, manifest.CreatedAt.Format(time.RFC3339))
	}

	// A failure past this point returns through the deferred cleanup, which
	// closes the app, and only then exits. log.Fatal would skip it.
	failed := false
	defer func() {
		if failed {
			os.Exit(1)
		}
	}()

	a, err := app.NewWithBox(dataDir, box)
	if err != nil {
		log.Printf("start: %v", err)
		failed = true
		return
	}
	if !box.State().Recoverable {
		log.Printf("the data in %s is not encrypted yet. Set a password, or sign in once with the one you have", dataDir)
	}
	defer a.Close()
	// app.New armed the optional log file. Records are written unbuffered, so
	// closing only releases the handle, which Windows needs before anything else
	// can open the file.
	defer func() { _ = logring.CloseFile() }()

	// The looks at the XFileSharing logins, the account health sweep and the
	// daily yt-dlp update belong to the binaries rather than app.New, which
	// every test calls.
	a.StartXFSLogins()
	a.StartAccountHealthNow()
	a.StartYtdlpAutoUpdate()
	// The qBittorrent that carries the torrents, fetched at its pinned
	// version into the data folder; KL_QBITTORRENT=0 opts out.
	if envInt("KL_QBITTORRENT", 1) == 1 {
		a.StartQBittorrent()
	}
	a.StartOfflineHosterCheck()
	// Signed in to a site in a browser on this machine means signed in here;
	// in a container this does nothing.
	a.StartBrowserSessions()

	// A port inside a container is not the 127.0.0.1:9666 a browser posts to,
	// so the container opens none unless KL_CNL asks for it, as with host
	// networking (see the cnl row in routes_features.go).
	if !buildinfo.InContainer() || os.Getenv("KL_CNL") != "" {
		a.CnL = cnl.Listen(a, a.ModuleOff("cnl"))
		defer a.CnL.Stop()
	}

	// Buffered by one and sent without blocking, so a double-clicked quit does
	// not stall the second caller; one pending shutdown is as good as two.
	exit := make(chan bool, 1) // false = quit, true = restart
	a.RequestExit = func(restart bool) bool {
		select {
		case exit <- restart:
			return true
		default:
			return false // a shutdown is already pending
		}
	}

	if on == nil {
		if on, err = listen(addr); err != nil {
			log.Printf("listen: %v", err)
			failed = true
			return
		}
	}
	buildinfo.DiscoveryEnabled = true
	// The members of the relay this instance serves ask its UDP port which
	// address they come from, before they punch a direct path to each other.
	if stun, err := net.ListenPacket("udp", addr); err != nil {
		log.Printf("no STUN on UDP %s, members of the relay served here link through it alone: %v", addr, err)
	} else {
		defer func() { _ = stun.Close() }()
		go func() { _ = api.ServeSTUN(a, stun) }()
	}
	if gate == nil {
		on.serve(api.Handler(a))
	} else {
		gate.Through(api.Handler(a))
	}
	log.Printf("KnightLoader listening on %s (data: %s)", addr, dataDir)

	// The start report runs after net.Listen because statting a folder on a
	// dead mount blocks until the mount times out, and the HEALTHCHECK's ten
	// second start period would then restart the container in a loop.
	// KL_STARTUP_CHECK=0 records that the check was off, so an empty report is
	// not read as a clean one.
	if envInt("KL_STARTUP_CHECK", 1) == 1 {
		a.StartStartupCheck()
	} else {
		a.MarkStartupCheckOff()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-stop:
		log.Printf("shutting down (%s)", sig)
	case restart := <-exit:
		if restart {
			log.Printf("restarting (requested over the API)")
		} else {
			log.Printf("shutting down (requested over the API)")
		}
	case err := <-on.ended:
		// The listener stopped without Shutdown, usually because the address
		// was already in use.
		if err != nil {
			log.Printf("serve: %v", err)
			failed = true
		}
		return
	}

	// Quit and restart are the same from here on: under Docker or Unraid the
	// supervisor brings the process back, so exiting is what a restart is.
	on.shutdown()
}

// front is the port of the server and what answers on it.
type front struct {
	listener net.Listener
	srv      *http.Server
	// ended gets why the server stopped, nil after shutdown.
	ended chan error
}

func listen(addr string) (*front, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	// Only the resolved address says whether we listen beyond loopback, since
	// the default ":8749" means every interface. It also carries the port that
	// kit/lan announces.
	if host, portStr, err := net.SplitHostPort(listener.Addr().String()); err == nil {
		ip := net.ParseIP(host)
		buildinfo.ListensWidely = host == "" || (ip != nil && !ip.IsLoopback())
		if n, err := strconv.Atoi(portStr); err == nil {
			buildinfo.ListenPort = n
		}
	}
	return &front{listener: listener, ended: make(chan error, 1)}, nil
}

func (f *front) serve(h http.Handler) {
	f.srv = newServer(h)
	go func() {
		err := f.srv.Serve(f.listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		f.ended <- err
	}()
}

// waitFor returns once done is closed, or why the server stops before that.
func (f *front) waitFor(done <-chan struct{}) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	case err := <-f.ended:
		return err
	}
}

func (f *front) shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := f.srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: not every in-flight request finished within %s: %v", shutdownGrace, err)
	}
}

// newServer bounds what a connection may hold without doing anything: the
// headers have to arrive in time and an idle keep-alive is closed, so slow or
// abandoned clients cannot pin a goroutine each. There is no ReadTimeout or
// WriteTimeout, which would cut the live stream, a large upload and a file
// being served.
//
// Every request's context ends when Shutdown begins. A player reading a file
// that is still downloading waits on it for its bytes, and would otherwise
// hold the shutdown for the whole grace.
func newServer(h http.Handler) *http.Server {
	base, stop := context.WithCancel(context.Background())
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	srv.RegisterOnShutdown(stop)
	return srv
}

// runBridge serves Click'n'Load locally and forwards everything it receives to
// a remote instance. It blocks until interrupted.
func runBridge(remote, password string, watchClipboard bool) {
	b, err := bridge.New(bridge.Options{Remote: remote, Password: password})
	if err != nil {
		log.Fatalf("bridge: %v", err)
	}
	// A bridge that cannot reach its remote would swallow links while the site
	// still reports success, so fail at start instead.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	err = b.Check(ctx)
	cancel()
	if err != nil {
		log.Fatalf("bridge: %s is not reachable: %v", b.Remote(), err)
	}

	port := envInt("KL_CNL", 9666)
	if port <= 0 {
		port = 9666
	}
	c := cnl.New(b)
	if err := c.Start(port); err != nil {
		log.Fatalf("bridge: Click'n'Load port %d is taken (%v); is another Click'n'Load downloader or another bridge running?", port, err)
	}
	defer c.Close()
	log.Printf("Click'n'Load bridge on 127.0.0.1:%d, forwarding to %s", port, b.Remote())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	watchCtx, cancelWatch := context.WithCancel(context.Background())
	defer cancelWatch()
	if watchClipboard {
		go b.WatchClipboard(watchCtx)
	}

	<-stop
	log.Printf("bridge stopped")
}

// dropRoot switches a process started as root to PUID:PGID after giving that
// account the empty folders Docker created for a first start; see
// internal/privdrop and docs/decisions.md. Started as anyone else, it does
// nothing. withBrowser also starts the process the sign-in browser runs from,
// which a command beside the running server must not take from it.
func dropRoot(handOver, withBrowser bool) {
	var dirs []string
	if handOver {
		dirs = startFolders()
	}
	var asRoot func()
	if bin := os.Getenv("KL_CHROMIUM"); withBrowser && bin != "" && buildinfo.InContainer() {
		asRoot = func() {
			if err := browserhost.Start(env("KL_DATA", defaultDataDir()), bin); err != nil {
				log.Printf("the sign-in browser gets no account of its own and runs as KnightLoader's: %v", err)
			}
		}
	}
	res, err := privdrop.Drop(dirs, asRoot)
	if err != nil {
		log.Fatalf("started as root and could not switch to PUID/PGID: %v", err)
	}
	if !res.Applied {
		return
	}
	for _, err := range res.Failed {
		log.Printf("could not hand a folder over: %v", err)
	}
	me := fileowner.Who()
	runsAs := fmt.Sprintf("%d:%d", me.UID, me.GID)
	if me.User != "" {
		runsAs += " (" + me.User + ")"
	}
	if len(res.Handed) == 0 {
		log.Printf("started as root, now running as %s; no folder needed a new owner", runsAs)
		return
	}
	log.Printf("started as root, gave %s to %d:%d, now running as %s",
		strings.Join(res.Handed, ", "), res.UID, res.GID, runsAs)
}

// startFolders are the folders a fresh install mounts: the data directory, the
// download folder inside it and the drop folders. /watch is the mount point
// docs/installing.md uses; the image does not create it, so it only exists
// when something is mounted there.
func startFolders() []string {
	var dirs []string
	if d := os.Getenv("KL_DATA"); d != "" {
		dirs = append(dirs, d, filepath.Join(d, settings.DownloadsDirName))
	}
	dirs = append(dirs, "/watch")
	return append(dirs, filepath.SplitList(os.Getenv("KL_WATCH_DIRS"))...)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func defaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "KnightLoader")
	}
	return "kl-data"
}
