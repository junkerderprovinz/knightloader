package api

// Quitting and restarting the process, and telling the interface which label
// fits the build it is talking to. App owns no server or signal loop, so both
// action routes ask whatever embeds it to drain and exit (app.App.RequestExit).

import (
	"net/http"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/flatpak"
	"github.com/junkerderprovinz/knightloader/internal/hostos"
	"github.com/junkerderprovinz/knightloader/internal/update"
)

// DeploymentInfo is what the interface needs to label a quit or restart
// control correctly for this build.
type DeploymentInfo struct {
	// Deployment is "container" or "desktop"; see buildinfo.Deployment.
	Deployment string `json:"deployment"`
	// Kind is what the instance cards call this instance; see instanceKind.
	Kind string `json:"kind"`
	// CanQuit and CanRestart report whether RequestExit is wired at all. They
	// are separate fields so a build could offer only one without changing the
	// response shape.
	CanQuit    bool `json:"canQuit"`
	CanRestart bool `json:"canRestart"`
	// Note is untranslated English about what quit and restart do in this
	// build, like Feature.Reason.
	Note string `json:"note"`
	// UpdatesFromStore says Flatpak owns this copy's files and installs its
	// newer versions, so the app never replaces itself.
	UpdatesFromStore bool `json:"updatesFromStore"`
	// Engines are the libraries compiled in that do a share of the work
	// somebody sees, which the Updates card lists beside the programs.
	Engines []buildinfo.Module `json:"engines"`
	// Installer is the PommelPorter version the desktop build's installer
	// carries, which the Components card lists last; see buildinfo.Installer.
	Installer string `json:"installer,omitempty"`
}

// engineModules are the libraries Engines names, in the order the card lists them.
var engineModules = []string{
	"github.com/GopeedLab/gopeed",
	"github.com/nwaples/rardecode/v2",
	"github.com/bodgit/sevenzip",
	"github.com/dop251/goja",
	"github.com/ncruces/go-sqlite3",
}

// instanceAbout is what the other instances of the group show under this
// one's name.
type instanceAbout struct {
	Kind    string `json:"kind"`
	System  string `json:"system"`
	Version string `json:"version"`
}

func registerLifecycle(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/system/about",
		"what kind of instance this is, the system it runs on and its release, for the cards of the other instances",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, instanceAbout{Kind: instanceKind(), System: hostos.Name(buildinfo.Deployment), Version: buildinfo.Version})
		})
	reg.Add(http.MethodGet, "/api/system/deployment",
		"which build this is, and what quitting or restarting it actually does here",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, deploymentInfo(a))
		})

	reg.Add(http.MethodPost, "/api/system/quit",
		"drain in-flight work and exit; whether the process comes back is decided entirely by whatever runs it",
		func(w http.ResponseWriter, r *http.Request) {
			requestExit(w, a, false)
		})

	reg.Add(http.MethodPost, "/api/system/restart",
		"the identical action as quit, under the name that fits a supervised deployment",
		func(w http.ResponseWriter, r *http.Request) {
			requestExit(w, a, true)
		})

	reg.Add(http.MethodGet, "/api/system/update-check",
		"whether a newer release exists on GitHub than this build's own version, and on desktop which one waits for the next start",
		func(w http.ResponseWriter, r *http.Request) {
			var info update.Info
			if a.UpdateCheck != nil {
				info = a.UpdateCheck(r.Context())
			} else {
				info = update.Check(r.Context(), buildinfo.Version)
			}
			if a.UpdateReady != nil {
				info.Ready = a.UpdateReady()
			}
			writeJSON(w, info)
		})

	reg.Add(http.MethodGet, "/api/system/update-install",
		"how far the update asked for with POST has come",
		func(w http.ResponseWriter, r *http.Request) {
			if a.UpdateProgress == nil {
				http.Error(w, "only the desktop build installs its own updates", http.StatusNotImplemented)
				return
			}
			writeJSON(w, a.UpdateProgress())
		})

	reg.Add(http.MethodPost, "/api/system/update-restart",
		"desktop: end the program and start the version an update put in place",
		func(w http.ResponseWriter, r *http.Request) {
			if a.RestartIntoUpdate == nil {
				http.Error(w, "only the desktop build starts itself again", http.StatusNotImplemented)
				return
			}
			if a.UpdateReady == nil || a.UpdateReady() == "" {
				writeRefusal(w, http.StatusConflict, "notReady", "no update waits for a restart", nil)
				return
			}
			if !a.RestartIntoUpdate() {
				writeRefusal(w, http.StatusConflict, "shuttingDown", "a shutdown is already in progress", nil)
				return
			}
			writeJSONStatus(w, http.StatusAccepted, map[string]string{"status": "restarting"})
		})

	reg.Add(http.MethodPost, "/api/system/update-install",
		"desktop: download the newest release now, put it in place and restart into it",
		func(w http.ResponseWriter, r *http.Request) {
			if a.InstallUpdate == nil {
				http.Error(w, "only the desktop build installs its own updates", http.StatusNotImplemented)
				return
			}
			if err := a.InstallUpdate(); err != nil {
				writeRefusal(w, http.StatusConflict, update.Code(err), err.Error(), nil)
				return
			}
			writeJSONStatus(w, http.StatusAccepted, a.UpdateProgress())
		})
}

func deploymentInfo(a *app.App) DeploymentInfo {
	info := DeploymentInfo{
		Deployment: buildinfo.Deployment,
		Kind:       instanceKind(),
		CanQuit:    a.RequestExit != nil,
		CanRestart: a.RequestExit != nil,
		Engines:    buildinfo.Modules(engineModules...),
		Installer:  strings.TrimPrefix(buildinfo.Installer, "v"),

		UpdatesFromStore: flatpak.ID() != "",
	}
	if buildinfo.Deployment == "desktop" {
		info.Note = "this is the desktop build; quit and restart drain the same way closing the window does"
	} else {
		info.Note = "this is a container build; whether the process comes back after Quit or Restart is decided " +
			"entirely by your container's own restart policy, not by which of the two you press; both do the same thing"
	}
	return info
}

// requestExit is the shared body of quit and restart. The flag only reaches
// the caller's log line; the drain-and-exit sequence is the same.
func requestExit(w http.ResponseWriter, a *app.App, restart bool) {
	if a.RequestExit == nil {
		http.Error(w, "this build has no way to stop the process from an API call", http.StatusNotImplemented)
		return
	}
	if !a.RequestExit(restart) {
		writeJSONStatus(w, http.StatusConflict, map[string]string{"status": "a shutdown is already in progress"})
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"status": "shutting down"})
}
