package buzzheavier

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where BuzzHeavier's file pages answer.
const DefaultSite = "https://" + Site

const maxPage = 2 << 20

// busyWait is the pause after BuzzHeavier answered that it gets too many
// requests from the address.
const busyWait = 10 * time.Minute

var (
	errGone   = hoster.Gone("buzzheavier")
	errFolder = &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "buzzheavier: the link is a folder, which KnightLoader does not open"}
)

// Client reads BuzzHeavier's file pages and asks for the download address.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	// The page offers a second link to a slower server, marked alt=true.
	downloadPattern = regexp.MustCompile(`hx-get="(/[A-Za-z0-9]+/download[^"]*)"`)
	namePattern     = regexp.MustCompile(`(?s)class="[^"]*\bfile-name\b[^"]*"[^>]*>([^<]+)<`)
	titlePattern    = regexp.MustCompile(`(?is)<title>([^<]+)</title>`)
	folderPattern   = regexp.MustCompile(`<tbody\b[^>]*\bid="tbody"`)
)

// page is what a file page offers for the download.
type page struct {
	url      string
	name     string
	download string
}

func (c *Client) page(ctx context.Context, hc *http.Client, id string) (page, error) {
	p := page{url: c.site + "/" + id}
	body, status, err := get(ctx, hc, p.url)
	switch {
	case err != nil:
		return p, err
	case status == http.StatusNotFound:
		return p, errGone
	case status == http.StatusTooManyRequests:
		return p, busy()
	case status != http.StatusOK:
		return p, fmt.Errorf("buzzheavier: the file page answered %d", status)
	}
	if m := namePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	} else if m := titlePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	for _, m := range downloadPattern.FindAllStringSubmatch(body, -1) {
		d := html.UnescapeString(m[1])
		if p.download == "" || strings.Contains(p.download, "alt=true") && !strings.Contains(d, "alt=true") {
			p.download = d
		}
	}
	if p.download == "" {
		if folderPattern.MatchString(body) {
			return p, errFolder
		}
		return p, errors.New("buzzheavier: the file page has no download link")
	}
	return p, nil
}

func busy() error {
	return &hoster.WaitError{Wait: busyWait, Why: "BuzzHeavier gets too many requests from this address", Reason: core.ReasonLimit}
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the file's page and sends its download link the way the
// page's htmx does. The answer names the file's address in HX-Redirect.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("buzzheavier: %s is not a link to a file", raw)
	}
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	p, err := c.page(ctx, &hc, id)
	if err != nil {
		return hoster.Link{}, err
	}
	at, err := url.Parse(p.url)
	if err == nil {
		at, err = at.Parse(p.download)
	}
	if err != nil {
		return hoster.Link{}, fmt.Errorf("buzzheavier: the download link goes nowhere: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
	if err != nil {
		return hoster.Link{}, err
	}
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Current-URL", p.url)
	req.Header.Set("Referer", p.url)
	direct := hc
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := direct.Do(req)
	if err != nil {
		return hoster.Link{}, err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return hoster.Link{}, busy()
	}
	to := resp.Header.Get("HX-Redirect")
	if to == "" {
		to = resp.Header.Get("Location")
	}
	file, err := at.Parse(to)
	if to == "" || err != nil || (file.Scheme != "http" && file.Scheme != "https") {
		return hoster.Link{}, fmt.Errorf("buzzheavier: the download link answered %d without the file's address", resp.StatusCode)
	}
	l := hoster.Link{URL: file.String(), Name: p.name, Headers: map[string]string{"Referer": p.url}}
	var cookies []string
	for _, ck := range jar.Cookies(file) {
		cookies = append(cookies, ck.Name+"="+ck.Value)
	}
	if len(cookies) > 0 {
		l.Headers["Cookie"] = strings.Join(cookies, "; ")
	}
	return l, nil
}

func get(ctx context.Context, hc *http.Client, target string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return string(b), resp.StatusCode, err
}
