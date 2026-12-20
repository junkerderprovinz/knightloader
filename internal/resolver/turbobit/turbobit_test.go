package turbobit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/turbobit/turbobittest"
)

const (
	fileID   = "k3x9w2m7q4ab"
	hitID    = "Ab3Xy"
	email    = "john@example.com"
	password = "hunter2"
)

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	cases := []struct {
		h       Host
		in, out string
	}{
		{Turbobit, "https://turbobit.net/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "http://www.turbobit.net/" + fileID + "/Holiday.Clip.mkv.html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://turbobit.net/download/free/" + fileID, "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://turbobit.net/" + fileID, "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://turb.to/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://trbt.cc/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://wayupload.com/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://torbobit.net/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://turbobita.net/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Turbobit, "https://turboget.net/" + fileID + ".html", "https://turbobit.net/" + fileID + ".html"},
		{Hitfile, "https://hitfile.net/" + hitID, "https://hitfile.net/" + hitID},
		{Hitfile, "https://hitfile.net/" + hitID + "/Holiday.Clip.mkv.html", "https://hitfile.net/" + hitID},
		{Hitfile, "https://htfl.net/" + hitID, "https://hitfile.net/" + hitID},
		{Hitfile, "https://hil.to/download/free/" + hitID, "https://hitfile.net/" + hitID},

		// The sites' own pages, a folder, the other site and another host.
		{Turbobit, "https://turbobit.net/login", ""},
		{Turbobit, "https://turbobit.net/rules/abuse", ""},
		{Turbobit, "https://turbobit.net/download/folder/12345", ""},
		{Hitfile, "https://hitfile.net/premium/status", ""},
		{Hitfile, "https://hitfile.net/", ""},
		{Hitfile, "https://turbobit.net/" + fileID + ".html", ""},
		{Turbobit, "https://example.com/" + fileID + ".html", ""},
		{Turbobit, "ftp://turbobit.net/" + fileID + ".html", ""},
	}
	for _, c := range cases {
		got, ok := c.h.Normalize(c.in)
		if got != c.out || ok != (c.out != "") {
			t.Errorf("%s.Normalize(%q) = %q, %v; want %q", c.h.ID, c.in, got, ok, c.out)
		}
	}
}

func premium() turbobittest.Account {
	return turbobittest.Account{Email: email, Password: password, Status: "active", ExpiredAt: "2030-03-01 12:30:00",
		DayLeft: 40, DayLimit: 50, MonthLeft: 900, MonthLimit: 1000}
}

func hostAt(srv *turbobittest.Server, h Host) Host {
	h.API = srv.API
	return h
}

type handoff struct {
	url    string
	conns  int
	relink func(context.Context) (string, error)
}

type fakeEngine struct {
	mu     sync.Mutex
	handed []handoff
	got    chan handoff
}

func (f *fakeEngine) Handover(_, url string, conns int, relink func(context.Context) (string, error)) {
	h := handoff{url, conns, relink}
	f.mu.Lock()
	f.handed = append(f.handed, h)
	f.mu.Unlock()
	f.got <- h
}

func (f *fakeEngine) Pause(string)        {}
func (f *fakeEngine) Resume(string)       {}
func (f *fakeEngine) Remove(string, bool) {}

func (f *fakeEngine) handoffs() []handoff {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.handed)
}

type updates struct {
	mu  sync.Mutex
	all []core.Update
}

func (u *updates) add(_ string, up core.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all = append(u.all, up)
}

func (u *updates) last() core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.all) == 0 {
		return core.Update{}
	}
	return u.all[len(u.all)-1]
}

func (u *updates) list() []core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.all)
}

type solver struct {
	mu       sync.Mutex
	answer   string
	captchas []hoster.Captcha
}

func (s *solver) solve(_ context.Context, _ string, c hoster.Captcha) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captchas = append(s.captchas, c)
	return s.answer, nil
}

func (s *solver) asked() []hoster.Captcha {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.captchas)
}

func newBackend(srv *turbobittest.Server, h Host) (*Backend, *fakeEngine, *updates, *solver) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	sv := &solver{answer: turbobittest.Token}
	b := NewBackend(hostAt(srv, h), NewClient(hostAt(srv, h), srv.Client()), eng, ups.add)
	b.Solve = sv.solve
	b.inspectPause = 0
	return b, eng, ups, sv
}

