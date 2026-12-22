// Package upstore downloads Upstore links itself: on the user's own premium
// login, and for free with the hCaptcha and the countdown the site puts in
// front of a free download. The link collector gets the name, size and state of
// a file from its page.
//
// Upstore has no API. The calls follow its pages as a browser goes through
// them, and the login, the account page and the premium download follow
// JDownloader's UpstoRe plugin (GPLv3).
package upstore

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
const ResolverID = "upstore"

// Site is the domain every link is written out with, and the host an Upstore
// login is stored under.
const Site = "upstore.net"

// prio ranks a premium login above every debrid service.
const prio = 60

var idPattern = regexp.MustCompile(`^[A-Za-z0-9]{2,}$`)

// sitePages are the first path segments of Upstore's own pages, which look
// like file ids.
var sitePages = map[string]bool{
	"faq": true, "privacy": true, "terms": true, "d": true, "aff": true, "login": true, "account": true,
	"dmca": true, "imprint": true, "message": true, "panel": true, "premium": true, "contacts": true,
	"stat": true, "main": true, "captcha": true, "load": true,
}

// fileIDOf is the id of an Upstore file link, "" for anything else.
func fileIDOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case Site, "upsto.re":
	default:
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) > 2 || !idPattern.MatchString(parts[0]) || sitePages[strings.ToLower(parts[0])] {
		return ""
	}
	return parts[0]
}

// Normalize writes an Upstore file link of either domain as
// https://upstore.net/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileIDOf(raw)
	if id == "" {
		return "", false
	}
	return "https://" + Site + "/" + id, true
}

// Resolver claims Upstore file links while its backend has a login that can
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
	return fileIDOf(raw) != "" && r.Backend.Ready()
}

// LoginHost is the host whose login the resolver downloads on. The
// dispatcher ranks it at that login's row.
func (Resolver) LoginHost() string { return Site }

// Resolve says what to fetch without asking Upstore. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// reads the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("upstore: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect reads the name, size and state of every link from its page, one
// after the other, with or without a login. A link that is no Upstore file
// and a page that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	b := r.Backend
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		id := fileIDOf(raw)
		if id == "" {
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
		f, err := b.client.File(ctx, id)
		switch {
		case errors.Is(err, ErrGone):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil && f.Name != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		}
	}
	return out
}
