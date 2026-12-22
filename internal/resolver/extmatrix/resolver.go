// Package extmatrix downloads ExtMatrix files itself. With the API key of a
// stored ExtMatrix login a premium account gets its link from ExtMatrix's API;
// without one the download is free, with the site's countdown and a Cloudflare
// Turnstile check answered through the app's captcha prompts. The link
// collector names and sizes the files through the site's link checker.
//
// The premium call follows ExtMatrix's API page at
// https://www.extmatrix.com/v2/api-docs. The free download and the link
// checker follow the JSON the site's own script sends and reads.
package extmatrix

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
const ResolverID = "extmatrix"

// prio puts the client below every debrid service (43 and up), as the other
// free clients of our own. With a key it ranks at the login's row, see
// Resolver.LoginHost.
const prio = 42

// maxConns is the one connection JDownloader's plugin opens on an ExtMatrix
// download, premium too.
const maxConns = 1

const site = "www.extmatrix.com"

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	localePattern = regexp.MustCompile(`^[a-z]{2}(?:-[a-z]{4})?$`)
)

// fileID is the id of an ExtMatrix file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != "extmatrix.com" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var id string
	switch {
	case len(parts) >= 3 && parts[0] == "v2" && parts[1] == "files":
		id = parts[2]
	case len(parts) >= 4 && parts[0] == "v2" && localePattern.MatchString(parts[1]) && parts[2] == "files":
		id = parts[3]
	case len(parts) == 2 && parts[0] == "files":
		id = strings.TrimSuffix(parts[1], ".html")
	case len(parts) == 3 && parts[0] == "files" && strings.HasSuffix(parts[2], ".html"):
		id = parts[1]
	case len(parts) >= 2 && parts[0] == "get":
		id = parts[1]
	}
	if !idPattern.MatchString(id) {
		return ""
	}
	return id
}

func canonical(id string) string { return "https://" + site + "/files/" + id + ".html" }

// Normalize writes an ExtMatrix file link of any form as
// https://www.extmatrix.com/files/ID.html, as the site's link checker does.
// It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return canonical(id), true
}

// Resolver claims ExtMatrix file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.Inspector   = Resolver{}
	_ resolver.LoginHoster = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site} }

// LoginHost is the host of the stored ExtMatrix login while there is a key
// to send, "" without one. Key reads only the stored logins, so the app may
// ask while holding its lock.
func (r Resolver) LoginHost() string {
	if r.Client.key() == "" {
		return ""
	}
	return "extmatrix.com"
}

func (Resolver) Match(raw string) bool { return fileID(raw) != "" }

// Resolve says what to fetch without asking ExtMatrix. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend asks
// the site when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("extmatrix: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: maxConns}, nil
}

// maxCheck is as many links as the link checker takes at once.
const maxCheck = 1000

// Inspect asks the link checker for the name, size and state of every file
// link. A link that is no ExtMatrix file and an answer that could not be read
// get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	ids := make([]string, len(urls))
	var batch []string
	for i, raw := range urls {
		if ids[i] = fileID(raw); ids[i] != "" {
			batch = append(batch, canonical(ids[i]))
		}
	}
	for start := 0; start < len(batch); start += maxCheck {
		checked, err := r.Client.check(ctx, batch[start:min(start+maxCheck, len(batch))])
		if err != nil {
			continue
		}
		for i, id := range ids {
			switch c, ok := checked[id]; {
			case !ok:
			case c.Status == "valid":
				out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: c.Name, Size: int64(c.Size)}
			case c.Status == "dead":
				out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
			}
		}
	}
	return out
}
