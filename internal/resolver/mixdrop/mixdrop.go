// Package mixdrop downloads Mixdrop files itself. The file page names the file,
// and its download page trades a reCAPTCHA token for a ticket that holds the
// link to the video server. The site moves between many domains, so every link
// is asked at mixdrop.ag, which sends it on to wherever the site lives now. A
// debrid service that carries Mixdrop stays ahead of it.
//
// The link forms and the ticket follow JDownloader's MixdropCo plugin
// (GPLv3).
package mixdrop

import (
	"context"
	"encoding/json"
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
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "mixdrop"

// prio puts the client below every debrid service, as the other free clients of
// our own.
const prio = 42

// DefaultSite is where Mixdrop's file pages answer.
const DefaultSite = "https://mixdrop.ag"

const site = "mixdrop.ag"

// maxAnswer caps how much of a page is read. A download page is about 80 KB.
const maxAnswer = 2 << 20

// maxCaptchaTries is how often one unlock asks for the captcha again after
// the site turned an answer down.
const maxCaptchaTries = 3

// refusedWait is the pause after a ticket refused for a reason other than
// the captcha.
const refusedWait = 10 * time.Minute

var idPattern = regexp.MustCompile(`^[a-z0-9]+$`)

// fileID is the id of a Mixdrop file or embed link, "" for anything else.
func fileID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 || (parts[0] != "f" && parts[0] != "e" && parts[0] != "emb") || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes a Mixdrop file or embed link of any domain as
// https://mixdrop.ag/f/ID. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := fileID(raw)
	if id == "" {
		return "", false
	}
	return "https://" + site + "/f/" + id, true
}

// Resolver claims Mixdrop file links and answers what is behind them.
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

// Resolve says what to fetch without asking Mixdrop, over the one connection
// its video servers give a free download. The backend asks for the ticket
// when the download starts.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("mixdrop: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}

// InspectPause spaces the page reads of one Inspect, so a long paste does not
// look like a crawler to the site. Tests shorten it.
var InspectPause = 500 * time.Millisecond

// Inspect reads the file page of each link for its name, size and whether it
// is still there. A link that is no Mixdrop file and a page that could not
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
		body, _, err := r.Client.get(ctx, r.Client.hc, r.Client.site+"/f/"+id)
		switch {
		case hoster.IsGone(err):
			out[i] = resolver.LinkInfo{Availability: core.AvailOffline}
		case err == nil:
			name, size := nameAndSize(body)
			out[i] = resolver.LinkInfo{Availability: core.AvailOnline, Name: name, Size: size}
		}
	}
	return out
}

// Client reads Mixdrop's pages and asks for its tickets.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient reads pages at site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

var (
	namePattern   = regexp.MustCompile(`<b title="([^"]*)">[^<]*</b>\s*([^<]*?)\s*</div>`)
	gonePattern   = regexp.MustCompile(`<h2>WE ARE SORRY</h2>|<title>MixDrop - File not found</title>`)
	csrfPattern   = regexp.MustCompile(`<meta name="csrf" content="([^"]+)"`)
	scriptPattern = regexp.MustCompile(`<script src="(/js/script\.[^"]*\.min\.js[^"]*)"`)
	cfKeyPattern  = regexp.MustCompile(`data-cf-key="([^"]+)"`)
	// The script hands execute the key and the action the token is made for.
	executePattern = regexp.MustCompile(`grecaptcha\.execute\('([^']+)',\{action:'([^']+)'\}`)
)

func nameAndSize(body string) (string, int64) {
	m := namePattern.FindStringSubmatch(body)
	if m == nil {
		return "", 0
	}
	return strings.TrimSpace(html.UnescapeString(m[1])), parseSize(m[2])
}

// get reads target with hc and returns the page with the address the
// redirects ended at. A page that says the file is not there is Gone.
func (c *Client) get(ctx context.Context, hc *http.Client, target string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return "", "", err
	}
	body := string(b)
	switch {
	case resp.StatusCode == http.StatusNotFound || gonePattern.MatchString(body):
		return "", "", hoster.Gone("mixdrop")
	case resp.StatusCode != http.StatusOK:
		return "", "", fmt.Errorf("mixdrop: %s answered %d", resp.Request.URL.Path, resp.StatusCode)
	}
	return body, resp.Request.URL.String(), nil
}

// downloadPage is what the download page offers for the ticket.
type downloadPage struct {
	csrf  string
	cfKey string
}