func awaitHandoff(t *testing.T, eng *fakeEngine) handoff {
	t.Helper()
	select {
	case h := <-eng.got:
		return h
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
		return handoff{}
	}
}

func awaitSettled(t *testing.T, ups *updates) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if u := ups.last(); u.Status == core.StatusError {
			return u
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the download never settled; updates: %+v", ups.list())
	return core.Update{}
}

func TestThePremiumLoginReadsItsPlanAndTheTrafficLeftOfTheDay(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(premium())
	b, _, _, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, password)

	st := b.Check(context.Background())
	if !st.Checked || st.Refused || !st.Premium {
		t.Fatalf("status = %+v, want a premium login", st)
	}
	if !st.Expiry.Equal(time.Date(2030, 3, 1, 12, 30, 0, 0, time.UTC)) {
		t.Errorf("expiry = %v, want the end of the plan", st.Expiry)
	}
	if !st.TrafficKnown || st.TrafficLeft != 40<<30 || st.TrafficMax != 50<<30 {
		t.Errorf("traffic = %d of %d (known %v), want 40 of the day's 50 GB", st.TrafficLeft, st.TrafficMax, st.TrafficKnown)
	}
}

func TestAWrongPasswordTurnsTheLoginDown(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(premium())
	b, _, _, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, "wrong")

	if st := b.Check(context.Background()); !st.Refused || !strings.Contains(st.Err, "Turbobit") {
		t.Errorf("status = %+v, want the login turned down by Turbobit", st)
	}
	if b.Ready() {
		t.Error("a refused login still claims links")
	}
}

func TestASignInThatWantsACaptchaHasItAnswered(t *testing.T) {
	srv := turbobittest.New(t)
	acct := premium()
	acct.NeedCaptcha = true
	srv.AddAccount(acct)
	b, _, _, sv := newBackend(srv, Hitfile)
	b.SetLogin(email, password)

	if st := b.Check(context.Background()); !st.Premium || st.Refused {
		t.Fatalf("status = %+v, want the login in after the captcha", st)
	}
	got := sv.asked()
	if len(got) != 1 || got[0].Kind != hoster.Turnstile || got[0].SiteKey != turbobittest.SiteKey || got[0].PageURL != "https://hitfile.net/login" {
		t.Errorf("captchas = %+v, want the sign-in page's Turnstile", got)
	}

	b.Solve = nil
	b.SetLogin(email, password+"x")
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Refused || !st.Captcha {
		t.Errorf("status = %+v, want a refusal that names the captcha when nobody can answer it", st)
	}
}

func TestAPremiumDownloadGoesOutOnTheSessionOverTheUsersConnections(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(premium())
	srv.Add(fileID, turbobittest.File{Name: "Holiday.Clip.mkv", Size: 3 << 20})
	b, eng, ups, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, password)

	b.Download("t1", "https://turb.to/"+fileID+".html", nil, 6)
	got := awaitHandoff(t, eng)
	if got.url != srv.FileURL(fileID, true) || got.conns != 6 {
		t.Errorf("handed on %s over %d connections, want the premium link over 6", got.url, got.conns)
	}
	named := false
	for _, u := range ups.list() {
		named = named || u.Name == "Holiday.Clip.mkv" && u.Size == 3<<20
	}
	if !named {
		t.Error("the task never got the file's name and size")
	}
	if n := srv.Logins(); n != 1 {
		t.Errorf("signed in %d times, want once", n)
	}
}

func TestAnEndedSessionIsOpenedAgainOnce(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(premium())
	srv.Add(fileID, turbobittest.File{Name: "a.bin", Size: 64})
	b, eng, _, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, password)
	b.Check(context.Background())
	srv.EndSessions()

	b.Download("t1", "https://turbobit.net/"+fileID+".html", nil, 1)
	awaitHandoff(t, eng)
	if n := srv.Logins(); n != 2 {
		t.Errorf("signed in %d times, want twice: once for the check and once after the session ended", n)
	}
}

func TestAPremiumDownloadThatAsksForACaptchaHasItAnswered(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(premium())
	srv.Add(hitID, turbobittest.File{Name: "a.bin", Size: 64})
	srv.PremiumCaptcha()
	b, eng, _, sv := newBackend(srv, Hitfile)
	b.SetLogin(email, password)

	b.Download("t1", "https://hitfile.net/"+hitID, nil, 1)
	if got := awaitHandoff(t, eng); got.url != srv.FileURL(hitID, true) {
		t.Errorf("handed on %s, want the link the captcha bought", got.url)
	}
	if got := sv.asked(); len(got) != 1 || got[0].PageURL != "https://hitfile.net/"+hitID {
		t.Errorf("captchas = %+v, want one on the file page", got)
	}
}

