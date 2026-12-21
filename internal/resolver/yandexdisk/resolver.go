// Package yandexdisk downloads public Yandex Disk links through Yandex's public
// Disk API. The API answers without a login and without the captcha the website
// shows, names every file and opens a shared folder into one row per file. A
// debrid service that carries Yandex Disk stays ahead of it.
//
// The calls follow Yandex's REST API documentation for public resources at
// https://yandex.com/dev/disk/api/reference/public.html.
package yandexdisk

import (
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "yandexdisk"

// Site is the domain Yandex Disk is known by.
const Site = "disk.yandex.net"

// linkHost is the domain every link is written out with, the one Yandex
// hands out.
const linkHost = "disk.yandex.ru"

// prio puts the client below every debrid service (43 and up), as every free
// client of KnightLoader's own.
const prio = 42

// A share is /d/ for files and folders and /i/ for a single picture, each
// followed by its key and, inside a shared folder, the path to one item.
var sharePattern = regexp.MustCompile(`^/([di])/([A-Za-z0-9_-]+)(/.*)?$`)

// link is one parsed share link: the share, and the item in it, "" for the
// share itself.
type link struct {
	kind, key, item string
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(strings.TrimPrefix(u.Hostname(), "www.")) != Site {
		return link{}, false
	}
	m := sharePattern.FindStringSubmatch(u.Path)
	if m == nil {
		return link{}, false
	}
	l := link{kind: m[1], key: m[2]}
	if item := path.Clean("/" + m[3]); item != "/" {
		l.item = item
	}
	return l, true
}

// share is the share's own address, which the API takes as its public key.
func (l link) share() string { return "https://" + linkHost + "/" + l.kind + "/" + l.key }

func (l link) String() string {
	s := l.share()
	for _, part := range strings.Split(strings.Trim(l.item, "/"), "/") {
		if part != "" {
			s += "/" + url.PathEscape(part)
		}
	}
	return s
}

// Normalize writes a Yandex Disk share link of any of its domains as
// https://disk.yandex.ru/d/KEY, with the path of an item in a shared folder
// after it. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	l, ok := parse(raw)
	if !ok {
		return "", false
	}
	return l.String(), true
}

// Resolver claims Yandex Disk share links and answers what is behind them.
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

// Resolve says what to fetch without asking Yandex. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// asks for the file's link when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, ok := parse(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("yandex disk: not a link to a share")
	}
	return resolver.Result{DirectURL: l.String(), Name: req.URL}, nil
}

// Inspect asks for each link in turn. A folder is there under its name, and
// an answer that could not be read gets no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		res, err := r.Client.resource(ctx, l, 0)
		switch {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err != nil:
		case res.Type == "dir":
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: res.Name}
		default:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: res.Name, Size: res.Size}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return out
}

// List opens a shared folder into one row per file, its subfolders kept
// under the folder's name. A link to a file yields nothing.
func (r Resolver) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok {
		return nil, nil
	}
	top, err := r.Client.resource(ctx, l, 0)
	if err != nil {
		return nil, err
	}
	if top.Type != "dir" {
		return nil, nil
	}
	var out []resolver.Listing
	var walk func(dir link, folder string, first resource) error
	walk = func(dir link, folder string, first resource) error {
		page := first
		for {
			for _, it := range page.Embedded.Items {
				item := link{kind: dir.kind, key: dir.key, item: it.Path}
				if it.Type == "dir" {
					sub, err := r.Client.resource(ctx, item, 0)
					if err != nil {
						return err
					}
					if err := walk(item, path.Join(folder, it.Name), sub); err != nil {
						return err
					}
					continue
				}
				out = append(out, resolver.Listing{URL: item.String(), Name: it.Name, Size: it.Size, Folder: folder})
			}
			next := page.Embedded.Offset + len(page.Embedded.Items)
			if len(page.Embedded.Items) == 0 || next >= page.Embedded.Total {
				return nil
			}
			var err error
			if page, err = r.Client.resource(ctx, dir, next); err != nil {
				return err
			}
		}
	}
	if err := walk(l, top.Name, top); err != nil {
		return nil, err
	}
	return out, nil
}
