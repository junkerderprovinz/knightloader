// Package alfafile downloads Alfafile links on the user's own premium login
// through Alfafile's documented API, and names the files in the link collector
// through the site's link checker, which answers without a login. A link
// without a premium login goes to a debrid service that carries the hoster.
//
// The calls and their answers follow Alfafile's API documentation at
// https://alfafile.net/api/doc. The connection limit and the waits of a
// refusal follow JDownloader's AlfafileNet plugin (GPLv3).
package alfafile

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "alfafile"

// Site is the domain every link is written out with, and the host an
// Alfafile login is stored under.
const Site = "alfafile.net"

// prio ranks a premium login above every debrid service.
const prio = 60

// conns is the most connections JDownloader's plugin opens on a premium
// download.
const conns = 5

var filePath = regexp.MustCompile(`^/file/([A-Za-z0-9]+)(?:/[^/]*)?/?$`)

// Normalize writes an Alfafile file link as https://alfafile.net/file/ID. It
// reports false for anything else, a folder link included.
func Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != Site {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return "https://" + Site + "/file/" + m[1], true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/file/")
}

// Resolver claims Alfafile file links while its backend has a login that can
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

// Resolve says what to fetch without asking Alfafile. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks the API when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("alfafile: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: conns}, nil
}

// Inspect has the link checker look at the links, as many at once as it
// takes. A link that is no Alfafile file and an answer that could not be
// read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	var batch []string
	for _, raw := range urls {
		if link, ok := Normalize(raw); ok {
			batch = append(batch, link)
		}
	}
	found := map[string]checked{}
	for start := 0; start < len(batch); start += maxChecked {
		rows, err := r.Backend.client.Check(ctx, batch[start:min(start+maxChecked, len(batch))])
		if err != nil {
			break
		}
		for link, row := range rows {
			found[link] = row
		}
	}
	for i, raw := range urls {
		link, ok := Normalize(raw)
		row, seen := found[link]
		switch {
		case !ok || !seen:
		case row.gone:
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case row.name != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: row.name, Size: row.size}
		}
	}
	return out
}
