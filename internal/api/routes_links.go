package api

// Links coming in, the holding area the filter puts them in, and the trace of
// the ones that never became a task at all.

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/linkscan"
	"github.com/junkerderprovinz/knightloader/internal/resolver/hostheaders"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

func registerLinks(reg *Registry, a *app.App) {
	reg.Add(http.MethodPost, "/api/links",
		"stage links in the collector; optional per-batch destination, category, priority, unpacking switch, comment, the two passwords, whether they overwrite a matching Packagizer rule, which entrance they arrived by, the page they came from, and for a single link the browser's Cookie, Referer and User-Agent, kept in memory for that download only, and whether that link is a file the browser was downloading, with its name; for yt-dlp links a format (video, audio or a resolution) or a choice of rows and qualities that stands in for the host's preset; start to confirm and start the batch whatever auto-confirm says; returns the tasks created, or with report {tasks, listed, opening}, listed being the rows already in the list that links were folded into and opening the Filecrypt and Keeplinks pages opened in the background, whose links arrive later",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Links   string `json:"links"` // newline-separated
				Package string `json:"package"`
				// Origin is the entrance the links came through, such as a
				// Click'n'Load bridge on the user's desktop. Absent means the
				// paste box.
				Origin string `json:"origin"`
				// Passwords ride along with a Click'n'Load submission, the one
				// moment an archive password is known without asking for it.
				Passwords []string `json:"passwords"`

				// The add-links form's optional per-batch options, decoded into
				// app.LinkBatchOptions.
				Dir              string `json:"dir"`
				Password         string `json:"password"`
				DownloadPassword string `json:"downloadPassword"`
				Comment          string `json:"comment"`
				Category         string `json:"category"`
				Priority         *int   `json:"priority"`
				AutoExtract      *bool  `json:"autoExtract"`
				// Overrule makes Priority, AutoExtract and Comment win over a
				// matching Packagizer rule (see app.LinkBatchOptions.Overrule).
				Overrule bool `json:"overrule"`

				// Source is the page the links were found on.
				Source string `json:"source"`
				// Headers are a browser's Cookie, Referer and User-Agent for
				// a single link it hands over (see app.BrowserHeaders).
				Headers map[string]string `json:"headers"`
				// File says the single link is a file the browser was
				// downloading, and Name is what the browser called it (see
				// app.LinkBatchOptions.File).
				File bool   `json:"file"`
				Name string `json:"name"`
				// Format is how a yt-dlp link's rows are staged in place of
				// the host's preset: "video", "audio" or a resolution such
				// as "1080p" (see ytdlp.FormatChoice), and Choice the rows
				// and qualities in full (see ytdlp.LinkChoice).
				Format string            `json:"format"`
				Choice *ytdlp.LinkChoice `json:"choice"`
				// Start is a download asked for, not a list entry (see
				// app.LinkBatchOptions.Start).
				Start bool `json:"start"`
				// Resolver pins the links to one backend, as POST
				// /api/tasks/options does (see app.LinkBatchOptions.Resolver).
				Resolver string `json:"resolver"`
				// Report answers with the rows a link was folded into and
				// the protector pages being opened as well, so a client can
				// say the link is already there or on its way rather than
				// that nothing was added.
				Report bool `json:"report"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Source != "" && hostheaders.OriginOf(body.Source) == "" {
				http.Error(w, "the source must be an http or https address", http.StatusBadRequest)
				return
			}
			origin := app.OriginPaste
			if body.Origin != "" {
				known, ok := app.KnownOrigin(body.Origin)
				if !ok {
					// Refused rather than filed as pasted, because a wrong
					// entrance would be believed.
					http.Error(w, "unknown origin "+strconv.Quote(body.Origin), http.StatusBadRequest)
					return
				}
				origin = known
			}
			category, err := categoryKey(a.Settings.Get(), body.Category)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			urls := extractLinks(a.Settings.Get().PreParserEnabled, body.Links)
			var handedOver hostheaders.Set
			if len(body.Headers) > 0 {
				// One link, so the headers cannot reach a host they were not
				// meant for.
				if len(urls) != 1 || len(body.Passwords) > 0 {
					http.Error(w, "headers come with exactly one link and no passwords", http.StatusBadRequest)
					return
				}
				set, err := app.BrowserHeaders(urls[0], body.Headers)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				handedOver = set
			}
			if (body.File || body.Name != "") && (len(urls) != 1 || len(body.Passwords) > 0) {
				http.Error(w, "a file comes as exactly one link and no passwords", http.StatusBadRequest)
				return
			}
			var batch app.LinkBatch
			if len(body.Passwords) > 0 {
				// Click'n'Load offers several candidate passwords rather than the
				// form's one, so it keeps its own path.
				batch.Created = a.AddLinksWithPasswords(urls, body.Package, body.Passwords, origin)
			} else {
				var err error
				batch, err = a.AddLinkBatch(urls, body.Package, origin, app.LinkBatchOptions{
					Dir:              body.Dir,
					Password:         body.Password,
					DownloadPassword: body.DownloadPassword,
					Comment:          body.Comment,
					Category:         category,
					Priority:         body.Priority,
					AutoExtract:      body.AutoExtract,
					Overrule:         body.Overrule,
					Source:           body.Source,
					Headers:          handedOver,
					File:             body.File,
					FileName:         strings.TrimSpace(body.Name),
					Format:           body.Format,
					Choice:           body.Choice,
					Start:            body.Start,
					ByAdmin:          addsAsAdmin(a, r),
					Resolver:         body.Resolver,
				})
				if err != nil {
					// Usually a destination folder that was just typed and is
					// wrong.
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			// An empty result is [] for clients, never null.
			created := shownTasks(r, append([]*core.Task{}, batch.Created...))
			if !body.Report {
				writeJSON(w, created)
				return
			}
			writeJSON(w, map[string]any{
				"tasks":   created,
				"listed":  shownTasks(r, append([]*core.Task{}, batch.Listed...)),
				"opening": append([]string{}, batch.Opening...),
			})
		})

	// The two lists a phone picks from when it adds or edits links. They are
	// what /api/settings would tell it about folders and categories, and
	// nothing more of it, since the settings stay closed to the group.
	reg.Add(http.MethodGet, "/api/download-folders",
		"the folders a download may be put in by somebody who is not the owner: the download folder and each category's, as set up",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string][]string{"folders": a.DownloadFolders()})
		})
	reg.Add(http.MethodGet, "/api/categories", "the categories a link can be filed under, each by its id and its name and nothing else",
		func(w http.ResponseWriter, r *http.Request) {
			type named struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			out := []named{}
			for _, c := range a.Settings.Get().Categories {
				out = append(out, named{ID: c.ID, Name: c.Name})
			}
			writeJSON(w, map[string][]named{"categories": out})
		})

	// A browser sees held links on the task stream; this is for other clients.
	reg.Add(http.MethodGet, "/api/collector/filtered", "links the link filter rejected, with the rule and the reason",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, shownTasks(r, append([]*core.Task{}, a.FilteredLinks()...)))
		})

	// One request for the whole set, so the restored links enter the queue
	// together and in order.
	reg.Add(http.MethodPost, "/api/collector/filtered/restore",
		"put links the filter rejected back in the collector, with the filter waived for those links (no ids = all of them)",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				IDs []string `json:"ids"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			writeJSON(w, shownTasks(r, append([]*core.Task{}, a.RestoreFiltered(body.IDs)...)))
		})

	// The interface sends the ids in the query because not every proxy passes
	// on a DELETE body. A client that sends them as the restore route takes
	// them is still heard, since "no ids" empties the whole holding area.
	// Nothing on disk is touched; a held link never downloaded.
	reg.Add(http.MethodDelete, "/api/collector/filtered",
		"delete links the filter rejected (?ids=a,b or a JSON body with ids; no ids for all of them)",
		func(w http.ResponseWriter, r *http.Request) {
			ids := idsFromQuery(r)
			if ids == nil {
				var body struct {
					IDs []string `json:"ids"`
				}
				if err := decodeBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
					http.Error(w, "bad json", http.StatusBadRequest)
					return
				}
				ids = body.IDs
			}
			removed := a.ClearFiltered(ids)
			writeJSON(w, map[string]any{"removed": len(removed), "ids": removed})
		})

	// Links that never became tasks, so a folded duplicate does not look like a
	// bug in the paste box.
	reg.Add(http.MethodGet, "/api/collector/skipped", "links that were folded into one already in the list, and why",
		func(w http.ResponseWriter, r *http.Request) {
			skipped := a.SkippedLinks()
			if skipped == nil {
				skipped = []app.SkippedLink{}
			}
			if !seesCredentials(r) {
				for i, s := range skipped {
					skipped[i] = s.WithoutCredentials()
				}
			}
			writeJSON(w, skipped)
		})
	reg.Add(http.MethodDelete, "/api/collector/skipped", "empty that trace",
		func(w http.ResponseWriter, r *http.Request) {
			a.ClearSkipped()
			w.WriteHeader(http.StatusNoContent)
		})
}

// extractLinks turns the paste box's raw text into the URLs to stage. With the
// pre-parser enabled, linkscan finds links anywhere in the text; without it
// every line is one link, verbatim, as an escape hatch when linkscan misreads a
// paste.
func extractLinks(enabled bool, blob string) []string {
	if !enabled {
		return strings.FieldsFunc(blob, func(r rune) bool { return r == '\n' || r == '\r' })
	}
	return linkscan.Extract(blob)
}

// idsFromQuery reads a comma-separated ?ids= list; empty or absent means all.
// Blanks from a trailing comma are dropped.
func idsFromQuery(r *http.Request) []string {
	raw := r.URL.Query().Get("ids")
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := make([]string, 0, 4)
	for _, id := range strings.Split(raw, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}
