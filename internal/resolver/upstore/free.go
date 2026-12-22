package upstore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// FreeResolverID is the routing id of the free client and its backend.
const FreeResolverID = "upstore-free"

// freePrio puts the free client below every debrid service (43 and up), which
// downloads without the captcha and the wait.
const freePrio = 42

const (
	// termsPause is how long the page waits between the steps of accepting
	// the terms, as JDownloader's plugin waits.
	termsPause = 6 * time.Second
	// tick is one step of the page's countdown, which counts seconds that
	// last a little longer than a second.
	tick = 1150 * time.Millisecond
	// dailyPause is the wait after Upstore says the address had its free
	// downloads for the day, which it does not say the end of.
	dailyPause = 3 * time.Hour
)

// errCaptchaRefused is Upstore turning the captcha's answer down.
var errCaptchaRefused = errors.New("upstore: the answer to the captcha was not accepted")

// FreeBackend downloads Upstore files for free the way its website does:
// the terms, the countdown, the hCaptcha and the link the answer brings.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{
		Name: "Upstore", Unlock: b.unlock, Reason: reason, Refused: errCaptchaRefused,
	})
	return b
}

var (
	freeFormPattern = regexp.MustCompile(`(?s)<form[^>]*id="freeLoad"[^>]*>(.*?)</form>`)
	fieldPattern    = regexp.MustCompile(`name="(\w+)" value="([^"']*)"`)
	termsTPattern   = regexp.MustCompile(`name=t\]'\)\.val\('(\d+)'`)
	termsHPattern   = regexp.MustCompile(`substr\(0,\s*10\)\s*\+\s*'([0-9a-fA-F]+)'`)
	secPattern      = regexp.MustCompile(`var sec = (\d+)`)
	countdownForm   = regexp.MustCompile(`(?s)function countDown\(\)(.*?)hcaptcha\.render`)
	siteKeyPattern  = regexp.MustCompile(`'sitekey'\s*:\s*'([^']+)'`)
	waitPattern     = regexp.MustCompile(`Please wait (\d+) minutes before downloading next file`)
	dailyPattern    = regexp.MustCompile(`(?i)limit for today|several files recently`)
)

// Where the link sits on the answer to the captcha follows JDownloader's
// plugin, as no answer could be read without solving one.
var (
	linkPattern       = regexp.MustCompile(`<div style="margin: 10px auto 20px" class="center">\s*<a href="(https?://[^"<>]+)"`)
	serverLinkPattern = regexp.MustCompile(`"(https?://d\d+\.[^/"]+/l/[^"<>]+)"`)
)

func (b *FreeBackend) unlock(ctx context.Context, _, link string, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", fmt.Errorf("upstore: %s is not a link to a file", link)
	}
	c := b.client
	id := fileIDOf(norm)
	page := c.page(id)
	// The site ties every step to its session.
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar

	body, _, err := c.get(ctx, &hc, page, "")
	if err != nil {
		return "", err
	}
	if err := pageError(body); err != nil {
		return "", err
	}
	form := freeFormPattern.FindStringSubmatch(body)
	if form == nil {
		return "", errors.New("upstore: the file page has no free download")
	}
	fields := formFields(form[1])
	h := fields.Get("h")
	if fields.Get("s") == "" || len(h) < 10 {
		return "", errors.New("upstore: the free download form lacks its keys")
	}

	if err := delay(termsPause); err != nil {
		return "", err
	}
	terms, err := b.terms(ctx, &hc, page, fields.Get("s"))
	if err != nil {
		return "", err
	}
	tm, hm := termsTPattern.FindStringSubmatch(terms), termsHPattern.FindStringSubmatch(terms)
	if tm == nil || hm == nil {
		return "", errors.New("upstore: the terms do not hand out the keys of the free download")
	}
	if err := delay(termsPause); err != nil {
		return "", err
	}
	fields.Set("t", tm[1])
	fields.Set("h", h[:10]+hm[1])
	fields.Set("free", "Slow download")
	body, err = c.post(ctx, &hc, page, fields, "")
	if err != nil {
		return "", err
	}
	if err := freeRefusal(body); err != nil {
		return "", err
	}

	sec := secPattern.FindStringSubmatch(body)
	script := countdownForm.FindStringSubmatch(body)
	key := siteKeyPattern.FindStringSubmatch(body)
	if sec == nil || script == nil || key == nil {
		return "", errors.New("upstore: the free download page has no countdown and captcha")
	}
	n, _ := strconv.Atoi(sec[1])
	if err := delay(time.Duration(n)*tick + time.Second); err != nil {
		return "", err
	}
	answer, err := ask(hoster.Captcha{Kind: hoster.HCaptcha, SiteKey: key[1], PageURL: norm})
	if err != nil {
		return "", err
	}
	fields = formFields(script[1])
	fields.Set("antispam", "spam")
	fields.Set("kpw", "spam")
	fields.Set("h-captcha-response", answer)
	fields.Set("g-recaptcha-response", answer)
	fields.Set("free", "Get download link")
	body, err = c.post(ctx, &hc, page, fields, "")
	if err != nil {
		return "", err
	}
	if m := linkPattern.FindStringSubmatch(body); m != nil {
		return m[1], nil
	}
	if m := serverLinkPattern.FindStringSubmatch(body); m != nil {
		return m[1], nil
	}
	if err := freeRefusal(body); err != nil {
		return "", err
	}
	if siteKeyPattern.MatchString(body) {
		return "", errCaptchaRefused
	}
	return "", &ownlogin.NoLinkError{Msg: "upstore: the captcha was answered without a download link"}
}

// terms fetches the terms a free download is accepted under, whose script
// holds the keys of the next step.
func (b *FreeBackend) terms(ctx context.Context, hc *http.Client, page, s string) (string, error) {
	c := b.client
	req, err := c.request(ctx, http.MethodGet, c.site+"/main/acceptterms/?"+url.Values{"s": {s}, "ajax": {"1"}}.Encode(), nil, "")
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", page)
	body, _, err := c.do(hc, req)
	return body, err
}

// freeRefusal reads why a step of a free download went no further, nil for
// no reason given.
func freeRefusal(body string) error {
	if m := waitPattern.FindStringSubmatch(body); m != nil {
		n, _ := strconv.Atoi(m[1])
		return &ownlogin.PauseError{Wait: time.Duration(n) * time.Minute,
			Msg: fmt.Sprintf("upstore: Upstore makes this address wait %d minutes before the next free download", n)}
	}
	if dailyPattern.MatchString(body) {
		return &ownlogin.PauseError{Wait: dailyPause, Msg: "upstore: Upstore says this address had its free downloads for today"}
	}
	return pageError(body)
}

func formFields(s string) url.Values {
	out := url.Values{}
	for _, m := range fieldPattern.FindAllStringSubmatch(s, -1) {
		out.Set(m[1], m[2])
	}
	return out
}

// FreeResolver claims every Upstore file link for a free download.
type FreeResolver struct{}

var _ resolver.Resolver = FreeResolver{}

func (FreeResolver) Info() resolver.Info { return resolver.Info{ID: FreeResolverID, Prio: freePrio} }

func (FreeResolver) Match(raw string) bool { return fileIDOf(raw) != "" }

// Resolve says what to fetch without asking Upstore, over the one
// connection a free download gets.
func (FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("upstore: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
