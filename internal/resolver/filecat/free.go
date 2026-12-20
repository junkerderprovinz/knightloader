package filecat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// FreeResolverID is the routing id of the free client and its backend.
const FreeResolverID = "filecat-free"

// freePrio puts the free client below every debrid service (43 and up),
// which downloads without the captcha, and above JDownloader's own free mode
// (41).
const freePrio = 42

const (
	// limitWait is how long a free download waits after FileCat turned it
	// down over a daily limit. FileCat names no time, so this is the quarter
	// hour JDownloader's plugin waits.
	limitWait = 15 * time.Minute
	// slack goes on top of the countdown, so the next request does not come
	// a moment early.
	slack = time.Second
	// maxSteps caps the rounds of countdown and captcha one request goes
	// through before it counts as stuck.
	maxSteps = 6
)

// errCaptchaRefused is FileCat turning the captcha's answer down.
var errCaptchaRefused = errors.New("filecat: the answer to the captcha was not accepted")

// FreeBackend downloads FileCat files for free the way the site's download
// page does: a request that counts down, then a reCAPTCHA, then the link.
type FreeBackend struct {
	*ownlogin.Free
	client *Client
}

func NewFreeBackend(c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{client: c}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{
		Name: "FileCat", Unlock: b.unlock, Reason: reason, Refused: errCaptchaRefused,
	})
	return b
}

func (b *FreeBackend) unlock(ctx context.Context, _, link string, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
	norm, ok := Normalize(link)
	if !ok {
		return "", fmt.Errorf("filecat: %s is not a link to a file", link)
	}
	c, uid := b.client, uidOf(norm)
	f, err := c.File(ctx, uid)
	if err != nil {
		return "", err
	}
	if f.PremiumOnly {
		return "", ErrPremiumOnly
	}
	// The request and its captcha belong to the session /app opens.
	hc, err := c.session(ctx)
	if err != nil {
		return "", err
	}
	r, _, err := c.download(ctx, hc, "", uid, 0, "")
	for range maxSteps {
		if err != nil {
			return "", err
		}
		if err := freeState(r); err != nil {
			return "", err
		}
		if l := r.link(); l != "" {
			return l, nil
		}
		switch {
		case r.WaitSec > 0:
			if err := delay(time.Duration(r.WaitSec)*time.Second + slack); err != nil {
				return "", err
			}
			r, _, err = c.download(ctx, hc, "", uid, r.ID, "")
		case r.CaptchaSuccess != nil && !*r.CaptchaSuccess:
			return "", errCaptchaRefused
		case r.CaptchaNeeded && r.CaptchaSuccess == nil && r.CaptchaSiteKey != "":
			answer, aerr := ask(hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: r.CaptchaSiteKey, PageURL: pageURL(uid)})
			if aerr != nil {
				return "", aerr
			}
			r, _, err = c.download(ctx, hc, "", uid, r.ID, answer)
		default:
			return "", errors.New("filecat: the download request came back without a link, a countdown or a captcha")
		}
	}
	return "", errors.New("filecat: the download request never came to a link")
}

// freeState is what a request says against a free download, nil for
// nothing.
func freeState(r request) error {
	err := r.rejected()
	var rejected *Rejected
	if errors.As(err, &rejected) && rejected.limit() {
		return &ownlogin.PauseError{Wait: limitWait, Msg: rejected.Error()}
	}
	return err
}

// FreeResolver claims every FileCat file link for a free download.
type FreeResolver struct{}

var _ resolver.Resolver = FreeResolver{}

func (FreeResolver) Info() resolver.Info { return resolver.Info{ID: FreeResolverID, Prio: freePrio} }

func (FreeResolver) Match(raw string) bool {
	_, ok := Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking FileCat, over the one
// connection a free download gets.
func (FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("filecat: not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
