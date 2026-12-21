package kvs

import (
	"net/url"
	"regexp"
	"strings"
)

// Site is one video site that runs Kernel Video Sharing.
type Site struct {
	// Domains are the site's domains, the one it goes by first. A link on
	// any subdomain of them belongs to the site as well.
	Domains []string
	// Path matches the path of the site's video pages. Nil is Videos. An
	// embed page, /embed/ID/, belongs to every site.
	Path *regexp.Regexp
	// Browser is set for a site behind a browser check, whose pages
	// KnightLoader's own Chromium reads (see browsercheck). Its video links
	// sit behind the check too, so the download goes to where they lead.
	Browser bool
}

// Name is what notes and errors call the site.
func (s *Site) Name() string { return s.Domains[0] }

// paths matches a path that is one of alts, with or without a closing slash
// and a language before it.
func paths(alts ...string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^/(?:[a-z]{2}/)?(?:` + strings.Join(alts, "|") + `)/?$`)
}

// The ways KVS sites write the path of a video page.
var (
	// Videos is /videos/ID/slug/, /video/ID/slug/, /videos/slug-ID/,
	// /videos/slug-ID.html and /videos/slug/, the script's own.
	Videos = paths(`videos?/\d+/[\w-]+`, `videos?/[\w-]+(?:\.html)?`)
	// Numbers is /ID/.
	Numbers = paths(`\d+`)
	// NumberSlug is /ID/slug/.
	NumberSlug = paths(`\d+/[\w-]+`)
	// VideosOrNumberSlug is Videos and NumberSlug.
	VideosOrNumberSlug = paths(`videos?/\d+/[\w-]+`, `videos?/[\w-]+`, `\d+/[\w-]+`)
	// Slug is /slug/, for a site that writes nothing else in front.
	Slug = paths(`[\w-]+`)
	// Any is every one of them.
	Any = paths(`videos?/\d+/[\w-]+`, `videos?/[\w-]+`, `\d+/[\w-]+`, `[\w-]+`)
)

var embedPath = regexp.MustCompile(`^/embed/\d+/?$`)

// listings are the parts of a path that name a list of videos or a page of
// the site's own rather than one video, which a loose Path would take for a
// video.
var listings = map[string]bool{
	"categories": true, "category": true, "tags": true, "tag": true, "models": true, "model": true,
	"channels": true, "channel": true, "pornstars": true, "members": true, "search": true, "sites": true,
	"latest-updates": true, "top-rated": true, "most-popular": true, "most-viewed": true, "playlists": true,
	"albums": true, "photos": true, "login": true, "login-required": true, "signup": true, "feedback": true,
	"terms": true, "dmca": true, "2257": true, "get_file": true, "contents": true, "rss": true, "random": true,
	"recommended": true, "latest": true, "popular": true, "trending": true, "favourites": true, "upload": true,
	"videos": true, "video": true,
}

func (s *Site) isVideo(path string) bool {
	if embedPath.MatchString(path) {
		return true
	}
	re := s.Path
	if re == nil {
		re = Videos
	}
	if !re.MatchString(path) {
		return false
	}
	segs := strings.Split(strings.Trim(path, "/"), "/")
	if len(segs[0]) == 2 && len(segs) > 1 {
		segs = segs[1:]
	}
	for i, seg := range segs {
		// The script's own video pages sit below /videos/ or /video/.
		if listings[strings.ToLower(seg)] && !(strings.HasPrefix(seg, "video") && i < len(segs)-1) {
			return false
		}
	}
	return true
}

// index finds the site of a host name.
type index map[string]*Site

func newIndex(sites []*Site) index {
	ix := index{}
	for _, s := range sites {
		for _, d := range s.Domains {
			ix[d] = s
		}
	}
	return ix
}

// site is the site host belongs to, the one of its own domain before that of
// a domain above it.
func (ix index) site(host string) *Site {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for host != "" {
		if s := ix[host]; s != nil {
			return s
		}
		_, host, _ = strings.Cut(host, ".")
	}
	return nil
}

// page is the video page raw links to, written over https without its query,
// and its site. It is nil for anything else.
func (ix index) page(raw string) (string, *Site) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", nil
	}
	s := ix.site(u.Hostname())
	if s == nil || !s.isVideo(u.EscapedPath()) {
		return "", nil
	}
	return "https://" + strings.ToLower(u.Host) + u.EscapedPath(), s
}
