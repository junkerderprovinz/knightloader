// Package filecat downloads FileCat links on the user's own premium login and
// for free, without JDownloader. The site is a single page app over a JSON
// API. A download is a request to /dwnldreq, which answers a premium session
// with the link at once and a free one after a countdown and a reCAPTCHA.
//
// The flow follows the site's own script and JDownloader's FilecatNet
// plugin (GPLv3).
package filecat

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
const ResolverID = "filecat"

// Site is the domain every link is written out with, and the host a FileCat
// login is stored under.
const Site = "filecat.net"

// prio is that of a premium login in JDownloader (jd.ActiveLoginPrio), which
// this login replaces, above every debrid service.
const prio = 60

var filePath = regexp.MustCompile(`^/f/([A-Za-z0-9_-]+)(?:/[^/]*)?/?$`)

// Normalize writes a FileCat file link as https://filecat.net/f/UID, without
// the file name the site may add. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != Site && host != "www."+Site {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return pageURL(m[1]), true
}

func pageURL(uid string) string { return "https://" + Site + "/f/" + uid }

func uidOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/f/")
}

// Resolver claims FileCat file links while its backend has a login that can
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

// Resolve says what to fetch without asking FileCat. It runs while the app
// holds its lock, so the name and size come from Inspect.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("filecat: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect asks the API about every link, one after the other and without a
// login. A link that is no FileCat file and an answer that could not be read
// get no opinion.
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
		switch f, err := b.client.File(ctx, uidOf(link)); {
		case errors.Is(err, ErrGone):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		}
	}
	return out
}
