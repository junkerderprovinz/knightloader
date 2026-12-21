// Package streamtape downloads Streamtape videos itself. The video page names
// the video and its size, and its script puts the download link together from
// pieces of strings, a step at a time, so that a page read without running the
// script holds only a decoy. The client joins the pieces the way the browser
// would. Streamtape asks no captcha and no wait. A debrid service that carries
// Streamtape stays ahead of it.
//
// The link forms follow JDownloader's StreamtapeCom plugin (GPLv3).
package streamtape

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "streamtape"

// prio puts the client below every debrid service, as the other free clients of
// our own.
const prio = 42

// DefaultSite is where Streamtape's video pages answer.
const DefaultSite = "https://streamtape.com"

const site = "streamtape.com"

// maxAnswer caps how much of a page is read. A video page is about 35 KB.
const maxAnswer = 2 << 20

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// videoID is the id of a Streamtape video or embed link, "" for anything
// else.
func videoID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 || (parts[0] != "v" && parts[0] != "e") || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes a Streamtape video or embed link of any domain as
// https://streamtape.com/v/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := videoID(raw)
	if id == "" {
		return "", false
	}
	return "https://" + site + "/v/" + id, true
}

// Resolver claims Streamtape video links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site} }

func (Resolver) Match(raw string) bool { return videoID(raw) != "" }

// Resolve says what to fetch without asking Streamtape. The backend reads
// the video page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("streamtape: not a link to a video")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the video page of each link for its name, size and whether
// it is still there. A link that is no Streamtape video and a page that
// could not be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		id := videoID(raw)
		if id == "" {
			continue
		}
		if asked {
			select {
			case <-ctx.Done():
				return out
			case <-time.After(InspectPause):
			}
		}
		asked = true
		switch p, err := r.Client.page(ctx, id); {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: p.name, Size: p.size}
		}
	}
	return out
}

// Client reads Streamtape's video pages.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient reads pages at site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	namePattern = regexp.MustCompile(`<meta name="og:title" content="([^"]+)"`)
	sizePattern = regexp.MustCompile(`<p class="subheading">([^<]+)</p>`)
	gonePattern = regexp.MustCompile(`>\s*Video not found`)
	// The script writes the link into norobotlink, which the page's own
	// download button reads.
	linkPattern = regexp.MustCompile(`document\.getElementById\('norobotlink'\)\.innerHTML\s*=\s*([^;]+);`)
)

// videoPage is what a video page says.
type videoPage struct {
	name string
	size int64
	body string
	at   string
}

func (c *Client) page(ctx context.Context, id string) (videoPage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/v/"+id, nil)
	if err != nil {
		return videoPage{}, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return videoPage{}, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return videoPage{}, err
	}
	body := string(b)
	switch {
	case resp.StatusCode == http.StatusNotFound || gonePattern.MatchString(body):
		return videoPage{}, hoster.Gone("streamtape")
	case resp.StatusCode != http.StatusOK:
		return videoPage{}, fmt.Errorf("streamtape: the video page answered %d", resp.StatusCode)
	}
	p := videoPage{body: body, at: resp.Request.URL.String()}
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = parseSize(m[1])
	}
	return p, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the video page and returns the download link its script puts
// together.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := videoID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("streamtape: %s is not a link to a video", raw)
	}
	p, err := c.page(ctx, id)
	if err != nil {
		return hoster.Link{}, err
	}
	m := linkPattern.FindStringSubmatch(p.body)
	if m == nil {
		return hoster.Link{}, errors.New("streamtape: the video page holds no download link")
	}
	link, ok := joinStrings(m[1])
	if !ok || !strings.HasPrefix(link, "//") {
		return hoster.Link{}, errors.New("streamtape: the video page puts its download link together in a way the client does not follow")
	}
	return hoster.Link{URL: "https:" + link + "&dl=1", Name: p.name, Size: p.size,
		Headers: map[string]string{"Referer": p.at}}, nil
}

var (
	literalPattern   = regexp.MustCompile(`^\(?\s*(?:'([^']*)'|"([^"]*)")\s*\)?`)
	substringPattern = regexp.MustCompile(`^\.substring\(\s*(\d+)\s*(?:,\s*(\d+)\s*)?\)`)
)

// joinStrings works out a script expression made of string literals joined
// with +, each of them cut with substring as often as the script likes. ok
// is false for anything else, such as a variable.
func joinStrings(expr string) (string, bool) {
	var out strings.Builder
	rest := strings.TrimSpace(expr)
	for rest != "" {
		m := literalPattern.FindStringSubmatchIndex(rest)
		if m == nil {
			return "", false
		}
		var s string
		if m[2] >= 0 {
			s = rest[m[2]:m[3]]
		} else {
			s = rest[m[4]:m[5]]
		}
		rest = rest[m[1]:]
		for {
			c := substringPattern.FindStringSubmatch(rest)
			if c == nil {
				break
			}
			rest = rest[len(c[0]):]
			from, _ := strconv.Atoi(c[1])
			to := len(s)
			if c[2] != "" {
				to, _ = strconv.Atoi(c[2])
			}
			from, to = min(from, len(s)), min(to, len(s))
			if from > to {
				from, to = to, from
			}
			s = s[from:to]
		}
		out.WriteString(s)
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}
		if rest[0] != '+' {
			return "", false
		}
		rest = strings.TrimSpace(rest[1:])
	}
	return out.String(), true
}

// parseSize reads a size as the page writes it, such as "761.23 MB", in
// binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s[:i]), 64)
	if err != nil {
		return 0
	}
	shift := strings.Index("BKMGT", strings.ToUpper(s[i:i+1]))
	if shift < 0 {
		return 0
	}
	return int64(math.Round(v * math.Pow(1024, float64(shift))))
}
