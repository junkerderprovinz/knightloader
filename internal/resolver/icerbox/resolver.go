// Package icerbox downloads IcerBox links on the user's own premium login
// through the API IcerBox's website runs on, and names the files in the link
// collector through the same API, which answers without a login. IcerBox has no
// free downloads, so a link without a premium login waits for one or for a
// debrid service.
//
// The calls follow the website's own script. The fields of the account and
// of a download ticket follow JDownloader's IcerBoxCom plugin (GPLv3), see
// client.go.
package icerbox

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "icerbox"

// Site is the domain every link is written out with, and the host an IcerBox
// login is stored under.
const Site = "icerbox.com"

// prio ranks a premium login above every debrid service.
const prio = 60

// filePath is a file page: eight upper-case letters and digits, the file's
// name after them.
var filePath = regexp.MustCompile(`^/([A-Z0-9]{8})(?:/[^/]*)?/?$`)

// Normalize writes an IcerBox file link as https://icerbox.com/ID. It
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
	return "https://" + Site + "/" + m[1], true
}

func fileIDOf(link string) string {
	return strings.TrimPrefix(link, "https://"+Site+"/")
}

// Resolver claims IcerBox file links while its backend has a login that can
// download them, and answers what is behind any of them.
type Resolver struct {
	Backend *Backend
}

var (
	_ resolver.Resolver    = Resolver{}
	_ resolver.Inspector   = Resolver{}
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

// Resolve says what to fetch without asking IcerBox. The backend asks the
// API when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("icerbox: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect asks for the name, size and state of the links, as many at once
// as the API takes, with or without a login. A link that is no IcerBox file
// and an answer that could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	ids := make([]string, len(urls))
	var batch []string
	for i, raw := range urls {
		if link, ok := Normalize(raw); ok {
			ids[i] = fileIDOf(link)
			if !slices.Contains(batch, ids[i]) {
				batch = append(batch, ids[i])
			}
		}
	}
	for start := 0; start < len(batch); start += maxBatch {
		part := batch[start:min(start+maxBatch, len(batch))]
		files, err := r.Backend.client.Files(ctx, part)
		for i, id := range ids {
			switch f, ok := files[id]; {
			case err != nil || !slices.Contains(part, id):
			case ok && f.Active():
				out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
			default:
				out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
			}
		}
	}
	return out
}
