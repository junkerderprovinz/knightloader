// Package moddb downloads the files of ModDB, the mod site, itself, so they
// need no JDownloader. A file's page names the file and links the page that
// starts its download, whose mirror link redirects to the file. ModDB sits
// behind Cloudflare's browser check, so the app reads its pages through the
// hosters' browser window once a plain request meets the check. A debrid
// service that carries ModDB stays ahead of it.
package moddb

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "moddb"

// Host is ModDB's domain, which the app's browser window may show.
const Host = "moddb.com"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

var (
	// A file's page is downloads/ and its name, below a game, mod or addon
	// or on its own.
	pagePattern = regexp.MustCompile(`^/(?:[a-z0-9-]+/[a-z0-9-]+/)*downloads/([a-z0-9-]+)/?$`)
	// The page that starts a download, or lists its mirrors with /all.
	startPattern = regexp.MustCompile(`^/downloads/start/([0-9]+)(?:/all)?/?$`)
)

// notFiles are the pages under downloads/ that are not a file.
var notFiles = map[string]bool{"add": true, "feed": true, "page": true, "start": true, "mirror": true}

// link is one parsed file link: the path of its page, or the id of its
// start page.
type link struct {
	page, start string
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Host {
		return link{}, false
	}
	p := strings.ToLower(u.Path)
	if m := startPattern.FindStringSubmatch(p); m != nil {
		return link{start: m[1]}, true
	}
	if m := pagePattern.FindStringSubmatch(p); m != nil && !notFiles[m[1]] {
		return link{page: strings.TrimSuffix(p, "/")}, true
	}
	return link{}, false
}

func (l link) String() string {
	if l.start != "" {
		return "https://www.moddb.com/downloads/start/" + l.start
	}
	return "https://www.moddb.com" + l.page
}

// Resolver claims ModDB file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Host} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking ModDB. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// follows the mirror link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, _ := parse(req.URL)
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect reads each file's page, or the start page of a start link, which
// names the file but not its size.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		var f file
		var err error
		if l.page != "" {
			f, err = r.Client.page(ctx, l.page)
		} else {
			f, err = r.Client.startPage(ctx, l.start)
		}
		switch {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.name, Size: f.size}
		}
	}
	return out
}
