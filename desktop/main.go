// Command desktop is KnightLoader's native desktop app: the same server running
// inside a Wails webview window, with its HTTP handler as the asset handler, so
// the UI and the REST API match the container build. The live stream the
// browser gets from /api/ws comes over Wails events instead; see stream.go.
//
// It is a separate Go module so the Wails toolchain never touches the server
// build; .github/workflows/desktop.yml builds it per platform.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/junkerderprovinz/knightloader/internal/api"
	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/backup"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/cnl"
	"github.com/junkerderprovinz/knightloader/internal/desktopdata"
	"github.com/junkerderprovinz/knightloader/internal/flatpak"
	"github.com/junkerderprovinz/knightloader/internal/keepawake"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/logring"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
)

func main() {
	// The installer's scheduled task starts the program this way as the system
	// account, and Update now as an administrator with nowFlag. It must not
	// listen for Click'n'Load or open a window, so it runs before any of that.
	if args := os.Args[1:]; len(args) > 0 && args[0] == updateFlag && (len(args) == 1 || len(args) == 2 && args[1] == nowFlag) {
		if err := updateInstalled(len(args) == 2); err != nil {
			os.Exit(1)
		}
		return
	}
	if runtime.GOOS == "darwin" {
		os.Setenv("PATH", withHomebrew(os.Getenv("PATH")))
	}
	useAppImageLoaders()
	restarted, unlocked := waitForPrevious(os.Args)

	// Must be set before app.New; the default is "container".
	buildinfo.Deployment = "desktop"
	// The desktop opens no listener, so it never announces, but it still
	// listens for servers on its network.
	buildinfo.DiscoveryEnabled = true

	dataDir := dataDir()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}

	// The window comes first because the boot below assumes it has the data
	// folder to itself. A second launch brings the first window back and
	// exits here, inside application.New, since two copies would share one
	// data folder and one Click'n'Load port. The installer finds the running
	// copy by this lock and closes it before replacing it. The interface and
	// the services join once the app exists.
	var shown atomic.Pointer[Tray]
	assets := &lateHandler{}
	wails := application.New(application.Options{
		Name:        "KnightLoader",
		Description: "Self-hosted, cross-platform download manager",
		Icon:        appIcon,
		// The API is the whole asset server, the interface included, so the
		// window opens no port of its own.
		Assets: application.AssetOptions{Handler: assets, Middleware: ownPageOnly},
		// The close button decides alone whether the program ends; see
		// Tray.closing.
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           webviewDataDir(),
		},
		Linux: linuxOptions(),
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID(dataDir),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if t := shown.Load(); t != nil {
					t.ShowMain()
				}
			},
		},
	})

	box, err := lockbox.Open(dataDir, lockbox.Options{Env: os.Getenv(appkey.EnvVar), Store: storedKey{osCredentials{}}})
	if err != nil {
		log.Fatalf("start: %v", err)
	}
	if box.Locked() {
		askForPassword(wails, assets, box)
		return
	}
	// A restore uploaded in the window waits for this start; see internal/backup.
	if applied, manifest, err := backup.ApplyPending(dataDir, box.Key()); errors.Is(err, backup.ErrHalfRestored) {
		log.Fatalf("start: %v; the next start tries to put them back", err)
	} else if err != nil {
		log.Printf("a staged restore could not be fully applied (%v); starting with the data already on disk", err)
	} else if applied {
		log.Printf("restored from a backup made by %s (%s build) on %s",
			manifest.Version, manifest.Deployment, manifest.CreatedAt.Format(time.RFC3339))
	}
	seedSamples(dataDir, box.Key())
	a, err := app.NewWithBox(dataDir, box)
	if err != nil {
		log.Fatalf("start: %v", err)
	}
	// Before api.Handler, which puts the lock in front of every route.
	lock := masterkey.NewGuard(dataDir, box.AppPassword())
	a.MasterLock = lock
	// The key opens by itself, so the downloads go on, and the window waits for
	// the password unless it was typed a moment ago.
	lock.Lock()
	if unlocked {
		if h, err := readHandover(os.Stdin, box, time.Now()); err != nil {
			log.Printf("desktop password: %v", err)
		} else {
			lock.Open()
			// The program before had no backups to lock with it.
			if box.Fits(lockbox.AppAccount, h.Secret) {
				if err := box.SetPassword(lockbox.AppAccount, h.Secret); err != nil {
					log.Printf("desktop password: %v", err)
				}
			}
		}
	}
	lockCtx, stopLock := context.WithCancel(context.Background())
	go lock.Run(lockCtx)

	// The browser whose Click'n'Load buttons post to 127.0.0.1 runs on this
	// machine, so the desktop build listens the way the server does, KL_CNL
	// included.
	a.CnL = cnl.Listen(a, a.ModuleOff("cnl"))

	// Outside app.New because every test calls the constructor and this spawns
	// four processes. KL_STARTUP_CHECK=0 turns it off, as on the server.
	if os.Getenv("KL_STARTUP_CHECK") != "0" {
		a.StartStartupCheck()
	} else {
		a.MarkStartupCheckOff()
	}
	// The first start fetches yt-dlp, ffmpeg and Deno into the data folder, and
	// the automatic update keeps them current. A video link without yt-dlp
	// lands as one plain row, and so does one without ffmpeg, which yt-dlp
	// needs to join picture and sound.
	a.InstallMissingTools = true
	a.StartYtdlpAutoUpdate()
	// A site signed in to in a browser here is signed in to in the app.
	a.StartBrowserSessions()
	a.StartXFSLogins()
	a.StartOfflineHosterCheck()
	// The qBittorrent that carries the torrents, fetched by the first start too.
	if os.Getenv("KL_QBITTORRENT") != "0" {
		a.StartQBittorrent()
	}

	// Window and tray preferences stay out of settings.Settings, which every
	// connected browser reads and writes; see config.go.
	tray := newTray(a, filepath.Join(dataDir, "desktop.json"))
	tray.locked = lock.Locked

	// RequestExit stays nil here because the window and tray already shut
	// down through a.Close.

	// A newer release is downloaded in the background and starts next time;
	// see updates.go. The copy installed for all users leaves that to the
	// installer's scheduled task, which reads the switch from ProgramData, and
	// only passes on the news.
	installed := isInstalled()
	if installed {
		if dir, err := machineData(); err == nil {
			a.Settings.KeepAutoUpdateIn(filepath.Join(dir, machineSettingsFile))
		}
	}
	up := newUpdater(log.Printf, func(version string) { tray.emit(updateReadyEvent, version) })
	up.restart = func() bool { return a.RestartIntoUpdate() }
	a.UpdateReady = up.readyVersion
	updateCtx, stopUpdates := context.WithCancel(context.Background())
	a.InstallUpdate = func() error { return up.install(updateCtx, installed) }
	a.UpdateProgress = up.currentProgress
	a.UpdateCheck = up.check
	var restarting atomic.Bool
	if installed {
		go up.follow(updateCtx)
	} else {
		go up.run(updateCtx, func() bool { return a.Settings.Get().AutoUpdate })
	}

	// Only the desktop can put the machine to sleep; internal/idleaction offers
	// the action when this is set. See power.go. A Flatpak cannot: Flathub
	// does not let a sandbox talk to logind, and no portal suspends.
	if flatpak.ID() == "" {
		a.RequestSuspend = requestSuspend
	}

	// The other half of power: while a download or the work after it runs and
	// the setting is on, the machine stays up. See awake_*.go for how each OS
	// is asked.
	awake := keepawake.New(keepawake.Options{
		Busy:    a.Working,
		Enabled: func() bool { return a.Settings.Get().KeepAwake },
		Hold:    preventSleep,
	})
	awake.Start()

	// Wails turns WebKit's DMA-BUF renderer off on NVIDIA itself, but cannot
	// see the driver from inside a Flatpak.
	if flatpak.ID() != "" && os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" && flatpak.NVIDIARenders("/sys", os.Getenv) {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}

	// The page calls these as main.DesktopFiles, main.HubBridge,
	// main.SignInBridge, main.Tray, main.LinkPopup and main.Accent; see
	// web/src/lib/desktop.ts.
	desktopFiles := newDesktopFiles(a)
	hubBridge := newHubBridge(a, tray.emitTo)
	hubBridge.locked = lock.Locked
	signInBridge := newSignInBridge(a, tray.emitTo)
	signInBridge.locked = lock.Locked
	// A locked window gets no more of the list or of a sign-in page, and every
	// page shows the unlock screen at once.
	lock.OnChange(func(locked bool) {
		if locked {
			hubBridge.dropAll()
			signInBridge.drop()
		}
		tray.emit(masterLockEvent, locked)
	})
	popup := newLinkPopup(a, tray)

	for _, svc := range []application.Service{
		application.NewService(desktopFiles),
		application.NewService(hubBridge),
		application.NewService(signInBridge),
		application.NewService(tray),
		application.NewService(popup),
		application.NewService(&Accent{}),
	} {
		wails.RegisterService(svc)
	}
	assets.Handler = api.Handler(a)
	shown.Store(tray)
	// MinWidth leaves the page the 768px that keep it out of the phone layout
	// (web/src/lib/phoneLayout.ts), since the settings here have no row for its
	// bottom bar, with 16px to spare for a display scale that rounds down.
	//
	// On Windows and Linux the page draws the title bar in the house style
	// (web/src/components/WindowBar.tsx). Windows keeps the frame's shadow,
	// rounded corners and Snap; the page does the dragging and the resizing.
	// macOS keeps its native title bar and the traffic lights people expect, and
	// KDE Plasma its own bar on Wayland.
	systemFrame := systemDecorates()
	window := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "KnightLoader",
		Width:            1100,
		Height:           780,
		MinWidth:         784,
		MinHeight:        480,
		Frameless:        runtime.GOOS != "darwin" && !systemFrame,
		BackgroundColour: tray.ground(),
		URL:              startURL(installerLanguage(), systemFrame),
		// A restart comes from a click in the window, which comes back.
		Hidden: tray.effectiveStartHidden() && !restarted,
	})
	tray.attach(wails, window)
	popup.attach(wails, tray)
	a.RestartIntoUpdate = func() bool {
		if !restarting.CompareAndSwap(false, true) {
			return false
		}
		// After the answer has left, since the quit takes the server down.
		time.AfterFunc(200*time.Millisecond, wails.Quit)
		return true
	}

	// Wails reads the clipboard on the main thread, so the watch starts once
	// the app runs.
	clip := newClipWatch(a, wails.Clipboard.Text, func(o clipOutcome) {
		if lock.Locked() {
			return
		}
		tray.emitTo("main", clipWatchEvent, o)
		popup.offer(o)
	})
	clipCtx, stopClip := context.WithCancel(context.Background())
	popup.add = func(target string, links []string) {
		if !lock.Locked() {
			clip.send(clipCtx, target, links, true)
		}
	}
	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go clip.run(clipCtx)
	})

	wails.OnShutdown(func() {
		stopLock()
		stopClip()
		// Links copied a moment ago may still be looked at, and stop waits.
		a.CallOff()
		clip.stop()
		hubBridge.stop()
		stopUpdates()
		up.stop()
		tray.onShutdown()
		a.CnL.Stop()
		// Before a.Close, whose task list the guard reads.
		_ = awake.Close()
		_ = a.Close()
		// After a.Close so the shutdown's own records reach the file.
		// Writes are unbuffered; closing releases the Windows handle.
		_ = logring.CloseFile()
	})
	prepareWindows(desktopID())
	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
	if restarting.Load() {
		if err := startAgain(); err != nil {
			log.Printf("update: could not start the new version: %v", err)
		}
	}
}

