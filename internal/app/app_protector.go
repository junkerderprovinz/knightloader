package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/container"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/protector"
	"github.com/junkerderprovinz/knightloader/internal/sitelogin"
)

// protectorBudget bounds one protected page, captcha and password prompts
// included, each of which may wait minutes for a person.
const protectorBudget = 15 * time.Minute

// protectorAsker puts a protector's captchas and folder passwords in front of
// the captcha prompts, and the captchas in front of the paid solvers as well.
type protectorAsker struct{ a *App }

func (p protectorAsker) Captcha(ctx context.Context, host string, c hoster.Captcha) (string, error) {
	return p.a.askCaptcha(ctx, host, "", c)
}

func (p protectorAsker) Password(ctx context.Context, host, title string, wrong bool) (string, error) {
	p.a.ensureCaptchaPoller()
	return p.a.captchaStateFor().asks.Ask(ctx, captcha.Challenge{
		Host:    host,
		Kind:    captcha.KindPassword,
		Payload: &captcha.PasswordPayload{Folder: title, Wrong: wrong},
	})
}

// protector returns the opener for Filecrypt and Keeplinks pages, which
// tries the archive passwords the user keeps before it asks for one.
func (a *App) protector() *protector.Opener {
	a.protectorOnce.Do(func() {
		o := protector.New(protectorAsker{a})
		o.Passwords = func() []string { return slices.Clone(a.Settings.Get().ArchivePasswords) }
		if container.CanOpenDLC() {
			o.OpenDLC = container.OpenDLC
		}
		o.Browse = func(ctx context.Context, host, raw string, ready func(*url.URL, string) bool) (protector.Browsed, func(), error) {
			return a.browsePage(ctx, a.SignInBrowser(), host, raw, ready)
		}
		a.protectors = o
	})
	return a.protectors
}

// openProtected opens a Filecrypt or Keeplinks page in the background, since
// a captcha on it can wait minutes for an answer, and stages the links behind
// it as a paste of them would be.
func (a *App) openProtected(u, pkg, password string) {
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(a.ctx, protectorBudget)
		defer cancel()
		done := a.startActivityRun(ActivityCrawl, cancel)
		f, err := a.protector().Open(ctx, u, password)
		done()
		if err == nil {
			if pkg == "" {
				pkg = f.Title
			}
			var passwords []string
			if f.Password != "" {
				passwords = []string{f.Password}
			}
			created := a.AddLinksWithPasswords(f.Links, pkg, passwords, OriginCrawl)
			log.Printf("%s: opened, %d links, %d staged", core.RedactURL(u), len(f.Links), len(created))
			return
		}
		if a.ctx.Err() != nil {
			return
		}
		log.Printf("%s: %v", core.RedactURL(u), err)
		code, reason := protectorRefusal(err)
		a.recordSkippedCode(u, "protector", code, map[string]string{"host": protector.Host(u)}, reason)
	})
}

// protectorRefusal is the code and the English sentence the list of links
// that were not added shows for err.
func protectorRefusal(err error) (code, reason string) {
	switch {
	case errors.Is(err, protector.ErrOffline):
		return "protectorOffline", "the folder is gone"
	case errors.Is(err, protector.ErrPassword):
		return "protectorPassword", "no password opened the folder"
	case errors.Is(err, protector.ErrCaptcha), errors.Is(err, context.DeadlineExceeded):
		return "protectorCaptcha", "the captcha was not answered"
	case errors.Is(err, protector.ErrEmpty):
		return "protectorEmpty", "the folder holds no links"
	case errors.Is(err, protector.ErrNoBrowser):
		return "protectorNoBrowser", "the page only opens in a browser, and KnightLoader found none to show it in"
	}
	return "protectorUnreadable", "KnightLoader cannot read this page"
}

// protectorSite is the sign-in browser's site id for a protected page.
const protectorSite = "protector"

// browseEvery is how often a page in the sign-in browser is read while a
// person works through its browser check.
var browseEvery = 2 * time.Second

// pageWindow is what a protected page needs of the sign-in browser.
type pageWindow interface {
	Available() bool
	Evaluate(ctx context.Context, siteID, expr string) (json.RawMessage, error)
	OpenSite() string
	Close(ctx context.Context) string
}

// browsePage asks the person to open raw in the sign-in browser from the web
// interface and reads the page until ready holds. The links are read from
// inside that browser, since the clearance a browser check grants holds for
// that browser alone.
func (a *App) browsePage(ctx context.Context, w pageWindow, host, raw string, ready func(*url.URL, string) bool) (protector.Browsed, func(), error) {
	if !w.Available() {
		return protector.Browsed{}, nil, protector.ErrNoBrowser
	}
	a.browsing.Store(&raw)
	askCtx, cancel := context.WithCancel(ctx)
	asked := make(chan error, 1)
	a.ensureCaptchaPoller()
	go func() {
		_, err := a.captchaStateFor().asks.Ask(askCtx, captcha.Challenge{
			Host:    host,
			Kind:    captcha.KindBrowser,
			Payload: &captcha.BrowserPayload{Site: protectorSite, URL: raw},
		})
		asked <- err
	}()
	done := func() {
		cancel()
		if w.OpenSite() == protectorSite {
			w.Close(a.ctx)
		}
		a.browsing.Store(nil)
	}

	tick := time.NewTicker(browseEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			done()
			return protector.Browsed{}, nil, ctx.Err()
		case <-asked:
			done()
			return protector.Browsed{}, nil, protector.ErrCaptcha
		case <-tick.C:
		}
		var shown string
		v, err := w.Evaluate(ctx, protectorSite, "location.href + '\\n' + document.documentElement.outerHTML")
		if err != nil || json.Unmarshal(v, &shown) != nil {
			continue
		}
		at, html, _ := strings.Cut(shown, "\n")
		u, err := url.Parse(at)
		if err != nil || !ready(u, html) {
			continue
		}
		fetch := func(ctx context.Context, raw string) ([]byte, error) {
			return fetchInPage(ctx, w, raw)
		}
		return protector.Browsed{URL: u, HTML: html, Fetch: fetch}, done, nil
	}
}

// fetchInPage fetches raw from inside the page in the sign-in browser, with
// that browser's cookies and its address on the network.
func fetchInPage(ctx context.Context, w pageWindow, raw string) ([]byte, error) {
	at, _ := json.Marshal(raw)
	expr := fmt.Sprintf(`fetch(%s, {credentials: 'include'}).then(r => {
		if (!r.ok) throw new Error('the page answered ' + r.status);
		return r.text();
	})`, at)
	v, err := w.Evaluate(ctx, protectorSite, expr)
	if err != nil {
		return nil, err
	}
	var text string
	if err := json.Unmarshal(v, &text); err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// browsedSite is the sign-in browser's site for the protected page waiting
// to be brought up, if there is one.
func (a *App) browsedSite() (sitelogin.Site, bool) {
	raw := a.browsing.Load()
	if raw == nil {
		return sitelogin.Site{}, false
	}
	u, err := url.Parse(*raw)
	if err != nil {
		return sitelogin.Site{}, false
	}
	return sitelogin.Hoster(protectorSite, protector.Host(*raw), u.Hostname(), *raw, protector.Domains(*raw)), true
}
