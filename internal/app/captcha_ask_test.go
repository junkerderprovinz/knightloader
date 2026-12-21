package app

import (
	"context"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ddownload/ddltest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filer"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filer/filertest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/turbobit"
	"github.com/junkerderprovinz/knightloader/internal/resolver/turbobit/turbobittest"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// handedLinks is an engine that only records the links handed to it.
type handedLinks chan string

func (h handedLinks) Handover(_, url string, _ int, _ func(context.Context) (string, error)) {
	h <- url
}
func (handedLinks) Pause(string)        {}
func (handedLinks) Resume(string)       {}
func (handedLinks) Remove(string, bool) {}

// askedFor waits until a captcha an own client asked for at host is listed.
func askedFor(t *testing.T, a *App, host string) captcha.Challenge {
	t.Helper()
	var c captcha.Challenge
	waitFor(t, "the captcha reaching the prompts", func() bool {
		for _, ch := range a.CaptchaChallenges() {
			if ch.Source == captcha.SourceAsk && ch.Host == host {
				c = ch
				return true
			}
		}
		return false
	})
	return c
}

// The widget is loaded under the hoster's page on the phone and handed to a
// paid solver with that page, so every widget names it, and an image travels
// as a picture the prompts can show.
func TestEveryCaptchaAnOwnClientAsksForReachesThePromptsReadyToAnswer(t *testing.T) {
	const page = "https://hoster.example/file/1"
	for _, tc := range []struct {
		kind   hoster.CaptchaKind
		vendor string
	}{
		{hoster.Turnstile, captcha.VendorTurnstile},
		{hoster.Recaptcha, captcha.VendorRecaptcha},
		{hoster.HCaptcha, captcha.VendorHCaptcha},
		{hoster.Image, ""},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			a := newCaptchaTestApp(t)
			answered := make(chan string, 1)
			go func() {
				c := hoster.Captcha{Kind: tc.kind, SiteKey: "site-key", PageURL: page, Image: []byte("\x89PNG\r\n\x1a\n")}
				token, err := a.solveFor("hoster.example")(context.Background(), "t1", c)
				if err != nil {
					t.Error(err)
				}
				answered <- token
			}()
			c := askedFor(t, a, "hoster.example")

			switch p := c.Payload.(type) {
			case *captcha.WidgetPayload:
				if c.Kind != captcha.KindWidget || p.Vendor != tc.vendor || p.SiteKey != "site-key" || p.SiteURL != page || p.ContextURL != "https://hoster.example" {
					t.Errorf("listed %+v with %+v, want the %s widget on the hoster's page", c, p, tc.vendor)
				}
			case *captcha.ImagePayload:
				if tc.kind != hoster.Image || c.Kind != captcha.KindImage || p.DataURL != "data:image/png;base64,iVBORw0KGgo=" {
					t.Errorf("listed %+v with %+v, want the picture", c, p)
				}
			default:
				t.Fatalf("listed %+v, want a widget or a picture", c)
			}
			if c.TaskID != "t1" || c.ExpiresAt.IsZero() {
				t.Errorf("listed %+v, want the task and a deadline", c)
			}

			if res := a.AnswerCaptcha(c.ID, "the-token"); !res.StillValid {
				t.Fatalf("AnswerCaptcha = %+v", res)
			}
			select {
			case got := <-answered:
				if got != "the-token" {
					t.Errorf("the client got %q, want the answer", got)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the answer never reached the client")
			}
		})
	}
}

// useSolvers stands fakes in for the paid solvers the user configured.
func useSolvers(a *App, solvers []captcha.NamedSolver) {
	a.captchaStateFor().solvers = func() []captcha.NamedSolver { return solvers }
}

// A free download on a hoster's own client hands its captcha to the paid
// solvers, the solver's answer reaches the hoster's form, and the hoster
// hands out the link for it.
func TestAPaidSolverAnswersTheCaptchaOfAFreeDownload(t *testing.T) {
	a := newCaptchaTestApp(t)
	srv := filertest.New(t)
	srv.FreeWait(0)
	link := srv.Add("dv6qg8tfckhk7mja", filertest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 1024)})
	got := make(handedLinks, 1)
	fb := filer.NewFreeBackend(filer.NewClient(srv.URL, srv.Client()), got, a.onUpdate)
	fb.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	a.newOwnFree(filer.FreeResolverID, filer.Site, filer.FreeResolver{}, fb.Free, fb, func() bool { return false })
	solver := &fakeSolver{text: filertest.Token, seen: make(chan captcha.Challenge, 1)}
	useSolvers(a, paid(solver))

	fb.Download("t1", link, nil, 1)
	select {
	case url := <-got:
		if url == "" {
			t.Error("an empty link was handed on")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("filer.net handed out no link for the solver's answer")
	}
	c := <-solver.seen
	if w, ok := c.Payload.(*captcha.WidgetPayload); !ok || w.Vendor != captcha.VendorHCaptcha || w.SiteURL != "https://filer.net/get/dv6qg8tfckhk7mja" {
		t.Errorf("the solver got %+v with %+v, want filer.net's hCaptcha on the download page", c, c.Payload)
	}
	if solver.calls.Load() != 1 {
		t.Errorf("the solver was asked %d times, want once", solver.calls.Load())
	}
}

