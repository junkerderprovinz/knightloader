package api

// The task list and everything that acts on one task or on an explicit set of
// them. The operations that act on a whole selection or on a whole class of
// tasks are in routes_bulk.go.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/confirm"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/engine"
)

func registerTasks(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/tasks", "every task, oldest first; ?ids=a,b only those and the other rows of their links",
		func(w http.ResponseWriter, r *http.Request) {
			if ids := idsFromQuery(r); ids != nil {
				writeJSON(w, shownTasks(r, a.TasksOf(ids)))
				return
			}
			writeJSON(w, shownTasks(r, a.Tasks()))
		})
	reg.Add(http.MethodGet, "/api/tasks/watch", "what a background watch compares between two looks: each task's state without its progress, or only the tag when ?tag= names the list as it still is",
		serveTaskWatch(a.Tasks))
	reg.Add(http.MethodPost, "/api/tasks/start", "move collected tasks into the download queue (no ids = all collected); offline and dupes answer for the offline links and the links already in the list among them (ask, include, exclude or exclude-and-remove, none follows the setting), and remember keeps each include or exclude as its setting",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids      []string `json:"ids"`
				Offline  string   `json:"offline"`
				Dupes    string   `json:"dupes"`
				Remember bool     `json:"remember"`
			}
			if !decodeOptional(w, r, &body) { // no body starts every collected link
				return
			}
			answer := confirm.Config{OnOffline: confirm.Policy(body.Offline), OnDupes: confirm.Policy(body.Dupes)}
			for _, p := range []confirm.Policy{answer.OnOffline, answer.OnDupes} {
				if p != "" && !p.Valid() {
					http.Error(w, "offline and dupes are each one of ask, include, exclude and exclude-and-remove", http.StatusBadRequest)
					return
				}
			}
			if body.Remember {
				patch, err := rememberedAnswers(answer)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if _, err := a.PatchSettings(patch); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
			}
			// Answers with what it did, because "nothing started" has three
			// causes: a halted queue, a link filter holding the named tasks,
			// or ids matching nothing.
			//
			// ByHand, because this route is the button and the only entry that
			// releases a halt somebody set themselves. The automatic callers
			// go through StartTasks and leave the switch where it was.
			writeJSON(w, a.StartTasksByHand(body.Ids, answer))
		})
	reg.Add(http.MethodPost, "/api/tasks/package", "move tasks into a package (an empty name ungroups them)",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids     []string `json:"ids"`
				Package string   `json:"package"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			a.SetPackage(body.Ids, body.Package)
			w.WriteHeader(http.StatusNoContent)
		})
	// Separate from the move above, which may ungroup: a rename needs a name,
	// and it decides what happens to a folder files are already in.
	reg.Add(http.MethodPost, "/api/tasks/package/rename", "give the package these tasks are in a new name; a folder named after the package is renamed too, with what is already in it",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids  []string `json:"ids"`
				Name string   `json:"name"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			ids, err := a.RenamePackage(body.Ids, body.Name)
			if err != nil {
				writeTaskRefusal(w, err)
				return
			}
			bulkDone(w, ids)
		})
	// reasons is what makes retry aimable. A list of forty failures is several
	// problems at once, and restarting all of them spends a hoster allowance
	// to re-prove that twenty-one links are still dead. The values are
	// core.Reason's, the empty string included, so the unclassified failures
	// stay reachable as a group.
	reg.Add(http.MethodPost, "/api/tasks/restart", "re-run tasks from scratch, whatever their state (no ids = all errored); reasons narrows it to those causes",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids     []string      `json:"ids"`
				Reasons []core.Reason `json:"reasons"`
			}
			if !decodeOptional(w, r, &body) { // no body restarts every failed task
				return
			}
			if left := a.RestartTasksIn(body.Ids, body.Reasons); len(left) > 0 {
				names := strings.Join(left, ", ")
				writeRefusal(w, http.StatusConflict, "nzbGone",
					"cannot be downloaded again because the .nzb is gone: "+names, map[string]string{"names": names})
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodPost, "/api/tasks/recheck", "ask the hosts again whether these links are still there (no ids = the whole collector)",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeOptional(w, r, &body) { // no body rechecks the whole collector
				return
			}
			go a.RecheckTasks(body.Ids) // probing hosts can take a while
			w.WriteHeader(http.StatusAccepted)
		})
	reg.Add(http.MethodPost, "/api/tasks/priority", "lift or drop tasks in the wait queue",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids      []string `json:"ids"`
				Priority int      `json:"priority"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			a.SetPriority(body.Ids, body.Priority)
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodPost, "/api/tasks/move", `move tasks to the "top" or "bottom" of the wait queue`,
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids   []string `json:"ids"`
				Where string   `json:"where"` // "top" or "bottom"
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			a.MoveTasks(body.Ids, body.Where)
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodPost, "/api/tasks/options", "per-task overrides: name, destination folder, archive password, comment, priority, unpacking, and the backend this task is pinned to. A field left out of the body is left as it is",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
				app.TaskOptions
				// Resolver pins these tasks to one download backend, by
				// resolver id ("torbox", "ytdlp", "alldebrid#work"). An empty
				// string takes the pin off; a field left out of the body is
				// untouched, the contract every TaskOptions field follows.
				//
				// Beside the embedded struct rather than inside it because it
				// goes through app.PinResolver: the pin is an instruction to
				// the dispatcher, not a property of the file, and it
				// dispatches on the spot so a bad pin fails where the person
				// who typed it is looking.
				Resolver *string `json:"resolver"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			// Both halves are validated before either is applied, so a request
			// carrying a good rename and a backend this instance does not have
			// changes nothing. Applying in turn would leave the selection
			// half-edited behind a 400 naming one of the two problems.
			if body.Resolver != nil {
				if err := a.ResolverPinnable(*body.Resolver); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			if err := a.SetTaskOptions(body.Ids, body.TaskOptions); err != nil {
				writeTaskRefusal(w, err)
				return
			}
			if body.Resolver != nil {
				if err := a.PinResolver(body.Ids, *body.Resolver); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
		})
	// The properties panel's backend dropdown. Under /api/tasks/ so a peer's
	// rows are answered by the peer, whose backends they would go to, and a
	// POST because the peer forwarder carries a body but no query string.
	reg.Add(http.MethodPost, "/api/tasks/backends", "the backends every listed task can be pinned to, highest ranked first; it changes nothing",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			writeJSON(w, a.PinChoices(body.Ids))
		})
	reg.Add(http.MethodPost, "/api/tasks/{id}/pause", "pause one running or queued task",
		func(w http.ResponseWriter, r *http.Request) {
			a.Pause(r.PathValue("id"))
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodPost, "/api/tasks/{id}/resume", "put one paused task back in the queue",
		func(w http.ResponseWriter, r *http.Request) {
			a.Resume(r.PathValue("id"))
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodPost, "/api/tasks/{id}/conflict", "answer a download waiting on a file of its name already in its folder: keep the existing file, the new download, or both",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Keep string `json:"keep"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if err := a.ResolveConflict(r.PathValue("id"), body.Keep); err != nil {
				status := http.StatusInternalServerError
				switch {
				case errors.Is(err, app.ErrUnknownAnswer):
					status = http.StatusBadRequest
				case errors.Is(err, app.ErrNoConflict), errors.Is(err, app.ErrConflictChanged):
					status = http.StatusConflict
				}
				http.Error(w, err.Error(), status)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	reg.Add(http.MethodGet, "/api/tasks/{id}/torrent-files", "the files of one torrent task, which of them it fetches and how many bytes of each are here; empty for a magnet whose file list has not arrived",
		func(w http.ResponseWriter, r *http.Request) {
			files, err := a.TorrentFiles(r.PathValue("id"))
			if err != nil {
				writeTorrentFilesRefusal(w, err)
				return
			}
			writeJSON(w, files)
		})
	reg.Add(http.MethodPost, "/api/tasks/{id}/torrent-files", "choose which files of one torrent task are fetched, by their paths inside the torrent; a running torrent carries on with the new choice and keeps what it has",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				SelectedPaths []string `json:"selectedPaths"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			files, err := a.SelectTorrentFiles(r.PathValue("id"), body.SelectedPaths)
			if err != nil {
				writeTorrentFilesRefusal(w, err)
				return
			}
			writeJSON(w, files)
		})
	// Asked for by the detail panel alone, about the one task it shows: a map
	// on every task would go out with the whole list on every tick.
	reg.Add(http.MethodGet, "/api/tasks/{id}/pieces", "which parts of one task's file are here and where its connections are writing: the bytes of an HTTP download, the articles of a file from the own Usenet servers, or the blocks a par2 check found damaged; null where nothing can say, as for a torrent",
		func(w http.ResponseWriter, r *http.Request) {
			if pm, ok := a.Pieces(r.PathValue("id")); ok {
				writeJSON(w, pm)
				return
			}
			writeJSON(w, nil)
		})
	reg.Add(http.MethodDelete, "/api/tasks/{id}", "remove one task; ?files=1 also deletes what was downloaded",
		func(w http.ResponseWriter, r *http.Request) {
			files := r.URL.Query().Get("files") == "1"
			// Through the bulk path, which takes along the set-aside rows of a
			// yt-dlp link whose last shown row this was, and lets the link be
			// added again.
			a.RemoveTasksUndoable([]string{r.PathValue("id")}, files)
			w.WriteHeader(http.StatusNoContent)
		})
}

