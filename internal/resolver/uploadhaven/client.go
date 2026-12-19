package uploadhaven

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

// DefaultSite is where UploadHaven's file pages answer.
const DefaultSite = "https://" + Site

// maxPage caps how much of a page is read. A file page is some 780 KB, most
// of it inlined style and script.
const maxPage = 4 << 20

// maxCaptchaTries is how often one unlock asks for the Turnstile check again
// after the site turned an answer down.
const maxCaptchaTries = 3

const (
	// slack is added to the page's countdown, as the countdown runs in the
	// page before its button sends the form.
	slack = 2 * time.Second
	// maxCountdown is the longest countdown one unlock sits out. A longer one
	// is the pause between free downloads, which the task waits out instead.
	maxCountdown = 2 * time.Minute
)

var errGone = hoster.Gone("uploadhaven")

// Client reads UploadHaven's file pages and sends the free download form.
type Client struct {
	hc   *http.Client
	site string
	// Sleep sits out the countdown before the form goes back.
	Sleep func(ctx context.Context, d time.Duration) error
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), Sleep: hoster.Sleep}
}

var (
	formPattern    = regexp.MustCompile(`(?is)<form\b([^>]*\bid="form-download"[^>]*)>(.*?)</form>`)
	inputPattern   = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	attrPattern    = regexp.MustCompile(`(?s)([\w-]+)\s*=\s*"([^"]*)"`)
	widgetPattern  = regexp.MustCompile(`(?s)<div\b[^>]*\bclass="cf-turnstile\b[^>]*>`)
	metaPattern    = regexp.MustCompile(`(?s)class="uh-file-meta">\s*<h1[^>]*>([^<]+)</h1>\s*<div class="uh-size">\s*([^<]+?)\s*<`)
	secondsPattern = regexp.MustCompile(`\blet\s+seconds\s*=\s*(\d+)\s*;`)
	gonePattern    = regexp.MustCompile(`The requested download could not be found`)
	// The answer to the form starts the download in a hidden frame.
	framePattern = regexp.MustCompile(`downloadFile"\)\.attr\("src",\s*"(https?://[^"]+)"`)
	serverLink   = regexp.MustCompile(`https?://[A-Za-z0-9-]+\.uploadhaven\.com/[^"'\s<>]+key=[^"'\s<>]+`)
)

func attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrPattern.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(m[1])] = html.UnescapeString(m[2])
	}
	return out
}

// page is what a file page offers for the free download.
type page struct {
	url       string
	name      string
	size      int64
	action    string
	fields    url.Values
	siteKey   string
	countdown time.Duration
}

func (c *Client) page(ctx context.Context, hc *http.Client, id string) (page, error) {
	p := page{url: c.site + "/download/" + id, fields: url.Values{}}
	body, at, status, err := get(ctx, hc, p.url)
	switch {
	case err != nil:
		return p, err
	// A file that is gone sends the page on to /error.
	case status == http.StatusNotFound || gonePattern.MatchString(body) || !strings.Contains(at, id):
		return p, errGone
	case status != http.StatusOK:
		return p, fmt.Errorf("uploadhaven: the file page answered %d", status)
	}
	if m := metaPattern.FindStringSubmatch(body); m != nil {
		p.name = strings.TrimSpace(html.UnescapeString(m[1]))
		p.size = parseSize(html.UnescapeString(m[2]))
	}
	form := formPattern.FindStringSubmatch(body)
	if form == nil {
		return p, errors.New("uploadhaven: the file page has no download form")
	}
	p.action = attrs(form[1])["action"]
	for _, in := range inputPattern.FindAllStringSubmatch(form[2], -1) {
		if a := attrs(in[1]); a["name"] != "" {
			p.fields.Set(a["name"], a["value"])
		}
	}
	// The free button sends its own name and value with the form.
	p.fields.Set("type", "free")
	if w := widgetPattern.FindString(form[2]); w != "" {
		p.siteKey = attrs(w)["data-sitekey"]
	}
	if m := secondsPattern.FindStringSubmatch(body); m != nil {
		n, _ := strconv.Atoi(m[1])
		p.countdown = time.Duration(n) * time.Second
	}
	return p, nil
}

var _ hoster.AskingUnlocker = (*Client)(nil)

// Unlock is UnlockAsking with nobody to answer the Turnstile check.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	return c.UnlockAsking(ctx, raw, password, func(context.Context, hoster.Captcha) (string, error) {
		return "", hoster.ErrNoAnswer
	})
}

// UnlockAsking reads the file's page, has ask answer its Turnstile check,
// sits out the countdown and sends the free form, whose answer holds the
// link. A refused answer is asked for again on a fresh page.
func (c *Client) UnlockAsking(ctx context.Context, raw, _ string, ask func(context.Context, hoster.Captcha) (string, error)) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("uploadhaven: %s is not a link to a file", raw)
	}
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	for try := 1; try <= maxCaptchaTries; try++ {
		l, refused, err := c.unlockOnce(ctx, &hc, id, ask)
		if !refused {
			return l, err
		}
	}
	return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: "uploadhaven: the answer to the captcha was not accepted"}
}

// unlockOnce goes through the page and its form once. refused is a form
// that came back instead of the link, which is how the site turns an answer
// to the captcha down.
func (c *Client) unlockOnce(ctx context.Context, hc *http.Client, id string, ask func(context.Context, hoster.Captcha) (string, error)) (l hoster.Link, refused bool, err error) {
	p, err := c.page(ctx, hc, id)
	if err != nil {
		return l, false, err
	}
	if p.countdown > maxCountdown {
		return l, false, &hoster.WaitError{Wait: p.countdown, Why: "UploadHaven makes this address wait between free downloads", Reason: core.ReasonLimit}
	}
	started := time.Now()
	if p.siteKey != "" {
		answer, err := ask(ctx, hoster.Captcha{Kind: hoster.Turnstile, SiteKey: p.siteKey, PageURL: p.url})
		if err != nil {
			return l, false, fmt.Errorf("uploadhaven: %w", err)
		}
		p.fields.Set("cf-turnstile-response", answer)
	}
	if left := p.countdown + slack - time.Since(started); left > 0 {
		if err := c.Sleep(ctx, left); err != nil {
			return l, false, err
		}
	}
	action, err := url.Parse(p.url)
	if err == nil {
		action, err = action.Parse(p.action)
	}
	if err != nil {
		return l, false, fmt.Errorf("uploadhaven: the download form goes nowhere: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, action.String(), strings.NewReader(p.fields.Encode()))
	if err != nil {
		return l, false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", p.url)
	resp, err := hc.Do(req)
	if err != nil {
		return l, false, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return l, false, err
	}
	body := string(b)
	link := ""
	if m := framePattern.FindStringSubmatch(body); m != nil {
		link = m[1]
	} else {
		link = serverLink.FindString(body)
	}
	// Only an escaped ampersand is undone: the link's query is no HTML.
	link = strings.ReplaceAll(link, "&amp;", "&")
	switch {
	case link != "":
		return hoster.Link{URL: link, Conns: maxConns, Name: p.name, Size: p.size, Headers: map[string]string{"Referer": p.url}}, false, nil
	case formPattern.MatchString(body):
		return l, true, nil
	}
	return l, false, fmt.Errorf("uploadhaven: the download form answered %d without a link", resp.StatusCode)
}

// get reads target and returns the page with the address the redirects ended
// at.
func get(ctx context.Context, hc *http.Client, target string) (string, string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", "", 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return string(b), resp.Request.URL.String(), resp.StatusCode, err
}

// parseSize reads a size as the page writes it, such as "5.16 GB", in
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
