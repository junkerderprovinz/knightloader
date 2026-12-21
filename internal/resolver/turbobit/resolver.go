// Package turbobit downloads the links of Turbobit and Hitfile, one company's
// two sites on one web app: on the user's premium login and, without one, for
// free with the site's captcha and countdown. It names the files in the link
// collector through the sites' public link checker.
//
// The calls and their answers are the ones the sites' own web app makes, as
// its scripts at turbobit.net and hitfile.net send and read them.
package turbobit

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// Host is one of the two sites. Each keeps its own accounts and files.
type Host struct {
	// ID is the routing id of the site's resolver and backend.
	ID string
	// Name is how the site writes itself.
	Name string
	// Site is the domain every link is written out with, and the host a
	// login is stored under.
	Site string
	// API is where the site's web app asks.
	API string
	// ext follows the id in the site's own file links.
	ext string
}

var (
	Turbobit = Host{ID: "turbobit", Name: "Turbobit", Site: "turbobit.net", API: "https://app.turbobit.net/api", ext: ".html"}
	Hitfile  = Host{ID: "hitfile", Name: "Hitfile", Site: "hitfile.net", API: "https://app.hitfile.net/api"}

	// Hosts is both sites.
	Hosts = []Host{Turbobit, Hitfile}
)

// prio ranks a premium login above every debrid service.
const prio = 60

// filePath is a file page, with or without the file's name after the id, or
// one of the pages of a free download.
var filePath = regexp.MustCompile(`^/(download/(?:free|started)/)?([A-Za-z0-9]+)(?:\.html|/[^/]+)?/?$`)

// sitePages are the site's own pages whose path reads like a file id.
var sitePages = []string{"api", "confirm", "contacts", "download", "example", "faq", "helpdesk", "index",
	"linkchecker", "login", "maintenance", "payments", "premium", "reg", "rules", "turbo", "upload", "user", "ybrowser"}

// Normalize writes a file link of any of the host's domains as the site
// writes it, https://turbobit.net/ID.html or https://hitfile.net/ID. It
// reports false for anything else, a folder link included.
func (h Host) Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != h.Site {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil || m[1] == "" && slices.Contains(sitePages, strings.ToLower(m[2])) {
		return "", false
	}
	return h.link(m[2]), true
}

func (h Host) link(id string) string { return "https://" + h.Site + "/" + id + h.ext }

func (h Host) fileIDOf(link string) string {
	return strings.TrimSuffix(strings.TrimPrefix(link, "https://"+h.Site+"/"), h.ext)
}

// Resolver claims the host's file links while its backend has a login that
// can download them, and answers what is behind any of them.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.LoginHoster = Resolver{}
)

func (r Resolver) Info() resolver.Info { return resolver.Info{ID: r.Backend.host.ID, Prio: prio} }

func (r Resolver) Domains() []string { return []string{r.Backend.host.Site} }

func (r Resolver) Match(raw string) bool {
	_, ok := r.Backend.host.Normalize(raw)
	return ok && r.Backend.Ready()
}

// LoginHost is the host whose login the resolver downloads on. The
// dispatcher ranks it at that login's row.
func (r Resolver) LoginHost() string { return r.Backend.host.Site }

// Resolve says what to fetch without asking the site. It runs while the app
// holds its lock, so the name comes from Inspect, and the backend asks the
// site when the download starts. The sites set no limit on the connections
// of a premium download, so the user's setting decides.
func (r Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := r.Backend.host.Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New(r.Backend.host.ID + ": not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect asks the link checker for the name and state of the links, many at
// once, which needs no login. The checker names no size: that comes when the
// download starts. A link that is none of the host's files and an answer that
// could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	b := r.Backend
	out := make([]resolver.LinkInfo, len(urls))
	ids := make([]string, len(urls))
	var batch []string
	for i, raw := range urls {
		if link, ok := b.host.Normalize(raw); ok {
			ids[i] = b.host.fileIDOf(link)
			if !slices.Contains(batch, ids[i]) {
				batch = append(batch, ids[i])
			}
		}
	}
	for start := 0; start < len(batch); start += maxBatch {
		if start > 0 {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(b.inspectPause):
			}
		}
		part := batch[start:min(start+maxBatch, len(batch))]
		states, err := b.client.Check(ctx, part)
		if err != nil {
			continue
		}
		for i, id := range ids {
			f, ok := states[id]
			switch {
			case !ok:
			case f.Online:
				out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name}
			default:
				out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
			}
		}
	}
	return out
}