// lateHandler serves through the API handler, which exists only once the app
// has booted. The window asks for nothing before then.
type lateHandler struct{ http.Handler }

// dataDir follows product, so the test build keeps its downloads, accounts and
// group apart from a real installation on the same machine.
func dataDir() string { return desktopdata.Dir(product) }

// webviewDataDir is where WebView2 keeps the window's storage. Wails would name
// it after the executable, which is KnightLoader.exe in the test build as well;
// following product keeps a real installation on Wails' default folder.
func webviewDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, product+".exe")
	}
	return ""
}

// desktopID is the name of the app's desktop file, without its ending.
func desktopID() string {
	if id := flatpak.ID(); id != "" {
		return id
	}
	return appID
}

// instanceID is the single-instance lock for dir. A copy on its own KL_DATA
// folder gets a lock of its own, so it runs beside the usual one. A Flatpak may
// own bus names under its own ID alone.
func instanceID(dir string) string {
	base := desktopID()
	if os.Getenv("KL_DATA") == "" {
		return base
	}
	// The letter keeps the element a valid bus name, which may not start with a digit.
	sum := sha256.Sum256([]byte(dir))
	return base + ".d" + hex.EncodeToString(sum[:4])
}

// linuxOptions names the program to GTK. Inside a Flatpak the name is the
// app's ID, the only one the sandbox lets it own on the bus and the one the
// desktop matches a window to the app's launcher by.
func linuxOptions() application.LinuxOptions {
	opts := application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: "KnightLoader"}
	if id := flatpak.ID(); id != "" {
		opts.ApplicationID = id
		opts.ProgramName = id
	}
	return opts
}
