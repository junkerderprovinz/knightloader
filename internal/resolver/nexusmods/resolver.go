// Package nexusmods downloads Nexus Mods files itself, with the API key of a
// stored Nexus Mods login, so they need no JDownloader. The API hands out
// download links to premium members only. A free member's download starts
// from the website, so without a key the links stay with a debrid service
// or JDownloader. A mod link opens into the mod's current files.
//
// The calls follow Nexus Mods' public API documentation at
// https://app.swaggerhub.com/apis-docs/NexusMods/nexus-mods_public_api_params_in_form_data/1.0,
// the answers' field names its client library node-nexus-api and the
// NexusmodsCom plugin of JDownloader (GPLv3).
package nexusmods

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "nexusmods"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as the other clients of our own. It
// claims links only with a key, and then ranks at the login's row, see
// Resolver.LoginHost.
const prio = 42

// Site is the host the login is stored under.
const Site = "nexusmods.com"

var (
	gamePattern = regexp.MustCompile(`^[a-z0-9]+$`)
	idPattern   = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// link is one parsed Nexus Mods link: a mod of a game, and one of its files
// where file is not 0.
type link struct {
	game      string
	mod, file int64
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != Site {
		return link{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || parts[1] != "mods" || !gamePattern.MatchString(parts[0]) || !idPattern.MatchString(parts[2]) {
		return link{}, false
	}
	l := link{game: parts[0]}
	l.mod, _ = strconv.ParseInt(parts[2], 10, 64)
	if fid := u.Query().Get("file_id"); fid != "" {
		if !idPattern.MatchString(fid) {
			return link{}, false
		}
		l.file, _ = strconv.ParseInt(fid, 10, 64)
	}
	return l, true
}

func (l link) String() string {
	s := "https://www." + Site + "/" + l.game + "/mods/" + strconv.FormatInt(l.mod, 10)
	if l.file != 0 {
		s += "?tab=files&file_id=" + strconv.FormatInt(l.file, 10)
	}
	return s
}

// Resolver claims Nexus Mods links while a key is stored and answers what is
// behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
	_ resolver.LoginHoster  = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

// LoginHost is the host of the stored Nexus Mods login while there is a key
// to send, "" without one. Key reads only the stored logins, so the app may
// ask while holding its lock.
func (r Resolver) LoginHost() string {
	if r.Client.key() == "" {
		return ""
	}
	return Site
}

// Match claims a mod or file link only while a key is stored, since the API
// answers nothing without one.
func (r Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok && r.Client.key() != ""
}

// Resolve says what to fetch without asking Nexus Mods. It runs while the
// app holds its lock, so the name and size come from Inspect, and the
// backend asks for the link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, ok := parse(req.URL)
	if !ok || l.file == 0 {
		return resolver.Result{}, errors.New("nexusmods: a mod link opens into its files when it is added, and cannot be downloaded as one")
	}
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect asks for the name and size of every file link, one request each,
// as the API has no call for several files. A mod link gets no opinion,
// since List is what opens one, and so does a file that could not be asked.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok || l.file == 0 {
			continue
		}
		switch f, err := r.Client.file(ctx, l); {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.FileName, Size: f.size()}
		}
	}
	return out
}

// List opens a mod link into one row per current file, under the mod's
// name. Old and archived versions are left out, as the mod page folds them
// away. A file link yields nothing.
func (r Resolver) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file != 0 {
		return nil, nil
	}
	name, files, err := r.Client.mod(ctx, l)
	if err != nil {
		return nil, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = l.game + " " + strconv.FormatInt(l.mod, 10)
	}
	var out []resolver.Listing
	for _, f := range files {
		if !f.current() {
			continue
		}
		fl := l
		fl.file = f.ID
		out = append(out, resolver.Listing{URL: fl.String(), Name: f.FileName, Size: f.size(), Folder: name})
	}
	return out, nil
}
