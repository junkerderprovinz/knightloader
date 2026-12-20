// Package fourshared downloads 4shared files itself, so they need no
// JDownloader. The file page names the file and holds its download link for
// a free download behind a short countdown, with no captcha in front of it.
// A debrid service that carries 4shared stays ahead of it.
//
// The page's refusals follow JDownloader's FourSharedCom plugin (GPLv3).
package fourshared

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "fourshared"

// Site is 4shared's main domain.
const Site = "4shared.com"

// prio puts the client below every debrid service and a login in
// JDownloader, and above JDownloader's own free mode, as the other free
// clients of our own.
const prio = 42

// DefaultSite is where 4shared's file pages answer.
const DefaultSite = "https://www.4shared.com"

// maxAnswer caps how much of a page is read. A file page is about 80 KB.
const maxAnswer = 2 << 20

// limitWait is how long a free download waits once the address has used up
// its free traffic, as the page does not say for how long.
const limitWait = time.Hour

// countdown is the wait before a free download when the page names none,
// the one JDownloader falls back to.
const countdown = 20 * time.Second

// kinds are the path words 4shared files a link under by the file's type.
var kinds = map[string]bool{
	"download": true, "get": true, "file": true, "document": true, "embed": true, "photo": true, "video": true,
	"audio": true, "mp3": true, "office": true, "rar": true, "zip": true, "archive": true, "music": true, "mobile": true,
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// fileID is the id of a 4shared file link, "" for anything else. The links
// of the old numeric ids stay with JDownloader.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) > 0 && parts[0] == "account" {
		parts = parts[1:]
	}
	if len(parts) < 2 || !kinds[parts[0]] || !idPattern.MatchString(parts[1]) {
		return ""
	}
	if _, err := strconv.ParseUint(parts[1], 10, 64); err == nil {
		return ""
	}
	return parts[1]
}

// Normalize writes a 4shared file link as https://www.4shared.com/file/ID,
// whatever type the link filed the file under. It reports false for anything
// else, a folder link included.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://www." + Site + "/file/" + id, true
}

// Resolver claims 4shared file links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (Resolver) Match(raw string) bool { return fileID(raw) != "" }

// Resolve says what to fetch without asking 4shared. The backend reads the
// file page when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("4shared: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the file page of each link for its name, size and whether it
// is still there. A link that is no 4shared file and a page that could not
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

// Client reads 4shared's file pages.
type Client struct {
	hc   *http.Client
	site string

	// Sleep sits out the countdown before a free download.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient reads pages at site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), Sleep: hoster.Sleep}
}

var (
	namePattern     = regexp.MustCompile(`<input type="hidden" class="jsFileName" value="([^"]+)"`)
	sizePattern     = regexp.MustCompile(`<b>Size</b>\s*([\d.,]+)\s*([KMGT]?B)\b`)
	gonePattern     = regexp.MustCompile(`The file link that you requested is not valid|This file is no longer available because|This file was deleted\.<`)
	passwordPattern = regexp.MustCompile(`enter a password to access`)
	loginPattern    = regexp.MustCompile(`0759nousr|>You should log in to download this|In order to download files bigger that \d+MB you need to login`)
	limitPattern    = regexp.MustCompile(`id="jsFreeUserTrafficLimitExceeded" value="true"|>The download limit has been reached`)
	linkPattern     = regexp.MustCompile(`id="jsDirectDownloadLink" value="(https?://[^"]+)"`)
	waitPattern     = regexp.MustCompile(`id="jsSecondsLeft" value="(\d+)"`)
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
	// The refusals are matched in English, which the page needs asking for.
	req.AddCookie(&http.Cookie{Name: "4langcookie", Value: "en"})
	req.Header.Set("Accept-Language", "en")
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
		return filePage{}, hoster.Gone("4shared")
	case resp.StatusCode != http.StatusOK:
		return filePage{}, fmt.Errorf("4shared: the file page answered %d", resp.StatusCode)
	}
	p := filePage{body: body, at: resp.Request.URL.String()}
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = xfs.ParseSize(m[1], m[2])
	}
	return p, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the file page, sits out its countdown and returns the
// download link the page holds for a free download.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("4shared: %s is not a link to a file", raw)
	}
	p, err := c.page(ctx, id)
	if err != nil {
		return hoster.Link{}, err
	}
	m := linkPattern.FindStringSubmatch(p.body)
	switch {
	case limitPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.WaitError{Wait: limitWait, Why: "4shared's free traffic for this address is used up", Reason: core.ReasonLimit}
	case passwordPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "4shared: the file is locked with a password, which KnightLoader cannot enter at 4shared"}
	case m == nil && loginPattern.MatchString(p.body):
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "4shared: the file downloads for signed-in users only, and KnightLoader has no 4shared login"}
	case m == nil:
		return hoster.Link{}, errors.New("4shared: the file page holds no download link")
	}
	wait := countdown
	if w := waitPattern.FindStringSubmatch(p.body); w != nil {
		s, _ := strconv.Atoi(w[1])
		wait = time.Duration(s) * time.Second
	}
	if err := c.Sleep(ctx, wait); err != nil {
		return hoster.Link{}, err
	}
	return hoster.Link{URL: html.UnescapeString(m[1]), Name: p.name, Size: p.size,
		Headers: map[string]string{"Referer": p.at}}, nil
}
