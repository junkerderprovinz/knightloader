// Package smash downloads Smash transfers itself, so they need no
// JDownloader. A transfer opens into one row per file from the listing
// Smash's API gives its website, and each file comes from the signed link
// the API hands out for it. A debrid service that carries Smash stays ahead
// of it.
//
// The API calls follow Smash's published SDK (the @smash-sdk packages), its
// website's script and the FromsmashCom plugins of JDownloader (GPLv3).
package smash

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
const ResolverID = "smash"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

// Site is the domain of Smash's links. A company's links use a subdomain of
// it.
const Site = "fromsmash.com"

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// languages are the site's languages, each a subdomain in older links and a
// page of the site.
var languages = map[string]bool{"en": true, "fr": true, "de": true, "es": true, "it": true, "pt": true}

// pages are the site's own pages. A sender may pick a word of their own for
// a link, so only a list tells the two apart.
var pages = map[string]bool{
	"404": true, "account": true, "deleted": true, "expired": true, "invalid-configuration": true, "paypal": true,
	"quota-exceeded": true, "redirect": true, "redirect-sso": true, "report": true, "request-expired": true,
	"service-unavailable": true, "signin": true, "signout": true, "signup": true, "suspended": true, "unsupported": true,
	"advertising-and-art": true, "all-customers": true, "alternatives": true, "comparison": true,
	"contact-our-sales-team": true, "contact-us": true, "discover-smash": true, "enterprise": true, "essential": true,
	"features": true, "get-smash-pro": true, "help": true, "how-to": true, "integrations": true, "pricing": true,
	"pricing-2gb": true, "smash-and-cookies": true, "terms-policies": true, "wetransfer": true,
}

// link is one parsed transfer link. email is the recipient's address the
// link in one of Smash's emails carries, encoded, and file the id of one
// file of the transfer, which a listing writes into the fragment.
type link struct {
	host, id, email, file string
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return link{}, false
	}
	host := hostalias.Canonical(u.Hostname())
	if host != Site {
		sub, ok := strings.CutSuffix(host, "."+Site)
		switch {
		case !ok || sub == "api" || sub == "developer" || sub == "trustcenter":
			return link{}, false
		case languages[sub]:
			host = Site
		}
	}
	id := strings.Trim(u.Path, "/")
	if !idPattern.MatchString(id) || pages[id] || languages[id] {
		return link{}, false
	}
	return link{host: host, id: id, email: u.Query().Get("e"), file: strings.TrimPrefix(u.Fragment, "file=")}, true
}

// query is what the API's calls about the transfer carry.
func (l link) query() url.Values {
	q := url.Values{"version": {transferVersion}}
	if l.email != "" {
		q.Set("e", l.email)
	}
	return q
}

func (l link) String() string {
	s := "https://" + l.host + "/" + l.id
	if l.email != "" {
		s += "?e=" + url.QueryEscape(l.email)
	}
	if l.file != "" {
		s += "#file=" + l.file
	}
	return s
}

// Resolver claims Smash links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site, "*." + Site} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking Smash. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks for the file's link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, _ := parse(req.URL)
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect reads each transfer once, in input order of the links, and names
// every file link of it. A locked transfer is there but goes unnamed, and a
// transfer link stands for its only file or is there as a whole.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	type answer struct {
		t   transfer
		err error
	}
	read := map[link]answer{}
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		whole := l
		whole.file = ""
		a, done := read[whole]
		if !done {
			a.t, a.err = r.Client.transfer(ctx, whole, "")
			read[whole] = a
		}
		switch f, found := a.t.find(l.file); {
		case hoster.IsGone(a.err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case a.err == errPassword:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline}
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

// List opens a transfer into one row per file, under the transfer's title. A
// link to one file of a transfer yields nothing.
func (r Resolver) List(ctx context.Context, raw, password string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file != "" {
		return nil, nil
	}
	t, err := r.Client.transfer(ctx, l, password)
	if err != nil {
		return nil, err
	}
	folder := strings.TrimSpace(t.Title)
	if folder == "" {
		folder = l.id
	}
	out := make([]resolver.Listing, 0, len(t.files))
	for _, f := range t.files {
		row := l
		row.file = f.ID
		out = append(out, resolver.Listing{URL: row.String(), Name: f.Name, Size: f.Size, Folder: folder})
	}
	return out, nil
}
