// Package webshare downloads Webshare.cz links through Webshare's own API: on
// the user's VIP login, which KnightLoader signs in with itself, and for free
// otherwise, where the API hands out a slower link without a captcha. The same
// API names the files in the link collector without a login.
//
// The calls and their codes follow what the API answered when asked, and
// JDownloader's WebShareCz plugin (GPLv3) where nothing could be asked
// without an account (see client.go).
package webshare

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	// ResolverID is the routing id of the VIP client and its backend, and
	// FreeResolverID that of the free one.
	ResolverID     = "webshare"
	FreeResolverID = "webshare-free"
)

// Site is the domain every link is written out with, and the host a
// Webshare login is stored under.
const Site = "webshare.cz"

// prio ranks a premium login above every debrid service.
const prio = 60

// freePrio puts the free client below every debrid service (43 and up).
const freePrio = 42

var (
	// filePart is a file's place in the path or, on the site's own links,
	// in the fragment: /file/ID with the name after it.
	filePart = regexp.MustCompile(`^/file/([A-Za-z0-9]+)(?:/[^/]*)?/?$`)
	// shortPath is the short link the site hands out, ten characters.
	shortPath = regexp.MustCompile(`^/([A-Za-z0-9]{10})/?$`)
)

// Normalize writes a Webshare file link as https://webshare.cz/#/file/ID. It
// reports false for anything else.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	if host := strings.ToLower(u.Hostname()); host != Site && !strings.HasSuffix(host, "."+Site) {
		return "", false
	}
	var id string
	if m := filePart.FindStringSubmatch(u.Path); m != nil {
		id = m[1]
	} else if m := filePart.FindStringSubmatch(strings.TrimPrefix(u.Fragment, "!")); m != nil {
		id = m[1]
	} else if m := shortPath.FindStringSubmatch(u.Path); m != nil && u.Fragment == "" {
		id = m[1]
	} else {
		return "", false
	}
	return "https://" + Site + "/#/file/" + id, true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/#/file/")
}

// Resolver claims Webshare file links while its backend has a VIP login, and
// answers what is behind any of them.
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

// Resolve says what to fetch without asking Webshare. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks the API when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("webshare: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect asks for each file in turn, as the API takes one at a time, with
// or without a login. A file locked with a password is there but goes
// unnamed, and an answer that could not be read gets no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	b := r.Backend
	out := make([]resolver.LinkInfo, len(urls))
	asked := map[string]resolver.LinkInfo{}
	var order []string
	for _, raw := range urls {
		if link, ok := Normalize(raw); ok && !slices.Contains(order, fileIDOf(link)) {
			order = append(order, fileIDOf(link))
		}
	}
	for i, id := range order {
		if i > 0 {
			select {
			case <-ctx.Done():
				return fill(out, urls, asked)
			case <-time.After(b.inspectPause):
			}
		}
		f, err := b.client.FileInfo(ctx, id)
		switch {
		case hoster.IsGone(err):
			asked[id] = resolver.LinkInfo{Availability: core.AvailOffline}
		case errors.Is(err, ErrPassword):
			asked[id] = resolver.LinkInfo{Availability: core.AvailOnline}
		case err == nil:
			asked[id] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		}
	}
	return fill(out, urls, asked)
}

func fill(out []resolver.LinkInfo, urls []string, asked map[string]resolver.LinkInfo) []resolver.LinkInfo {
	for i, raw := range urls {
		if link, ok := Normalize(raw); ok {
			out[i] = asked[fileIDOf(link)]
		}
	}
	return out
}

// FreeResolver claims every Webshare file link for a free download.
type FreeResolver struct{}

var _ resolver.Resolver = FreeResolver{}

func (FreeResolver) Info() resolver.Info { return resolver.Info{ID: FreeResolverID, Prio: freePrio} }

func (FreeResolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking Webshare, over the one
// connection a free download gets.
func (FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("webshare: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
