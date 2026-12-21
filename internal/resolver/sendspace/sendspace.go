// Package sendspace downloads Sendspace files itself. The file page names the
// file and holds its download link on the page's own button, with no captcha
// and no wait in front of it. Sendspace limits how much an address may fetch
// for free; the page says when the next download may start, and the task waits
// until then. A debrid service that carries Sendspace stays ahead of it.
//
// The page's refusals follow JDownloader's SendspaceCom plugin (GPLv3).
package sendspace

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
const ResolverID = "sendspace"

// prio puts the client below every debrid service, as the other free clients of
// our own.
const prio = 42

// DefaultSite is where Sendspace's file pages answer.
const DefaultSite = "https://www.sendspace.com"

const site = "sendspace.com"

// maxAnswer caps how much of a page is read. A file page is about 60 KB.
const maxAnswer = 2 << 20

// hourlyWait is how long a free download waits once the address has had its
// 300 MB of the hour.
const hourlyWait = time.Hour

var idPattern = regexp.MustCompile(`^[a-z0-9]+$`)

// fileID is the id of a Sendspace file link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "file" {
		return ""
	}
	id := strings.ToLower(parts[1])
	if !idPattern.MatchString(id) {
		return ""
	}
	return id
}

// Normalize writes a Sendspace file link as
// https://www.sendspace.com/file/ID. It reports false for anything else, a
// folder link included.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://www." + site + "/file/" + id, true
}

// Resolver claims Sendspace file links and answers what is behind them.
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

// Resolve says what to fetch without asking Sendspace, over the one
// connection a free download gets. The backend reads the file page when the
// download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("sendspace: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the file page of each link for its name, size and whether it
// is still there. A link that is no Sendspace file and a page that could not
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

// Client reads Sendspace's file pages.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient reads pages at site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	namePattern     = regexp.MustCompile(`<h2 class="bgray"><b>([^<]+)</b></h2>`)
	sizePattern     = regexp.MustCompile(`<b>File Size:</b>\s*([^<]+?)\s*</div>`)
	gonePattern     = regexp.MustCompile(`the file you requested is not available|>The file is not currently available`)
	passwordPattern = regexp.MustCompile(`name="filepassword"`)
	linkPattern     = regexp.MustCompile(`<a id="download_button"[^>]*href="(https?://[^"]+)"`)
	dailyPattern    = regexp.MustCompile(`You have reached your daily download limit.*?again in\s*(\d+)h\s*(\d+)m`)
	hourlyPattern   = regexp.MustCompile(`has reached the 300MB hourly download`)
)

// filePage is what a file page says.
type filePage struct {
	name string
	size int64
	body string
	at   string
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
		return filePage{}, hoster.Gone("sendspace")
	case resp.StatusCode != http.StatusOK:
		return filePage{}, fmt.Errorf("sendspace: the file page answered %d", resp.StatusCode)
	}
	p := filePage{body: body, at: resp.Request.URL.String()}
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = parseSize(m[1])
	}
	return p, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the file page and returns the download link on its button.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("sendspace: %s is not a link to a file", raw)
	}
	p, err := c.page(ctx, id)
	if err != nil {
		return hoster.Link{}, err
	}
	if m := dailyPattern.FindStringSubmatch(p.body); m != nil {
		h, _ := strconv.Atoi(m[1])
		mins, _ := strconv.Atoi(m[2])
		// A minute more, so the next try does not come a few seconds early.
		wait := time.Duration(h)*time.Hour + time.Duration(mins+1)*time.Minute
		return hoster.Link{}, &hoster.WaitError{Wait: wait, Why: "Sendspace's daily limit for free downloads is reached", Reason: core.ReasonLimit}
	}
	switch {
	case hourlyPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.WaitError{Wait: hourlyWait, Why: "Sendspace allows 300 MB of free downloads an hour", Reason: core.ReasonLimit}
	case passwordPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "sendspace: the file is locked with a password, which KnightLoader cannot enter at Sendspace"}
	}
	m := linkPattern.FindStringSubmatch(p.body)
	if m == nil {
		return hoster.Link{}, errors.New("sendspace: the file page holds no download link")
	}
	return hoster.Link{URL: html.UnescapeString(m[1]), Conns: 1, Name: p.name, Size: p.size,
		Headers: map[string]string{"Referer": p.at}}, nil
}

// parseSize reads a size as the page writes it, such as "5.45MB", in binary
// units. 0 is a size it could not read.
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
