// Package fuckingfast downloads FuckingFast files without JDownloader.
// FuckingFast mirrors the FitGirl repacks, whose parts each carry their file
// name after the link's #. A file page's download button posts back the way
// htmx does, and the answer names the file's address in an HX-Redirect
// header. The pages sit behind a Cloudflare check, which the app's hoster
// window gets past, while the file itself comes without one.
//
// The page and its htmx exchange follow the FuckingFast client of Hydra
// Launcher, and the older page with the link in its script JDownloader's
// FuckingfastCo plugin (GPLv3).
package fuckingfast

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "fuckingfast"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as the other free clients of our own.
const prio = 42

// Site is FuckingFast's domain.
const Site = "fuckingfast.co"

var idPattern = regexp.MustCompile(`^[a-z0-9]{12}$`)

// fileID is the id of a FuckingFast file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != Site {
		return ""
	}
	id := strings.Trim(u.Path, "/")
	if !idPattern.MatchString(id) {
		return ""
	}
	return id
}

// fileName is the name a link carries after its #, "" for none.
func fileName(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Fragment)
}

func pageURL(id string) string { return "https://" + Site + "/" + id }

// Normalize writes a FuckingFast file link as https://fuckingfast.co/ID,
// without the name after its #. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return pageURL(id), true
}

// Resolver claims FuckingFast file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (Resolver) Match(raw string) bool { return fileID(raw) != "" }

// Resolve says what to fetch without asking FuckingFast. It runs while the
// app holds its lock, so it names the file after the link's # alone, and the
// backend reads the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	if fileID(req.URL) == "" {
		return resolver.Result{}, errors.New("fuckingfast: not a link to a file")
	}
	name := fileName(req.URL)
	if name == "" {
		name = req.URL
	}
	return resolver.Result{DirectURL: req.URL, Name: name}, nil
}

// InspectPause spaces the pages of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the page of every file link, one after the other. A link
// that is no FuckingFast file and a page that could not be read get no
// opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		id := fileID(raw)
		if id == "" {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(InspectPause):
			}
		}
		asked = true
		switch p, err := r.Client.page(ctx, r.Client.hc, id); {
		case errors.Is(err, errGone):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: nameOf(p, raw), Size: p.size}
		}
	}
	return out
}

// nameOf is the name the link's # gives the file, or else the page's.
func nameOf(p page, raw string) string {
	if n := fileName(raw); n != "" {
		return n
	}
	return p.name
}
