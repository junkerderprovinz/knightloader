package api

// The resolver registry's own facts: the order configured services are tried
// in, and yt-dlp's presets and formats. None carries a credential.

import (
	"errors"
	"net/http"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

func registerResolvers(reg *Registry, a *app.App) {
	// host is optional: absent, this is the whole registered order; given, it
	// is narrowed to the chain that applies to that host, in the order it is
	// walked.
	reg.Add(http.MethodGet, "/api/resolvers/priority",
		"which configured service is asked first, optionally narrowed to one host (?host=)",
		func(w http.ResponseWriter, r *http.Request) {
			// a.ResolverPriority rather than the registry's own AllInfo and
			// PriorityFor, which answer its frozen registration-time order;
			// dispatch walks the dynamic one. See ResolverPriority.
			writeJSON(w, a.ResolverPriority(r.URL.Query().Get("host")))
		})

	// The drag-and-drop half of the same card. An empty list is the reset: it
	// puts the ladder back to the automatic order every install starts with.
	//
	// Through PatchSettings rather than the Settings pages' shared draft, like
	// the yt-dlp preset below: this fires from a card on the Accounts page,
	// which holds no draft, while a tab's unrelated settings edits may still
	// be unsaved. A whole-document PUT would save those too.
	reg.Add(http.MethodPost, "/api/resolvers/priority",
		"save the hand-arranged order services are asked in; an empty list restores the automatic order",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Order []string `json:"order"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			// Re-read after the save rather than echoed from the request:
			// sanitize drops blanks and repeats, so a card redrawn from the
			// request would show an order the server is not using.
			rows, err := a.SaveResolverOrder(body.Order)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, rows)
		})

	// The "Variante" badge's read path (TaskList.tsx's PackageGroup header):
	// what a package's host would stage right now, saved or
	// ytdlp.DefaultHosterPreset() when nothing is saved for it, as a new link
	// would see it.
	reg.Add(http.MethodGet, "/api/ytdlp/preset",
		"a hoster's own \"Variante\" preset (?host=), or the default if none is saved",
		func(w http.ResponseWriter, r *http.Request) {
			host := strings.TrimSpace(r.URL.Query().Get("host"))
			if host == "" {
				http.Error(w, "which host is this preset for?", http.StatusBadRequest)
				return
			}
			writeJSON(w, a.HosterPresetFor(host))
		})

	// The menus a preset's format pickers offer for one host, which depend on
	// what is known of the host rather than on the preset.
	reg.Add(http.MethodGet, "/api/ytdlp/formats",
		"the video and audio formats a hoster's \"Variante\" preset offers (?host=): what the site serves, or every format when nothing is known of it",
		func(w http.ResponseWriter, r *http.Request) {
			host := strings.TrimSpace(r.URL.Query().Get("host"))
			if host == "" {
				http.Error(w, "which host are these formats for?", http.StatusBadRequest)
				return
			}
			writeJSON(w, a.HosterFormats(host))
		})

	// The browser extension's video menu asks before it offers anything, so a
	// resolution the video lacks is never on it.
	reg.Add(http.MethodGet, "/api/ytdlp/link",
		"what one yt-dlp link (?url=) offers for each row: resolutions and video tracks, audio tracks and languages, subtitles and their formats, the thumbnail and whether it has a description, from one yt-dlp probe shared with the link's staging; pinned=true asks as for a link pinned to yt-dlp, whichever backend its host belongs to",
		func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			menus, err := a.LinkQualities(r.Context(), strings.TrimSpace(q.Get("url")), q.Get("pinned") == "true", addsAsAdmin(a, r))
			switch {
			case errors.Is(err, app.ErrNotAMediaLink):
				http.Error(w, err.Error(), http.StatusBadRequest)
			case err != nil:
				http.Error(w, err.Error(), http.StatusBadGateway)
			default:
				writeJSON(w, menus)
			}
		})

	// What an audio row converts to when the source has no track in a format,
	// for the phone's picker, which reaches no /api/options.
	reg.Add(http.MethodGet, "/api/ytdlp/conversions", "the audio formats and bitrates an audio row can be converted to",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, map[string][]string{
				"audioFormats":  ytdlp.AudioFormats(),
				"audioBitrates": ytdlp.AudioBitrates(),
			})
		})

	// The badge's write path. Through PatchSettings rather than the settings
	// draft (see SetHosterPreset in app_ytdlp_variants.go): it fires from a
	// popover reachable at any moment, not from that draft's Save button.
	reg.Add(http.MethodPost, "/api/ytdlp/preset", "save one hoster's own \"Variante\" preset",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Host string `json:"host"`
				ytdlp.HosterPreset
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.Host) == "" {
				http.Error(w, "which host is this preset for?", http.StatusBadRequest)
				return
			}
			if err := a.SetHosterPreset(body.Host, body.HosterPreset); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
}