func TestADayWithoutTrafficLeftBenchesTheLoginUntilTheBanEnds(t *testing.T) {
	srv := turbobittest.New(t)
	acct := premium()
	acct.Status, acct.BanType, acct.BanEnd = "banned", "download_d_limit", time.Now().Add(3*time.Hour).UTC().Format(time.RFC3339)
	srv.AddAccount(acct)
	srv.Add(fileID, turbobittest.File{Name: "a.bin", Size: 64})
	b, eng, ups, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, password)

	b.Download("t1", "https://turbobit.net/"+fileID+".html", nil, 1)
	if u := awaitSettled(t, ups); u.Reason != core.ReasonLimit || !strings.Contains(u.Err, "Turbobit") {
		t.Errorf("settled as %+v, want a limit named for Turbobit", u)
	}
	if b.Ready() {
		t.Error("a login without traffic still claims links")
	}
	if len(eng.handoffs()) > 0 {
		t.Error("a download without traffic reached the engine")
	}
}

func TestABanForTooManyAddressesFailsTheDownloadWithItsKind(t *testing.T) {
	srv := turbobittest.New(t)
	acct := premium()
	acct.Status, acct.BanType = "banned", "ip_limit"
	srv.AddAccount(acct)
	srv.Add(fileID, turbobittest.File{Name: "a.bin", Size: 64})
	b, _, ups, _ := newBackend(srv, Turbobit)
	b.SetLogin(email, password)

	b.Download("t1", "https://turbobit.net/"+fileID+".html", nil, 1)
	if u := awaitSettled(t, ups); u.Reason != core.ReasonLimit || !strings.Contains(u.Err, "ip_limit") {
		t.Errorf("settled as %+v, want a limit that names the ban", u)
	}
}

func TestTheCollectorNamesLinksThroughTheLinkChecker(t *testing.T) {
	srv := turbobittest.New(t)
	srv.Add(fileID, turbobittest.File{Name: "Holiday.Clip.mkv", Size: 64})
	b, _, _, _ := newBackend(srv, Turbobit)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{
		"https://turb.to/" + fileID + ".html",
		"https://turbobit.net/zz9y8x7w6v.html",
		"https://example.com/file",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Holiday.Clip.mkv"},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if reqs := srv.Requests(); len(reqs) != 1 {
		t.Errorf("asked %v, want one link check for the paste", reqs)
	}
}

func TestTheResolverClaimsLinksOnlyWhileTheLoginCanDownload(t *testing.T) {
	srv := turbobittest.New(t)
	srv.AddAccount(turbobittest.Account{Email: email, Password: password, Status: "inactive"})
	b, _, _, _ := newBackend(srv, Hitfile)
	r := Resolver{Backend: b}
	link := "https://hitfile.net/" + hitID
	if r.Match(link) {
		t.Error("the resolver claims links without a login")
	}
	b.SetLogin(email, password)
	if !r.Match(link) {
		t.Error("the resolver passes on a login not checked yet")
	}
	b.Check(context.Background())
	if r.Match(link) {
		t.Error("the resolver claims links on a login without premium")
	}
	if r.Info().ID != "hitfile" || r.LoginHost() != "hitfile.net" {
		t.Errorf("info = %+v at %s, want Hitfile's", r.Info(), r.LoginHost())
	}
}

func TestErrorsCarryTheirCause(t *testing.T) {
	for _, c := range []struct {
		err  error
		want core.Reason
	}{
		{ErrGone, core.ReasonGone},
		{&LoginError{Msg: "no"}, core.ReasonAuth},
		{ErrPremiumOnly, core.ReasonAuth},
		{ErrTraffic, core.ReasonLimit},
		{errCaptchaRefused, core.ReasonCaptcha},
		{ErrBusy, core.ReasonUnavailable},
		{&APIError{Status: 502}, core.ReasonUnavailable},
		{errors.New("odd"), core.ReasonUnknown},
	} {
		if got := reason(c.err); got != c.want {
			t.Errorf("reason(%v) = %q, want %q", c.err, got, c.want)
		}
	}
}
