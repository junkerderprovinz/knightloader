package turbobit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// freePrio puts a free client below every debrid service (43 and up), which
// downloads without the captcha and the wait.
const freePrio = 42

// countdownSlack is added to the countdown the captcha's answer comes with,
// since the site counts it too and turns a step that comes a moment early
// down.
const countdownSlack = time.Second

// FreeBackend downloads the files of one site for free the way its website
// does: the captcha, the countdown its answer starts, and the link the
// countdown leads to. The wait the site sets between free downloads from one
// address is sat out on the task.
type FreeBackend struct {
	*ownlogin.Free

	host     Host
	client   *Client
	onUpdate func(taskID string, u core.Update)
}

func NewFreeBackend(h Host, c *Client, eng Downloader, onUpdate func(taskID string, u core.Update)) *FreeBackend {
	b := &FreeBackend{host: h, client: c, onUpdate: onUpdate}
	b.Free = ownlogin.NewFree(eng, onUpdate, ownlogin.FreeConfig{
		Name: h.Name, Unlock: b.unlock, Reason: reason, Refused: errCaptchaRefused,
	})
	return b
}

func (b *FreeBackend) named(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", b.host.Name, err)
}

// ipBan is the wait the site sets an address between free downloads. Its
// kinds are a count of downloads and a limit on the address's country.
type ipBan struct {
	Type  string `json:"type"`
	Delay number `json:"delay"`
}

func (b *FreeBackend) unlock(ctx context.Context, taskID, link string, ask func(hoster.Captcha) (string, error), delay func(time.Duration) error) (string, error) {
	norm, ok := b.host.Normalize(link)
	if !ok {
		return "", fmt.Errorf("%s: %s is not a link to a file", b.host.Name, link)
	}
	id := b.host.fileIDOf(norm)
	c, hc := b.client, b.client.browser()

	// The free page sends a visitor who did not come through the file page
	// back there, so the file page is asked first, as a browser does.
	info, err := c.info(ctx, hc, "", id)
	if err != nil {
		return "", b.named(err)
	}
	b.onUpdate(taskID, core.Update{Status: core.StatusRunning, Name: info.File.Name, Size: int64(info.File.Size)})
	if info.PremiumOnly {
		return "", b.named(ErrPremiumOnly)
	}
	var start struct {
		Ban       *ipBan `json:"ipBan"`
		DirectHit bool   `json:"directHit"`
	}
	if err := c.call(ctx, hc, http.MethodPost, "/download/free/init", "", map[string]string{"fileId": id}, &start); err != nil {
		return "", b.named(err)
	}
	if start.Ban != nil && start.Ban.Delay > 0 {
		pause := &ownlogin.PauseError{Wait: time.Duration(start.Ban.Delay) * time.Second}
		if start.Ban.Type == "country" {
			pause.Msg = b.host.Name + ": the site makes free downloads from this country wait for now"
		}
		return "", pause
	}
	if start.DirectHit {
		return "", b.named(errors.New("the free download page sent the download back to the file page"))
	}
	page := "https://" + b.host.Site + "/download/free/" + id
	captcha, index, err := c.captcha(ctx, hc, page)
	if err != nil {
		return "", b.named(err)
	}
	answer, err := ask(captcha)
	if err != nil {
		return "", b.named(err)
	}
	var counted struct {
		Delay number `json:"delay"`
	}
	in := map[string]any{"fileId": id, "captchaResponse": answer, "captchaIndex": index}
	if err := c.call(ctx, hc, http.MethodPost, "/download/free/captcha", "", in, &counted); err != nil {
		return "", b.named(err)
	}
	if err := delay(time.Duration(counted.Delay)*time.Second + countdownSlack); err != nil {
		return "", err
	}
	var ready struct {
		Success bool `json:"success"`
	}
	if err := c.call(ctx, hc, http.MethodPost, "/download/free/prepare", "", map[string]string{"fileId": id}, &ready); err != nil {
		return "", b.named(err)
	}
	if !ready.Success {
		return "", b.named(errors.New("the site did not take the end of the countdown"))
	}
	var started struct {
		URL string `json:"downloadUrl"`
	}
	if err := c.call(ctx, hc, http.MethodPost, "/download/free/start", "", map[string]string{"fileId": id}, &started); err != nil {
		return "", b.named(err)
	}
	if started.URL == "" {
		return "", b.named(&ownlogin.NoLinkError{Msg: "the countdown ended without a download link"})
	}
	return started.URL, nil
}

// FreeResolver claims every file link of its site for a free download.
type FreeResolver struct {
	Host Host
}

var _ resolver.Resolver = FreeResolver{}

func (r FreeResolver) Info() resolver.Info {
	return resolver.Info{ID: r.Host.ID + "-free", Prio: freePrio}
}

func (r FreeResolver) Match(raw string) bool {
	_, ok := r.Host.Normalize(raw)
	return ok
}

// Resolve says what to fetch without asking the site, over the one
// connection a free download gets.
func (r FreeResolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := r.Host.Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New(r.Host.ID + ": not a link to a file")
	}
	return resolver.Result{DirectURL: link, Name: req.URL, Connections: 1}, nil
}
