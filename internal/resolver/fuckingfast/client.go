package fuckingfast

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where FuckingFast's file pages answer.
const DefaultSite = "https://" + Site

const maxPage = 2 << 20

// limitWait is the pause after FuckingFast said the address went over its
// rate limit, which Hydra's client calls a matter of a few minutes.
const limitWait = 5 * time.Minute

var errGone = hoster.Gone("fuckingfast")

// Client reads FuckingFast's file pages and asks for the download address.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	goPattern     = regexp.MustCompile(`hx-post="(/f/[A-Za-z0-9]+/go)"`)
	scriptPattern = regexp.MustCompile(`window\.open\("(https?://[^"]+)"`)
	metaPattern   = regexp.MustCompile(`(?i)<meta\s+name="title"\s+content="([^"]+)"`)
	titlePattern  = regexp.MustCompile(`(?is)<title>([^<]+)</title>`)
	sizePattern   = regexp.MustCompile(`>\s*Size: ([^<|]+?)\s*\|\s*Downloads:\s*\d+\s*<`)
	gonePattern   = regexp.MustCompile(`File Not Found Or Deleted`)
	limitPattern  = regexp.MustCompile(`(?i)rate limit`)
)

// page is what a file page offers for the download: the path its button
// posts to, or on the older page the link its script opens.
type page struct {
	url    string
	name   string
	size   int64
	post   string
	direct string
}

func (c *Client) page(ctx context.Context, hc *http.Client, id string) (page, error) {
	p := page{url: c.site + "/" + id}
	body, status, err := get(ctx, hc, p.url)
	switch {
	case err != nil:
		return p, err
	case status == http.StatusNotFound || gonePattern.MatchString(body):
		return p, errGone
	case status == http.StatusTooManyRequests:
		return p, limited()
	case status != http.StatusOK:
		return p, fmt.Errorf("fuckingfast: the file page answered %d", status)
	}
	if m := metaPattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	} else if m := titlePattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := sizePattern.FindStringSubmatch(body); m != nil {
		p.size = parseSize(m[1])
	}
	if m := goPattern.FindStringSubmatch(body); m != nil {
		p.post = m[1]
	} else if m := scriptPattern.FindStringSubmatch(body); m != nil {
		p.direct = m[1]
	} else if limitPattern.MatchString(body) {
		return p, limited()
	} else {
		return p, errors.New("fuckingfast: the file page has no download button")
	}
	return p, nil
}

func limited() error {
	return &hoster.WaitError{Wait: limitWait, Why: "FuckingFast's rate limit for this address is reached", Reason: core.ReasonLimit}
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the file's page and posts back to it as its download button
// does. The answer names the file's address in HX-Redirect.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("fuckingfast: %s is not a link to a file", raw)
	}
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	p, err := c.page(ctx, &hc, id)
	if err != nil {
		return hoster.Link{}, err
	}
	l := hoster.Link{URL: p.direct, Name: nameOf(p, raw), Size: p.size, Headers: map[string]string{"Referer": p.url}}
	if p.post != "" {
		if l.URL, err = c.button(ctx, &hc, p); err != nil {
			return hoster.Link{}, err
		}
	}
	if u, err := url.Parse(l.URL); err == nil {
		var cookies []string
		for _, ck := range jar.Cookies(u) {
			cookies = append(cookies, ck.Name+"="+ck.Value)
		}
		if len(cookies) > 0 {
			l.Headers["Cookie"] = strings.Join(cookies, "; ")
		}
	}
	return l, nil
}

// button posts the page's download button and returns the address its
// answer names.
func (c *Client) button(ctx context.Context, hc *http.Client, p page) (string, error) {
	at, err := url.Parse(p.url)
	if err == nil {
		at, err = at.Parse(p.post)
	}
	if err != nil {
		return "", fmt.Errorf("fuckingfast: the download button goes nowhere: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at.String(), http.NoBody)
	if err != nil {
		return "", err
	}
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Current-URL", p.url)
	req.Header.Set("Referer", p.url)
	direct := *hc
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := direct.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return "", limited()
	}
	to := resp.Header.Get("HX-Redirect")
	file, err := at.Parse(to)
	if to == "" || err != nil || (file.Scheme != "http" && file.Scheme != "https") {
		return "", fmt.Errorf("fuckingfast: the download button answered %d without the file's address", resp.StatusCode)
	}
	return file.String(), nil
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

// parseSize reads a size as the page writes it, such as "476.84 MB", in
// binary units. 0 is a size it could not read.
func parseSize(s string) int64 {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, unicode.IsLetter)
	if i < 0 {
		i = len(s)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s[:i]), ",", ""), 64)
	if err != nil {
		return 0
	}
	shift := 0
	switch strings.ToUpper(strings.TrimSpace(s[i:])) {
	case "", "B", "BYTES":
	case "KB":
		shift = 1
	case "MB":
		shift = 2
	case "GB":
		shift = 3
	case "TB":
		shift = 4
	default:
		return 0
	}
	return int64(math.Round(v * math.Pow(1024, float64(shift))))
}
