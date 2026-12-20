package moddb

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where ModDB's pages answer.
const DefaultSite = "https://www.moddb.com"

// maxPage caps how much of a page is read. A file page with its comments is
// about 150 KB.
const maxPage = 2 << 20

var (
	namePattern   = regexp.MustCompile(`(?s)<h5>Filename</h5>\s*<span class="summary">\s*([^<]+?)\s*</span>`)
	sizePattern   = regexp.MustCompile(`(?s)<h5>Size</h5>\s*<span class="summary">[^<(]*\(([0-9,]+) bytes\)`)
	startLink     = regexp.MustCompile(`href="/downloads/start/([0-9]+)"`)
	mirrorPattern = regexp.MustCompile(`<a href="(/downloads/mirror/[0-9]+/[0-9]+/[0-9a-f]+)/?">download ([^<]+)</a>`)
)

// Client reads ModDB's file pages and follows their mirror links.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// file is what a page says about a file: its name, its size where the file
// page gives one, and the start page's id or its mirror link.
type file struct {
	name   string
	size   int64
	start  string
	mirror string
}

func (c *Client) read(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, hoster.Gone("moddb")
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("moddb: %s answered %d", path, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPage))
}

// page reads a file's page.
func (c *Client) page(ctx context.Context, path string) (file, error) {
	b, err := c.read(ctx, path)
	if err != nil {
		return file{}, err
	}
	name, start := namePattern.FindSubmatch(b), startLink.FindSubmatch(b)
	if name == nil || start == nil {
		return file{}, errors.New("moddb: the file page has no download, it may not be a file's page")
	}
	f := file{name: html.UnescapeString(string(name[1])), start: string(start[1])}
	if m := sizePattern.FindSubmatch(b); m != nil {
		f.size, _ = strconv.ParseInt(strings.ReplaceAll(string(m[1]), ",", ""), 10, 64)
	}
	return f, nil
}

// startPage reads the page that starts a file's download, which links the
// mirror ModDB picked for the visit.
func (c *Client) startPage(ctx context.Context, id string) (file, error) {
	b, err := c.read(ctx, "/downloads/start/"+id)
	if err != nil {
		return file{}, err
	}
	m := mirrorPattern.FindSubmatch(b)
	if m == nil {
		return file{}, errors.New("moddb: the download page links no mirror")
	}
	return file{name: html.UnescapeString(strings.TrimSpace(string(m[2]))), start: id, mirror: string(m[1])}, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock follows a file's mirror link to where it redirects, which is the
// file on the mirror, signed for a while.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("moddb: %s is not a link to a file", raw)
	}
	var f file
	if l.page != "" {
		var err error
		if f, err = c.page(ctx, l.page); err != nil {
			return hoster.Link{}, err
		}
		l.start = f.start
	}
	mirror, err := c.startPage(ctx, l.start)
	if err != nil {
		return hoster.Link{}, err
	}
	if f.name == "" {
		f.name = mirror.name
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+mirror.mirror, nil)
	if err != nil {
		return hoster.Link{}, err
	}
	hc := *c.hc
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return hoster.Link{}, err
	}
	resp.Body.Close()
	to, err := resp.Location()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return hoster.Link{}, hoster.Gone("moddb")
	case resp.StatusCode/100 != 3 || err != nil:
		return hoster.Link{}, fmt.Errorf("moddb: the mirror link answered %d instead of sending on to the file", resp.StatusCode)
	}
	return hoster.Link{URL: to.String(), Name: f.name, Size: f.size}, nil
}
