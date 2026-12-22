// Package jumploads downloads Jumploads files for free itself. The file page
// names the file and carries the free download link, which the site's own
// script opens once its countdown is over. The download server does not check
// that countdown, and it serves a free download over one connection without
// resuming. A debrid service that carries Jumploads stays ahead of it.
//
// The link forms, the old goloady.com domain and the page's refusals follow
// JDownloader's JumploadsCom plugin (GPLv3).
package jumploads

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
const ResolverID = "jumploads"

// prio puts the client below every debrid service (43 and up), as the other
// free clients of our own.
const prio = 42

// DefaultSite is where Jumploads' file pages answer.
const DefaultSite = "https://www.jumploads.com"

const site = "jumploads.com"

// maxAnswer caps how much of a page is read. A file page is about 20 KB.
const maxAnswer = 2 << 20

const (
	// limitWait is how long a free download waits once the address has had
	// its one free file of the day.
	limitWait = 6 * time.Hour
	// serverWait is how long a free download waits for a download server
	// that is down.
	serverWait = 30 * time.Minute
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// fileID is the id of a Jumploads file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 || parts[0] != "file" || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes a Jumploads file link of either domain as
// https://www.jumploads.com/file/ID. It reports false for anything else, a
// folder link included.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://www." + site + "/file/" + id, true
}

// Resolver claims Jumploads file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{site} }

func (Resolver) Match(raw string) bool { return fileID(raw) != "" }

// Resolve says what to fetch without asking Jumploads, over the one
// connection a free download gets. The backend reads the file page when the
// download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("jumploads: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the file page of each link for its name, size and whether it
// is still there. A link that is no Jumploads file and a page that could not
// be read get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	asked := false
	for i, raw := range urls {
		id := fileID(raw)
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

// Client reads Jumploads' file pages.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient reads pages at site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	namePattern     = regexp.MustCompile(`class="[^"]*\bfilename\b[^"]*"[^>]*>([^<]+)</h2>`)
	sizePattern     = regexp.MustCompile(`class="[^"]*\bfilesize\b[^"]*"[^>]*>([^<]+)</h2>`)
	gonePattern     = regexp.MustCompile(`>\s*The file you are trying to download is no longer available`)
	privatePattern  = regexp.MustCompile(`>\s*Content you have requested is Private`)
	passwordPattern = regexp.MustCompile(`class="passwordLockedFile"`)
	premiumPattern  = regexp.MustCompile(`>\s*(?:This link is for premium only user|This link only for premium user|Max Filesize Limit Reached|As a Free user you can download file up[^<]*)`)
	freeLinkPattern = regexp.MustCompile(`<a [^>]*class="[^"]*\bstart-free-download\b[^"]*"[^>]*href="(https?://[^"]+)"`)
	serverPattern   = regexp.MustCompile(`class="free-downloader[^"]*"[^>]*data-srv="([^"]*)"`)
	tokenPattern    = regexp.MustCompile(`class="free-downloader[^"]*"[^>]*data-dl="([^"]+)"`)
	keyPattern      = regexp.MustCompile(`class="free-downloader[^"]*"[^>]*data-dlk="([^"]+)"`)
)

// filePage is what a file page says.
type filePage struct {
	name string
	size int64
	body string
}

func (c *Client) page(ctx context.Context, id string) (filePage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/file/"+id, nil)
	if err != nil {
		return filePage{}, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return filePage{}, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return filePage{}, err
	}
	body := string(b)
	switch {
	case resp.StatusCode == http.StatusNotFound || gonePattern.MatchString(body):
		return filePage{}, hoster.Gone("jumploads")
	case resp.StatusCode != http.StatusOK:
		return filePage{}, fmt.Errorf("jumploads: the file page answered %d", resp.StatusCode)
	}
	p := filePage{body: body}
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = parseSize(html.UnescapeString(m[1]))
	}
	return p, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the file page and returns the free download link it carries.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("jumploads: %s is not a link to a file", raw)
	}
	p, err := c.page(ctx, id)
	if err != nil {
		return hoster.Link{}, err
	}
	switch {
	case privatePattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "jumploads: the file is private, so only its owner can download it"}
	case passwordPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "jumploads: the file is locked with a password, which KnightLoader cannot enter at Jumploads"}
	case premiumPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "jumploads: Jumploads keeps this file for premium accounts"}
	}
	direct, err := freeLink(p.body)
	if err != nil {
		return hoster.Link{}, err
	}
	return hoster.Link{URL: direct, Conns: 1, Name: p.name, Size: p.size,
		Headers: map[string]string{"Referer": "https://www." + site + "/file/" + id}}, nil
}

// freeLink is the free download link of a file page: the one the page hands
// its script, or the one the script would put together from the server and
// the token.
func freeLink(body string) (string, error) {
	var server string
	if m := serverPattern.FindStringSubmatch(body); m != nil {
		server, _ = url.QueryUnescape(m[1])
	}
	switch server {
	case "dlreached":
		return "", &hoster.WaitError{Wait: limitWait, Why: "Jumploads allows one free download a day", Reason: core.ReasonLimit}
	case "serverblocked":
		return "", &hoster.WaitError{Wait: serverWait, Why: "Jumploads' download server is down for maintenance", Reason: core.ReasonUnavailable}
	}
	if m := freeLinkPattern.FindStringSubmatch(body); m != nil {
		return html.UnescapeString(m[1]), nil
	}
	token, key := tokenPattern.FindStringSubmatch(body), keyPattern.FindStringSubmatch(body)
	if !strings.HasPrefix(server, "http") || token == nil || key == nil {
		return "", errors.New("jumploads: the file page holds no free download link")
	}
	return strings.TrimSuffix(server, "/") + "/dll/" + key[1] + "/" + token[1], nil
}

// parseSize reads a size as the page writes it, such as "3.1 MB" or
// "993.87 Kb", in binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s[:i]), 64)
	if err != nil {
		return 0
	}
	shift := strings.Index("BKMGT", strings.ToUpper(strings.TrimSpace(s[i:]) + "B")[:1])
	if shift < 0 {
		return 0
	}
	return int64(math.Round(v * math.Pow(1024, float64(shift))))
}
