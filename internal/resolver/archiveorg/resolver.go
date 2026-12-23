// Package archiveorg downloads from the Internet Archive itself. An item's
// page opens into the files that were uploaded to it, and a stored archive.org
// login opens the items the archive shows to signed-in visitors only.
//
// The item data follows the archive's metadata API, and the sign-in the
// archive's own client (https://github.com/jjjake/internetarchive).
package archiveorg

import (
	"context"
	"errors"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "archiveorg"

// Site is the domain every link is written out with, and the host an
// archive.org login is stored under.
const Site = "archive.org"

// prio puts the client above every debrid service. The archive gives its files
// away at full speed, so a service that carries it would only spend its volume.
const prio = 55

// maxListing is how many files one link stages at most.
const maxListing = 2000

var (
	idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// nodePath is a file's place on the archive's storage servers, where a
	// download link redirects to.
	nodePath = regexp.MustCompile(`^/\d+/items/([^/]+)/(.+)$`)
)

// link is one parsed archive.org link. path is the file inside the item, ""
// for the whole item, and ends in a slash for one of its folders.
type link struct {
	id, path string
}

func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return link{}, false
	}
	var l link
	host := hostalias.Canonical(u.Hostname())
	switch m := nodePath.FindStringSubmatch(u.Path); {
	case host == Site:
		kind, rest, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		if !slices.Contains([]string{"details", "download", "embed", "stream", "serve", "compress"}, kind) {
			return link{}, false
		}
		l.id, l.path, _ = strings.Cut(rest, "/")
		// The book reader keeps the open page in the path, and a link to a
		// whole item as an archive the formats picked for it.
		if kind == "compress" || kind != "download" && strings.HasPrefix(l.path, "page/") {
			l.path = ""
		}
	case m != nil && strings.HasSuffix(host, "."+Site):
		l = link{id: m[1], path: m[2]}
	}
	return l, idPattern.MatchString(l.id)
}

func (l link) String() string {
	parts := strings.Split(l.path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.TrimSuffix("https://"+Site+"/download/"+l.id+"/"+strings.Join(parts, "/"), "/")
}

// file reports whether l names a single file.
func (l link) file() bool { return l.path != "" && !strings.HasSuffix(l.path, "/") }

// Normalize writes a link to an item or a file in it as
// https://archive.org/download/ITEM/FILE. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	l, ok := parse(raw)
	if !ok {
		return "", false
	}
	return l.String(), true
}

// Resolver claims links to the archive's items and answers what is in them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
	_ resolver.LoginHoster  = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

// LoginHost is the host of the stored login while the archive takes it.
func (r Resolver) LoginHost() string {
	if st := r.Client.Login.Status(); !st.Checked || st.Refused {
		return ""
	}
	return Site
}

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking the archive. It runs while the
// app holds its lock, so the name and size come from Inspect.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, ok := parse(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("archive.org: not a link to an item")
	}
	name := req.URL
	if l.file() {
		name = path.Base(l.path)
	}
	return resolver.Result{DirectURL: req.URL, Name: name}, nil
}

// Inspect reads each item once and looks its files up in it. A link to a whole
// item gets an opinion only when the item is gone, since List is what opens
// one.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	type answer struct {
		it  item
		err error
	}
	items := map[string]answer{}
	out := make([]resolver.LinkInfo, len(urls))
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok {
			continue
		}
		a, asked := items[l.id]
		if !asked {
			a.it, a.err = r.Client.item(ctx, l.id)
			items[l.id] = a
		}
		switch {
		case hoster.IsGone(a.err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case a.err != nil || !l.file():
		default:
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
			if f, ok := a.it.file(l.path); ok {
				out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: path.Base(f.Name), Size: int64(f.Size)}
			}
		}
	}
	return out
}

// List opens an item, or one folder in it, into the files that were uploaded.
// A link to a file yields nothing.
func (r Resolver) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || l.file() {
		return nil, nil
	}
	it, err := r.Client.item(ctx, l.id)
	if err != nil {
		return nil, err
	}
	if err := it.closed(); err != nil {
		return nil, err
	}
	var out []resolver.Listing
	for _, f := range it.uploads() {
		if !strings.HasPrefix(f.Name, l.path) {
			continue
		}
		if len(out) == maxListing {
			break
		}
		out = append(out, resolver.Listing{
			URL:    link{id: l.id, path: f.Name}.String(),
			Name:   path.Base(f.Name),
			Size:   int64(f.Size),
			Folder: path.Join(it.title(), path.Dir(f.Name)),
		})
	}
	return out, nil
}