// writeTorrentFilesRefusal answers a refused look at or change to a torrent's
// files with the status that says whose problem it is.
func writeTorrentFilesRefusal(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, app.ErrNoTorrent):
		status = http.StatusNotFound
	case errors.Is(err, app.ErrTorrentFilesUnknown), errors.Is(err, engine.ErrTorrentFinished):
		status = http.StatusConflict
	case errors.Is(err, app.ErrNoFileSelected):
		status = http.StatusBadRequest
	}
	http.Error(w, err.Error(), status)
}

// writeTaskRefusal answers a refused rename with its code and the name it is
// about, which the rename window puts in the reader's language, and any other
// refusal with its sentence.
func writeTaskRefusal(w http.ResponseWriter, err error) {
	var r *app.RenameRefusal
	if errors.As(err, &r) {
		writeRefusal(w, http.StatusBadRequest, r.Code, r.Error(), map[string]string{"name": r.Name})
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

// rememberedAnswers is the settings patch that keeps a start's answers. Only
// the two answers the question offers can be kept, and neither deletes
// anything, so a token that may start links may keep them.
func rememberedAnswers(answer confirm.Config) (map[string]json.RawMessage, error) {
	patch := map[string]json.RawMessage{}
	for key, p := range map[string]confirm.Policy{"offlineOnStart": answer.OnOffline, "dupesOnStart": answer.OnDupes} {
		switch p {
		case "":
		case confirm.Include, confirm.Exclude:
			patch[key], _ = json.Marshal(p)
		default:
			return nil, errors.New("only include or exclude can be remembered")
		}
	}
	if len(patch) == 0 {
		return nil, errors.New("remember needs an answer to keep")
	}
	return patch, nil
}