// captcha is the check the page's script runs before it asks for a ticket:
// the score-based reCAPTCHA it executes, or else the Turnstile the download
// button names.
func (p downloadPage) captcha(script, pageURL string) hoster.Captcha {
	if m := executePattern.FindStringSubmatch(script); m != nil {
		return hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: m[1], Action: m[2], PageURL: pageURL}
	}
	return hoster.Captcha{Kind: hoster.Turnstile, SiteKey: p.cfKey, PageURL: pageURL}
}

var _ hoster.AskingUnlocker = (*Client)(nil)

// Unlock is UnlockAsking with nobody to answer the captcha.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	return c.UnlockAsking(ctx, raw, password, func(context.Context, hoster.Captcha) (string, error) {
		return "", hoster.ErrNoAnswer
	})
}

// UnlockAsking reads the file's download page, has ask answer the captcha
// its script runs and trades the answer for a ticket, which holds the link.
// A refused answer is asked for again on a fresh page.
func (c *Client) UnlockAsking(ctx context.Context, raw, _ string, ask func(context.Context, hoster.Captcha) (string, error)) (hoster.Link, error) {
	id := fileID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("mixdrop: %s is not a link to a file", raw)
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
	return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: "mixdrop: the answer to the captcha was not accepted"}
}

// ticket is the download page's answer to a ticket request.
type ticket struct {
	URL string `json:"url"`
	Msg string `json:"msg"`
}

// unlockOnce goes through the pages once. refused is an answer to the
// captcha the site did not take.
func (c *Client) unlockOnce(ctx context.Context, hc *http.Client, id string, ask func(context.Context, hoster.Captcha) (string, error)) (l hoster.Link, refused bool, err error) {
	file, at, err := c.get(ctx, hc, c.site+"/f/"+id)
	if err != nil {
		return l, false, err
	}
	name, size := nameAndSize(file)
	u, err := url.Parse(at)
	if err != nil {
		return l, false, err
	}
	u.RawQuery = "download"
	at = u.String()
	body, _, err := c.get(ctx, hc, at)
	if err != nil {
		return l, false, err
	}
	var p downloadPage
	if m := csrfPattern.FindStringSubmatch(body); m != nil {
		p.csrf = m[1]
	}
	if m := cfKeyPattern.FindStringSubmatch(body); m != nil {
		p.cfKey = m[1]
	}
	m := scriptPattern.FindStringSubmatch(body)
	if p.csrf == "" || m == nil {
		return l, false, errors.New("mixdrop: the download page has changed and offers no ticket")
	}
	src, err := u.Parse(html.UnescapeString(m[1]))
	if err != nil {
		return l, false, err
	}
	script, _, err := c.get(ctx, hc, src.String())
	if err != nil {
		return l, false, err
	}
	ch := p.captcha(script, at)
	if ch.SiteKey == "" {
		return l, false, errors.New("mixdrop: the download page names no captcha to answer")
	}
	answer, err := ask(ctx, ch)
	if err != nil {
		return l, false, fmt.Errorf("mixdrop: %w", err)
	}
	form := url.Values{"a": {"genticket"}, "csrf": {p.csrf}, "token": {answer}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at, strings.NewReader(form.Encode()))
	if err != nil {
		return l, false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", at)
	resp, err := hc.Do(req)
	if err != nil {
		return l, false, err
	}
	defer resp.Body.Close()
	var t ticket
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&t); err != nil {
		return l, false, fmt.Errorf("mixdrop: the ticket came back %d in a shape it does not use", resp.StatusCode)
	}
	msg := strings.ToLower(t.Msg)
	switch {
	case t.URL != "":
		return hoster.Link{URL: absolute(t.URL), Conns: 1, Name: name, Size: size, Headers: map[string]string{"Referer": at}}, false, nil
	case strings.Contains(msg, "captcha"):
		return l, true, nil
	case strings.Contains(msg, "file not found"):
		return l, false, hoster.Gone("mixdrop")
	}
	why := "Mixdrop gave no download link"
	if t.Msg != "" {
		why = "Mixdrop turned the download down (" + t.Msg + ")"
	}
	return l, false, &hoster.WaitError{Wait: refusedWait, Why: why, Reason: core.ReasonUnavailable}
}

// absolute gives a link the ticket writes without a scheme, as //host/path,
// the https the site runs on.
func absolute(link string) string {
	if strings.HasPrefix(link, "//") {
		return "https:" + link
	}
	return link
}

// parseSize reads a size as the page writes it, such as "993.22 MB", in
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
