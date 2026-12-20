package api

// Operations on a whole selection. A route that takes one id turns a
// hundred-row selection into a hundred requests, store writes and broadcasts,
// which is slow enough to look broken and can fail halfway.

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// bulkResult is the answer for every route here: what was actually touched, so
// the interface can report "12 removed" without re-fetching the list to work
// out which twelve. Only the delete route sets Undo and UndoMs, and only when
// the removal left the files where they were.
type bulkResult struct {
	Ids   []string `json:"ids"`
	Count int      `json:"count"`
	// Undo is the token that puts this removal back, empty when there is nothing
	// to put back (see app.RemoveTasksUndoable for why erasing the files earns no
	// token).
	Undo string `json:"undo,omitempty"`
	// UndoMs is how long that token stays good, in milliseconds. Sent rather
	// than hardcoded in the browser so the button is up for exactly as long as
	// the server still holds the rows.
	UndoMs int64 `json:"undoMs,omitempty"`
	// Digest is set by a cleanup preview only: what the removal sends back
	// to be sure it takes what was shown.
	Digest string `json:"digest,omitempty"`
}

// removalDone answers a removal with what it took and the undo, if it has one.
func removalDone(w http.ResponseWriter, removed []string, undo string) {
	if removed == nil {
		removed = []string{}
	}
	out := bulkResult{Ids: removed, Count: len(removed), Undo: undo}
	if undo != "" {
		out.UndoMs = app.UndoWindow.Milliseconds()
	}
	writeJSON(w, out)
}

func bulkDone(w http.ResponseWriter, ids []string) {
	if ids == nil {
		ids = []string{}
	}
	writeJSON(w, bulkResult{Ids: ids, Count: len(ids)})
}

// categoryKey is the key of the category raw names by its name or its key, and
// "" for an empty raw. A name no category has is refused, because filing links
// under it would look like it worked and change nothing.
//
// The key is matched first: the web menu sends keys, and one category's key
// can be another's name.
func categoryKey(s settings.Settings, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	for _, c := range s.Categories {
		if c.ID == raw {
			return c.ID, nil
		}
	}
	c, ok := s.CategoryByName(raw)
	if !ok {
		return "", fmt.Errorf("there is no category %q", raw)
	}
	return c.ID, nil
}

func registerBulk(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/tasks/enabled", "enable or disable a selection of links",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids     []string `json:"ids"`
				Enabled bool     `json:"enabled"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.SetEnabled(body.Ids, body.Enabled))
		})
	// Kept for clients written against it: a held link is a disabled one.
	reg.Add(http.MethodPost, "/api/tasks/hold", "the older name of /api/tasks/enabled: hold true disables a selection of links, false enables it",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids  []string `json:"ids"`
				Hold bool     `json:"hold"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.SetEnabled(body.Ids, !body.Hold))
		})
	reg.Add(http.MethodPost, "/api/tasks/pause", "pause the running and waiting links of a selection; the others are left as they are",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.PauseTasks(body.Ids))
		})
	reg.Add(http.MethodPost, "/api/tasks/resume", "put the paused links of a selection back in the wait queue",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.ResumeTasks(body.Ids))
		})
	reg.Add(http.MethodPost, "/api/tasks/seeding/stop", "stop the finished torrents of a selection from seeding, also across a restart",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.StopSeeding(body.Ids))
		})
	reg.Add(http.MethodPost, "/api/tasks/seeding/start", "seed the finished torrents of a selection that stopped seeding, to the seeding targets counted from now",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.StartSeeding(body.Ids))
		})
	reg.Add(http.MethodPost, "/api/tasks/force", "mark a selection to run ahead of the limits",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids    []string `json:"ids"`
				Forced bool     `json:"forced"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			bulkDone(w, a.SetForced(body.Ids, body.Forced))
		})
	reg.Add(http.MethodPost, "/api/tasks/category", "file a selection under a category, by its name or key, or under none for an empty one",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids      []string `json:"ids"`
				Category string   `json:"category"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			key, err := categoryKey(a.Settings.Get(), body.Category)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			bulkDone(w, a.SetCategory(body.Ids, key))
		})
	// Deleting the rows and deleting the files are two fields, so the
	// destructive one is never implied by the other. The interface confirms it
	// with the file count and the byte total before it is sent.
	reg.Add(http.MethodPost, "/api/tasks/delete", "remove a selection from the list; files:true also erases what was downloaded. The answer carries an undo token while the rows can still be put back",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids   []string `json:"ids"`
				Files bool     `json:"files"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			// Not bulkDone: removing rows asks nothing first when no files are
			// involved, and the selection can include rows a filter is hiding,
			// so the answer has to carry enough to offer the undo.
			removed, undo := a.RemoveTasksUndoable(body.Ids, body.Files)
			removalDone(w, removed, undo)
		})
	// Only the server sees which files are still there and which of them a
	// removal takes, so the interface asks before it removes anything.
	reg.Add(http.MethodPost, "/api/tasks/disk-weight", "how many files and bytes on disk removing a selection with its files would delete, what was unpacked included",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Ids []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) || !requireIDs(w, body.Ids) {
				return
			}
			files, bytes := a.DiskWeight(body.Ids)
			writeJSON(w, map[string]any{"files": files, "bytes": bytes})
		})
	reg.Add(http.MethodPost, "/api/tasks/undo-delete", "put back the rows one removal took, while its token is still good",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Token string `json:"token"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			// An expired or unknown token answers with an empty list and 200.
			// The window closing is the ordinary end of a token's life, and a
			// 404 would be reported as a broken button.
			bulkDone(w, a.UndoRemove(body.Token))
		})
	reg.Add(http.MethodGet, "/api/cleanup/{class}", "which tasks a cleanup class would take, without taking them, with the digest the removal has to send back",
		func(w http.ResponseWriter, r *http.Request) {
			ids, err := a.CleanupPreview(app.CleanupClass(r.PathValue("class")))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if ids == nil {
				ids = []string{}
			}
			writeJSON(w, bulkResult{Ids: ids, Count: len(ids), Digest: app.CleanupDigest(ids)})
		})
	reg.Add(http.MethodPost, "/api/cleanup/{class}", "remove every task in a cleanup class, as long as it still selects what the preview with this digest showed; files:true also erases what was downloaded",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Digest string `json:"digest"`
				Files  bool   `json:"files"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			ids, undo, err := a.Cleanup(app.CleanupClass(r.PathValue("class")), body.Files, body.Digest)
			if errors.Is(err, app.ErrCleanupChanged) {
				writeRefusal(w, http.StatusConflict, "cleanupChanged", err.Error(), nil)
				return
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			removalDone(w, ids, undo)
		})
}
