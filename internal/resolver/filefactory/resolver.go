// Package filefactory downloads FileFactory files itself: on the user's own
// premium login, and for free otherwise. The file page carries the name, the
// size and a request token, and the site's download API turns the token into
// the download link, after a countdown for a free download. Signing in goes
// through the site's auth route, and the account is read from the Convex
// backend the site runs on.
//
// The link forms, the sign-in and the account fields follow JDownloader's
// FileFactory plugin (GPLv3). The page, the download API and its countdown
// follow what the site itself answers.
package filefactory

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	// ResolverID is the routing id of the premium resolver and its backend,
	// FreeResolverID that of the free ones.
	ResolverID     = "filefactory"
	FreeResolverID = "filefactory-free"
)

// Site is the domain a FileFactory login is stored under.
const Site = "filefactory.com"

const (
	// prio ranks a premium login above every debrid service.
	prio = 60
	// freePrio puts the free client below every debrid service (43 and up).
	freePrio = 42
)

// filePath is a file page. The trafficshare links of the old site are not
// taken.
var filePath = regexp.MustCompile(`^/(?:file|image|preview|stream)/([A-Za-z0-9]+)(?:/.*)?$`)

// Normalize writes a FileFactory file link as
// https://www.filefactory.com/file/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Site {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return "https://www." + Site + "/file/" + strings.ToLower(m[1]), true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://www."+Site+"/file/")
}

// Resolver claims FileFactory file links while its backend has a premium
// login, and answers what is behind any of them.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.LoginHoster = Resolver{}
	_ resolver.Inspector   = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (r Resolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok && r.Backend.Ready()
}

// LoginHost is the host whose login the resolver downloads on. The
// dispatcher ranks it at that login's row.
func (Resolver) LoginHost() string { return Site }

// Resolve says what to fetch without asking FileFactory. It runs while the
// app holds its lock, so the name and size come from Inspect, and the backend
// reads the file page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("filefactory: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect reads the file page of each link, one after the other and without
// a login, for its name, size and whether it is still there. A link that is
// no FileFactory file and a page that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	return inspect(ctx, r.Backend.client, r.Backend.inspectPause, urls)
}

func inspect(ctx context.Context, c *Client, pause time.Duration, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		link, ok := Normalize(raw)
		if !ok {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(pause):
			}
		}
		asked = true
		switch p, err := c.Page(ctx, fileIDOf(link), ""); {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: p.Name, Size: p.Size}
		}
	}
	return out
}

// FreeResolver claims every FileFactory file link for a free download.
type FreeResolver struct{}

var _ resolver.Resolver = FreeResolver{}

func (FreeResolver) Info() resolver.Info { return resolver.Info{ID: FreeResolverID, Prio: freePrio} }

func (FreeResolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking FileFactory, over the one
// connection a free download gets.
func (FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("filefactory: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
