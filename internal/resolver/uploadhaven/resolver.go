// Package uploadhaven downloads UploadHaven files without JDownloader. The
// file page names the file and holds the free download form, which wants a
// Cloudflare Turnstile answer and the page's countdown sat out. Its answer
// starts the download from one of UploadHaven's servers.
//
// The form's answer follows JDownloader's UploadhavenCom plugin (GPLv3).
package uploadhaven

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
const ResolverID = "uploadhaven"

// prio puts the client below every debrid service (43 and up) and an
// UploadHaven login in JDownloader (jd.ActiveLoginPrio), and above
// JDownloader's own free mode (41), as the other free clients of our own.
const prio = 42

// maxConns is the one connection JDownloader's plugin opens for a free
// download.
const maxConns = 1

// Site is UploadHaven's domain.
const Site = "uploadhaven.com"

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// fileID is the id of an UploadHaven file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != Site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "download" || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes an UploadHaven file link as
// https://uploadhaven.com/download/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://" + Site + "/download/" + id, true
}

// Resolver claims UploadHaven file links and answers what is behind them.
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

// Resolve says what to fetch without asking UploadHaven. It runs while the
// app holds its lock, so the name and size come from Inspect, and the backend
// reads the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("uploadhaven: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: maxConns}, nil
}

// InspectPause spaces the pages of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the page of every file link, one after the other. A link
// that is no UploadHaven file and a page that could not be read get no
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
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: p.name, Size: p.size}
		}
	}
	return out
}
