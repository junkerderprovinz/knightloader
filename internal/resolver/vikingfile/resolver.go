// Package vikingfile downloads VikingFile files itself. The name, size and
// state of a file come from VikingFile's documented API
// (https://vikingfile.com/api), and the download link is the answer the file
// page gives to a solved Cloudflare Turnstile check, which goes through the
// app's captcha prompts as the page's own script sends it. A debrid service
// that carries VikingFile stays ahead of it.
package vikingfile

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
const ResolverID = "vikingfile"

// prio puts the client below every debrid service (43 and up), as the other
// free clients of our own.
const prio = 42

// maxConns is the one connection a free download gets.
const maxConns = 1

const site = "vikingfile.com"

var idPattern = regexp.MustCompile(`^[A-Za-z0-9]{10}$`)

// fileID is the id of a VikingFile file link, "" for anything else. The
// mirror domains the site sends its file pages to change too often to be
// claimed.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 || parts[0] != "f" || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes a VikingFile file link as https://vikingfile.com/f/ID. It
// reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://" + site + "/f/" + id, true
}

// Resolver claims VikingFile file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site} }

func (Resolver) Match(raw string) bool { return fileID(raw) != "" }

// Resolve says what to fetch without asking VikingFile. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// reads the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("vikingfile: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: maxConns}, nil
}

// Inspect asks the API for the name, size and state of every file link, as
// many at once as it takes. A link that is no VikingFile file and an answer
// that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	ids := make([]string, len(urls))
	var batch []string
	seen := map[string]bool{}
	for i, raw := range urls {
		ids[i] = fileID(raw)
		if ids[i] != "" && !seen[ids[i]] {
			seen[ids[i]] = true
			batch = append(batch, ids[i])
		}
	}
	for start := 0; start < len(batch); start += maxBatch {
		part := batch[start:min(start+maxBatch, len(batch))]
		files, err := r.Client.check(ctx, part)
		if err != nil {
			continue
		}
		for i, id := range ids {
			f, ok := files[id]
			switch {
			case !ok:
			case f.Exist:
				out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
			default:
				out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
			}
		}
	}
	return out
}