// Turbobit's free download asks for the Turnstile its site picks, on the free
// download page, and the solver's answer buys the link.
func TestAPaidSolverAnswersTurbobitsTurnstileOnTheFreePage(t *testing.T) {
	a := newCaptchaTestApp(t)
	srv := turbobittest.New(t)
	srv.Countdown(0)
	srv.Add("k3m9x2p7q1ab", turbobittest.File{Name: "Isle of Dogs.mkv", Size: 1024})
	h := turbobit.Turbobit
	h.API = srv.API
	got := make(handedLinks, 1)
	fb := turbobit.NewFreeBackend(h, turbobit.NewClient(h, srv.Client()), got, a.onUpdate)
	fb.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	a.newOwnFree(h.ID+"-free", h.Site, turbobit.FreeResolver{Host: h}, fb.Free, fb, func() bool { return false })
	solver := &fakeSolver{text: turbobittest.Token, seen: make(chan captcha.Challenge, 1)}
	useSolvers(a, paid(solver))

	fb.Download("t1", "https://turb.to/k3m9x2p7q1ab.html", nil, 1)
	select {
	case url := <-got:
		if url != srv.FileURL("k3m9x2p7q1ab", false) {
			t.Errorf("handed on %q, want the free link", url)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Turbobit handed out no link for the solver's answer")
	}
	c := <-solver.seen
	if w, ok := c.Payload.(*captcha.WidgetPayload); !ok || w.Vendor != captcha.VendorTurnstile || w.SiteURL != "https://turbobit.net/download/free/k3m9x2p7q1ab" {
		t.Errorf("the solver got %+v with %+v, want Turbobit's Turnstile on the free page", c, c.Payload)
	}
}

// ddownload's free download meets a Turnstile; a paid solver answers it with
// nobody at the prompts, and the form goes in with the solver's token.
func TestAPaidSolverAnswersDdownloadsTurnstile(t *testing.T) {
	a := newCaptchaTestApp(t)
	srv := ddltest.New(t)
	link := srv.Add("k3m9x2p7q1ab", ddltest.File{Name: "Isle of Dogs.mkv", Body: make([]byte, 4096)})
	eng := xfsHandoffs(make(chan string, 1))
	b := a.newXFSBackend(xfs.NewClient(ddownload.Site, srv.URL, srv.Client()), eng)
	b.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	solver := &fakeSolver{text: ddltest.Token, seen: make(chan captcha.Challenge, 1)}
	useSolvers(a, paid(solver))

	b.Download("t1", link, nil, 1)
	select {
	case <-eng:
	case <-time.After(10 * time.Second):
		t.Fatal("ddownload handed out no link for the solver's token")
	}
	c := <-solver.seen
	if w, ok := c.Payload.(*captcha.WidgetPayload); !ok || c.TaskID != "t1" || c.Host != ddownload.Site.Host ||
		w.Vendor != captcha.VendorTurnstile || w.SiteKey != ddltest.SiteKey || w.SiteURL != srv.URL+"/k3m9x2p7q1ab" {
		t.Errorf("the solver got %+v with %+v, want ddownload's Turnstile on the file page", c, c.Payload)
	}
	if posts := srv.Posts(); len(posts) != 1 || posts[0].Get("cf-turnstile-response") != ddltest.Token {
		t.Errorf("the form went in as %v, want the solver's token", posts)
	}
}

// The poll shows an own client's captcha in the prompts but leaves the
// solvers to the desk that asked, so no captcha is paid for twice.
func TestThePollSendsNoOwnClientsCaptchaToTheSolversAgain(t *testing.T) {
	a := newCaptchaTestApp(t)
	solver := &fakeSolver{waitForDone: true}
	useSolvers(a, paid(solver))
	answered := make(chan error, 1)
	go func() {
		_, err := a.solveFor("hoster.example")(context.Background(), "t1", hoster.Captcha{Kind: hoster.Turnstile, SiteKey: "k", PageURL: "https://hoster.example/f"})
		answered <- err
	}()

	c := askedFor(t, a, "hoster.example")
	a.RefreshCaptchas(context.Background())
	time.Sleep(50 * time.Millisecond)
	a.AnswerCaptcha(c.ID, "token")
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if n := solver.calls.Load(); n != 1 {
		t.Errorf("the solver was asked %d times, want once", n)
	}
}

// xfsHandoffs is an engine for an XFileSharing backend that only records the
// links handed to it.
type xfsHandoffs chan string

func (h xfsHandoffs) Handover(_, url string, _ int, _ func(context.Context) (string, error)) {
	h <- url
}
func (h xfsHandoffs) HandoverOnce(_, url string, _ func(context.Context) (string, error)) {
	h <- url
}
func (xfsHandoffs) Pause(string)        {}
func (xfsHandoffs) Resume(string)       {}
func (xfsHandoffs) Remove(string, bool) {}
