// Package pcloud downloads public pCloud links through pCloud's public link
// API, so they need no JDownloader. The API answers without a login and
// without a captcha, names every file and opens a shared folder into one row
// per file. A debrid service that carries pCloud stays ahead of it.
//
// The calls follow pCloud's API documentation at
// https://docs.pcloud.com/methods/public_links/ and the PCloudCom plugins of
// JDownloader (GPLv3), which also tell the two regions apart by the link's
// host.
package pcloud

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "pcloud"

// Site is the domain pCloud is known by, as JDownloader names it.
const Site = "pcloud.com"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

var (
	codePattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	// The European data centre serves its links from e.pcloud.link and
	// e1.pcloud.com and the like.
	euHost = regexp.MustCompile(`^e\d*\.pcloud\.(com|link)$`)
)

// link is one parsed public link: the link's code, its region, and the id of
// a file inside a shared folder, 0 for the link itself.
type link struct {
	code string
	eu   bool
	file int64
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return link{}, false
	}
	host := strings.ToLower(u.Hostname())
	if !ourHost(host) {
		return link{}, false
	}
	var q url.Values
	switch {
	case u.Path == "/publink/show":
		q = u.Query()
	case strings.Trim(u.Path, "/") == "" && strings.HasPrefix(u.Fragment, "page=publink&"):
		q, _ = url.ParseQuery(u.Fragment)
	default:
		return link{}, false
	}
	l := link{code: q.Get("code"), eu: euHost.MatchString(host)}
	if !codePattern.MatchString(l.code) {
		return link{}, false
	}
	if id, ok := strings.CutPrefix(u.Fragment, "file="); ok {
		l.file, _ = strconv.ParseInt(id, 10, 64)
	}
	return l, true
}

// ourHost reports whether host is pCloud's, under any of its domains.
func ourHost(host string) bool {
	for {
		if hostalias.Canonical(host) == Site {
			return true
		}
		_, parent, ok := strings.Cut(host, ".")
		if !ok || !strings.Contains(parent, ".") {
			return false
		}
		host = parent
	}
}

func (l link) String() string {
	host := "u.pcloud.link"
	if l.eu {
		host = "e.pcloud.link"
	}
	s := "https://" + host + "/publink/show?code=" + l.code
	if l.file != 0 {
		s += "#file=" + strconv.FormatInt(l.file, 10)
	}
	return s
}

// Normalize writes a pCloud public link of any of its forms as
// https://u.pcloud.link/publink/show?code=CODE, on e.pcloud.link for the
// European region, with the id of a file in a shared folder after it. It
// reports false for anything else.
func Normalize(raw string) (string, bool) {
	l, ok := parse(raw)
	if !ok {
		return "", false
	}
	return l.String(), true
}

// Resolver claims pCloud public links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site, "*." + Site, "*.pcloud.link"} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking pCloud. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks for the file's link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, ok := parse(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("pcloud: not a public link")
	}
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect reads each link's listing once, in input order of the links, and
// names every file of it. A locked link is there but goes unnamed, and an
// answer that could not be read gets no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	type answer struct {
		top item
		err error
	}
	read := map[link]answer{}
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		key := link{code: l.code, eu: l.eu}
		a, done := read[key]
		if !done {
			a.top, a.err = r.Client.show(ctx, l, "")
			read[key] = a
		}
		var ref *hoster.Refusal
		switch f, found := a.top.find(l.file); {
		case hoster.IsGone(a.err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case errors.As(a.err, &ref) && ref.Reason == core.ReasonAuth:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline}
		case a.err != nil:
		case found:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		case l.file != 0:
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		default:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: a.top.Name}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return out
}

// List opens a shared folder into one row per file, its subfolders kept
// under the folder's name. A link to a file yields nothing.
func (r Resolver) List(ctx context.Context, raw, password string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file != 0 {
		return nil, nil
	}
	top, err := r.Client.show(ctx, l, password)
	if err != nil || !top.IsFolder {
		return nil, err
	}
	var out []resolver.Listing
	top.walk(top.Name, func(f item, folder string) {
		out = append(out, resolver.Listing{URL: link{code: l.code, eu: l.eu, file: f.FileID}.String(), Name: f.Name, Size: f.Size, Folder: folder})
	})
	return out, nil
}
