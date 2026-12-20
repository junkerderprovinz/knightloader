// Package buzzheavier downloads BuzzHeavier files without JDownloader. A file
// page holds an htmx link whose answer names the file's address in an
// HX-Redirect header. The pages sit behind a Cloudflare check, which the app's
// hoster window gets past, while the download servers need none.
//
// The page and its htmx exchange follow the BuzzHeavier crawler of
// cyberdrop-dl (GPLv3).
package buzzheavier

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "buzzheavier"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as the other free clients of our own.
const prio = 42

// Site is the domain every link is written out with. bzzhr.co and bzzhr.to
// are its other names (see hostalias).
const Site = "buzzheavier.com"

var idPattern = regexp.MustCompile(`^[a-z0-9]{10,16}$`)

// fileID is the id of a BuzzHeavier file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if hostalias.Canonical(u.Hostname()) != Site {
		return ""
	}
	id := strings.Trim(u.Path, "/")
	if !idPattern.MatchString(id) {
		return ""
	}
	return id
}

func pageURL(id string) string { return "https://" + Site + "/" + id }

// Normalize writes a BuzzHeavier file link of any of its domains as
// https://buzzheavier.com/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return pageURL(id), true
}

// Resolver claims BuzzHeavier file links and answers what is behind them.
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

// Resolve says what to fetch without asking BuzzHeavier. It runs while the
// app holds its lock, so the name comes from Inspect, and the backend reads
// the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("buzzheavier: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// InspectPause spaces the pages of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the page of every file link, one after the other. A link
// that is no BuzzHeavier file and a page that could not be read get no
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
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: p.name}
		}
	}
	return out
}
