// Package filesfm downloads Files.fm files and folders itself, so they need
// no JDownloader. A file is named and sized from the data of its page and
// comes from the site's download script. A folder opens into its files,
// subfolders included, through the folder listing Files.fm's API gives
// anyone with the link.
//
// The listing and the download script follow Files.fm's API documentation
// at https://files.fm/api/docs/filesfm_api_v2.md, the link forms the FilesFm
// plugins of JDownloader (GPLv3).
package filesfm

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
const ResolverID = "filesfm"

// prio puts the client below every debrid service (43 and up) and above
// JDownloader's own free mode (41), as every free client of KnightLoader's
// own.
const prio = 42

// maxConns is the one connection JDownloader's plugin opens on a Files.fm
// download.
const maxConns = 1

const site = "files.fm"

var (
	hashPattern = regexp.MustCompile(`^[a-z0-9]+$`)
	// viewPattern is the fragment of a folder link opened at one of its
	// files.
	viewPattern = regexp.MustCompile(`^/view/([a-z0-9]+)$`)
)

// link is one parsed Files.fm link, a file's or a folder's.
type link struct {
	hash   string
	folder bool
}

// parse reads a link on files.fm, failiem.lv or one of their language
// subdomains such as es.files.fm.
func parse(raw string) (link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return link{}, false
	}
	host := hostalias.Canonical(u.Hostname())
	if i := strings.Index(host, "."); i >= 0 && hostalias.Canonical(host[i+1:]) == site {
		host = site
	}
	if host != site {
		return link{}, false
	}
	var l link
	switch parts := strings.Split(strings.Trim(u.Path, "/"), "/"); {
	case len(parts) == 2 && parts[0] == "u":
		l = link{hash: parts[1], folder: true}
		if m := viewPattern.FindStringSubmatch(u.Fragment); m != nil {
			l = link{hash: m[1]}
		}
	case len(parts) == 2 && parts[0] == "f", len(parts) == 3 && parts[1] == "f":
		l = link{hash: parts[len(parts)-1]}
	case len(parts) == 1 && parts[0] == "down.php":
		l = link{hash: u.Query().Get("i")}
	default:
		return link{}, false
	}
	return l, hashPattern.MatchString(l.hash)
}

func (l link) String() string {
	if l.folder {
		return "https://" + site + "/u/" + l.hash
	}
	return "https://" + site + "/f/" + l.hash
}

// Resolver claims Files.fm links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver     = Resolver{}
	_ resolver.Inspector    = Resolver{}
	_ resolver.FolderLister = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site, "*." + site} }

func (Resolver) Match(raw string) bool {
	_, ok := parse(raw)
	return ok
}

// Resolve says what to fetch without asking Files.fm. It runs while the app
// holds its lock, so the name and size come from Inspect, and the backend
// reads the file's page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	l, _ := parse(req.URL)
	return resolver.Result{DirectURL: l.String(), Name: req.URL, Connections: maxConns}, nil
}

// Inspect reads the page of every file link. A folder link gets no opinion,
// since List is what opens one, and neither does a page that could not be
// read.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	for i, raw := range urls {
		l, ok := parse(raw)
		if !ok || l.folder {
			continue
		}
		switch f, err := r.Client.file(ctx, l.hash); {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: f.Name, Size: f.Size}
		}
	}
	return out
}

// List opens a folder link into one row per file, each subfolder under its
// own name. The listing does not name the opened folder itself, so its hash
// does. A file link yields nothing.
func (r Resolver) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	l, ok := parse(raw)
	if !ok || !l.folder {
		return nil, nil
	}
	var out []resolver.Listing
	err := r.Client.walk(ctx, l.hash, l.hash, 0, func(f file, dir string) {
		out = append(out, resolver.Listing{URL: link{hash: f.Hash}.String(), Name: f.Name, Size: f.Size, Folder: dir})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
