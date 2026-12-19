// Package transfernow downloads TransferNow transfers itself, so they need
// no JDownloader. A transfer opens into one row per file from its metadata,
// and each file comes from the signed link TransferNow's API hands out for
// it. A debrid service that carries TransferNow stays ahead of it.
//
// The API calls and the link forms follow the TransfernowNet plugin of
// JDownloader (GPLv3).
package transfernow

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "transfernow"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

const site = "transfernow.net"

var (
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	langPattern = regexp.MustCompile(`^[a-z]{2,}$`)
)

// link is one parsed transfer link. secret is the recipient's key the link
// carries after the id, and file the id of one file of the transfer, which a
// listing writes into the fragment.
type link struct {
	id, secret, file string
}

// parse reads a transfer link of the site or of a sender's branded
// subdomain, and the older form the site's emails used.
func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return link{}, false
	}
	if host := hostalias.Canonical(u.Hostname()); host != site && !strings.HasSuffix(host, "."+site) {
		return link{}, false
	}
	var l link
	switch parts := strings.Split(strings.Trim(u.Path, "/"), "/"); {
	case len(parts) == 2 && parts[0] == "dl":
		l = link{id: parts[1]}
	case len(parts) == 3 && parts[0] == "dl":
		l = link{id: parts[1], secret: parts[2]}
	case len(parts) == 2 && langPattern.MatchString(parts[0]) && parts[1] == "dltransfer":
		q := u.Query()
		l = link{id: q.Get("utm_source"), secret: q.Get("utm_medium")}
	default:
		return link{}, false
	}
	if !idPattern.MatchString(l.id) || (l.secret != "" && !idPattern.MatchString(l.secret)) {
		return link{}, false
	}
	l.file = strings.TrimPrefix(u.Fragment, "file=")
	return l, true
}

func (l link) String() string {
	s := "https://www." + site + "/dl/" + l.id
	if l.secret != "" {
		s += "/" + l.secret
	}
	if l.file != "" {
		s += "#file=" + l.file
	}
	return s
}

// Resolver claims TransferNow links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking TransferNow. It runs while the
// app holds its lock, so the name and size come from Inspect, and the
// backend asks for the file's link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, _ := parse(req.URL)
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect reads each transfer's metadata once, in input order of the links,
// and names every file link of it. A transfer link stands for its only file
// or is there as a whole.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	type answer struct {
		t   transfer
		err error
	}
	read := map[string]answer{}
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		a, done := read[l.id]
		if !done {
			a.t, a.err = r.Client.transfer(ctx, l)
			read[l.id] = a
		}
		switch f, found := a.t.find(l.file); {
		case hoster.IsGone(a.err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case a.err != nil:
		case found:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		case l.file != "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		default:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline}
		}
	}
	return out
}

// List opens a transfer into one row per file, under the transfer's name. A
// link to one file of a transfer yields nothing.
func (r Resolver) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file != "" {
		return nil, nil
	}
	t, err := r.Client.transfer(ctx, l)
	if err != nil {
		return nil, err
	}
	folder := strings.TrimSpace(t.Name)
	if folder == "" {
		folder = l.id
	}
	out := make([]resolver.Listing, 0, len(t.Files))
	for _, f := range t.Files {
		out = append(out, resolver.Listing{URL: link{id: l.id, secret: l.secret, file: f.ID}.String(), Name: f.Name, Size: f.Size, Folder: folder})
	}
	return out, nil
}
