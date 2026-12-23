package api

import (
	"net/http"
	"runtime/debug"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/parleyport/kit/components"
)

func registerComponents(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/components/update",
		"how far Update now has come: yt-dlp, ffmpeg and Deno, each with what its update came to",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.ComponentUpdateState())
		})

	// The run outlives the request: ffmpeg alone can take many minutes over a
	// slow line, and GET follows it.
	reg.Add(http.MethodPost, "/api/components/update",
		"ask after every component at once and fetch what is newer, whatever the automatic update would do",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSONStatus(w, http.StatusAccepted, a.StartComponentUpdate())
		})

	reg.Add(http.MethodGet, "/api/components/kit",
		"the parts the group connections and the encryption are built on, Yggdrasil, age and Adiantum, each with the version this build carries",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, kitComponents())
		})

	reg.Add(http.MethodGet, "/api/components/qbittorrent",
		"the qBittorrent this instance runs: its state, the version running, the version held and the versions to choose from",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.QBittorrentStatus())
		})

	reg.Add(http.MethodPost, "/api/components/qbittorrent/start",
		"fetch and start the qBittorrent this instance runs again, after a try that failed",
		func(w http.ResponseWriter, r *http.Request) {
			a.StartQBittorrent()
			writeJSONStatus(w, http.StatusAccepted, a.QBittorrentStatus())
		})
}

// kitComponent is a row of the Info page's Components card, which names a
// program and its version and opens its repository.
type kitComponent struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	RepoURL string `json:"repoUrl"`
}

func kitComponents() []kitComponent {
	var out []kitComponent
	for _, c := range components.List() {
		out = append(out, kitComponent{Name: c.Name, Version: c.Version, RepoURL: c.RepoURL})
	}
	// Adiantum encrypts the database, and ParleyPort's list leaves it out.
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "lukechampine.com/adiantum" {
				out = append(out, kitComponent{Name: "Adiantum", Version: dep.Version, RepoURL: "https://github.com/lukechampine/adiantum"})
			}
		}
	}
	return out
}
