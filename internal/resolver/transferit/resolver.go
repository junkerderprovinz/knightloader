// Package transferit downloads transfer.it transfers itself, so they need no
// JDownloader. transfer.it is MEGA's transfer service and runs on MEGA's API,
// which this package speaks through the MEGA client: a transfer opens into
// one row per file from the transfer's node listing, and each file comes from
// the address MEGA hands out for it, which serves the file already
// decrypted. A debrid service that carries transfer.it stays ahead of it.
//
// The commands, the password token and the plain node keys follow the
// TransferIt plugins of JDownloader (GPLv3) and transfer.it's own web client.
package transferit

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "transferit"

// Site is transfer.it's domain.
const Site = "transfer.it"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

var linkPattern = regexp.MustCompile(`^/t/([A-Za-z0-9_-]{12,})/?$`)

// link is one parsed transfer link. file is the handle of one file of the
// transfer, which a listing writes into the fragment.
type link struct {
	xh, file string
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != Site {
		return link{}, false
	}
	m := linkPattern.FindStringSubmatch(u.Path)
	if m == nil {
		return link{}, false
	}
	return link{xh: m[1], file: strings.TrimPrefix(u.Fragment, "file=")}, true
}

func (l link) String() string {
	s := "https://" + Site + "/t/" + l.xh
	if l.file != "" {
		s += "#file=" + l.file
	}
	return s
}

// Normalize writes a transfer.it link as https://transfer.it/t/HANDLE, with
// the handle of one file of the transfer after it. It reports false for
// anything else.
func Normalize(raw string) (string, bool) {
	l, ok := parse(raw)
	if !ok {
		return "", false
	}
	return l.String(), true
}

// Resolver claims transfer.it links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking MEGA. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks for the file's address when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, ok := parse(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("transfer.it: not a link to a transfer")
	}
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect lists each transfer once, in input order of the links, and names
// every file link of it. A locked transfer is there but goes unnamed, and a
// transfer link is there under the transfer's title.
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
		a, done := read[l.xh]
		if !done {
			a.t, a.err = r.Client.transfer(ctx, l.xh, "")
			read[l.xh] = a
		}
		var ref *hoster.Refusal
		switch f, found := a.t.find(l.file); {
		case hoster.IsGone(a.err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case errors.As(a.err, &ref) && ref.Reason == core.ReasonAuth:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline}
		case a.err != nil:
		case l.file == "":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: a.t.title}
		case found:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.name, Size: f.size}
		default:
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return out
}

// List opens a transfer into one row per file, the folders it was sent in
// kept. A link to one file of a transfer yields nothing.
func (r Resolver) List(ctx context.Context, raw, password string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file != "" {
		return nil, nil
	}
	t, err := r.Client.transfer(ctx, l.xh, password)
	if err != nil {
		return nil, err
	}
	out := make([]resolver.Listing, 0, len(t.files))
	for _, f := range t.files {
		out = append(out, resolver.Listing{URL: link{xh: l.xh, file: f.handle}.String(), Name: f.name, Size: f.size, Folder: f.folder})
	}
	return out, nil
}
