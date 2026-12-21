// Package gigapeta downloads GigaPeta links itself, on the user's own premium
// login and for free. GigaPeta has no API, so the client reads the site's
// pages: the file page for the name, the size and the state of a file, the
// sign-in form on the home page, and the file page's form with its image
// captcha for a free download.
//
// The flow follows JDownloader's GigaPetaCom plugin (GPLv3).
package gigapeta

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

// ResolverID is the routing id of the premium resolver and its backend.
const ResolverID = "gigapeta"

// Site is the domain every link is written out with, and the host a GigaPeta
// login is stored under.
const Site = "gigapeta.com"

// prio ranks a premium login above every debrid service.
const prio = 60

// conns is the six connections JDownloader's plugin opens on a premium
// download.
const conns = 6

var filePath = regexp.MustCompile(`^/dl/(\w+)/?$`)

// Normalize writes a GigaPeta file link as https://gigapeta.com/dl/ID. It
// reports false for anything else.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != Site && !strings.HasSuffix(host, "."+Site) {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return "https://" + Site + "/dl/" + m[1], true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/dl/")
}

// Resolver claims GigaPeta file links while its backend has a login that can
// download them, and answers what is behind any of them.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.LoginHoster = Resolver{}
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

// Resolve says what to fetch without asking GigaPeta. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// reads the file page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("gigapeta: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: conns}, nil
}

// Inspect reads the file page of every link, one after the other and
// without a login. A link that is no GigaPeta file and a page that could not
// be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	b := r.Backend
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
			case <-time.After(b.inspectPause):
			}
		}
		asked = true
		switch f, err := b.client.File(ctx, fileIDOf(link)); {
		case errors.Is(err, ErrGone):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		}
	}
	return out
}
