package gigapeta

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// FreeResolverID is the routing id of the free client and its backend.
const FreeResolverID = "gigapeta-free"

// freePrio puts the free client below every debrid service (43 and up), which
// downloads without the captcha.
const freePrio = 42

const (
	// threadsWait is how long a free download waits while GigaPeta sees
	// another download from the address.
	threadsWait = 5 * time.Minute
	// nextWaitUnnamed is the wait between free downloads when GigaPeta's page
	// names none.
	nextWaitUnnamed = time.Hour
	// maxImage caps the captcha picture, which is some 2 KB.
	maxImage = 64 << 10
)

// errCaptchaRefused is GigaPeta turning the captcha's answer down.
var errCaptchaRefused = errors.New("gigapeta: the answer to the captcha was not accepted")

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

// FreeBackend downloads GigaPeta files for free the way its website does:
// the file page's form with its image captcha, whose answer redirects to the
// file.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{
		Name: "GigaPeta", Unlock: b.unlock, Reason: reason, Refused: errCaptchaRefused,
	})
	return b
}

func (b *FreeBackend) unlock(ctx context.Context, _, link string, ask func(hoster.Captcha) (string, error), _ func(time.Duration) error) (string, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", fmt.Errorf("gigapeta: %s is not a link to a file", link)
	}
	c := b.client
	site, err := url.Parse(c.site)
	if err != nil {
		return "", err
	}
	// The captcha is tied to the page's session.
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(site, []*http.Cookie{{Name: "lang", Value: "us"}})
	hc, direct := *c.hc, *c.direct
	hc.Jar, direct.Jar = jar, jar
	p, err := c.filePage(ctx, &hc, fileIDOf(norm), "")
	if err != nil {
		return "", err
	}
	if err := freeState(p.body); err != nil {
		return "", err
	}
	var dl *form
	for _, f := range forms(p.body) {
		if strings.Contains(f.attrs["action"], "dl/") {
			dl = &f
			break
		}
	}
	if dl == nil {
		return "", errors.New("gigapeta: the file page has no download form")
	}
	key := strconv.Itoa(10_000_000 + rand.IntN(90_000_000))
	img, err := c.captcha(ctx, &hc, key)
	if err != nil {
		return "", err
	}
	answer, err := ask(hoster.Captcha{Kind: hoster.Image, Image: img})
	if err != nil {
		return "", err
	}
	answer = strings.TrimSpace(answer)
	if !sixDigits.MatchString(answer) {
		return "", errCaptchaRefused
	}
	dl.fields.Set("captcha_key", key)
	dl.fields.Set("captcha", answer)
	dl.fields.Set("download", "Download")
	action, err := resolve(p.url, dl.attrs["action"])
	if err != nil {
		return "", err
	}
	body, _, loc, err := c.post(ctx, &direct, action, dl.fields, "")
	if err != nil {
		return "", err
	}
	if l := c.away(p.url, loc); l != "" {
		return l, nil
	}
	if loc != "" {
		// A redirect back to the file page carries its verdict there.
		if body, _, _, err = c.get(ctx, &hc, p.url, ""); err != nil {
			return "", err
		}
	}
	if err := freeState(body); err != nil {
		return "", err
	}
	return "", errCaptchaRefused
}

// freeState is what a page says against a free download, nil for nothing.
func freeState(body string) error {
	if d, ok := nextWait(body); ok {
		if d <= 0 {
			d = nextWaitUnnamed
		}
		return &ownlogin.PauseError{Wait: d}
	}
	if strings.Contains(body, accountText) {
		return ErrAccountOnly
	}
	err := pageState(body)
	if errors.Is(err, ErrThreads) {
		return &ownlogin.PauseError{Wait: threadsWait, Msg: "gigapeta: GigaPeta takes one free download at a time from this address"}
	}
	return err
}

// captcha fetches the picture GigaPeta draws for key.
func (c *Client) captcha(ctx context.Context, hc *http.Client, key string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/img/captcha.gif?x="+key, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gigapeta: the captcha: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gigapeta: the captcha answered %d", resp.StatusCode)
	}
	img, err := io.ReadAll(io.LimitReader(resp.Body, maxImage))
	if err != nil {
		return nil, fmt.Errorf("gigapeta: the captcha: %w", httpx.StripURL(err))
	}
	return img, nil
}

// FreeResolver claims every GigaPeta file link for a free download.
type FreeResolver struct{}

var _ resolver.Resolver = FreeResolver{}

func (FreeResolver) Info() resolver.Info { return resolver.Info{ID: FreeResolverID, Prio: freePrio} }

func (FreeResolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking GigaPeta, over the one
// connection a free download gets.
func (FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("gigapeta: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
