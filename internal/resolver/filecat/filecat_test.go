package filecat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	uid      = "Qx7mK2pLr9"
	email    = "jane@example.com"
	password = "hunter2"
	answer   = "03AGdBq25token"
	freeLink = "dl4.filecat.net/download/Qx7mK2pLr9/free"
	fullLink = "dl4.filecat.net/download/Qx7mK2pLr9/premium"
)

var until = time.Date(2030, 3, 1, 0, 0, 0, 0, time.UTC)

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://filecat.net/f/" + uid, "https://filecat.net/f/" + uid},
		{"http://www.filecat.net/f/" + uid + "/", "https://filecat.net/f/" + uid},
		{"https://filecat.net/f/" + uid + "/Harbour.Lights.mkv", "https://filecat.net/f/" + uid},
		{"https://FileCat.net/f/a_b-C9?referer=x", "https://filecat.net/f/a_b-C9"},

		{"https://filecat.net/", ""},
		{"https://filecat.net/f/", ""},
		{"https://filecat.net/pricing", ""},
		{"https://api.filecat.net/file/" + uid, ""},
		{"https://notfilecat.net/f/" + uid, ""},
		{"ftp://filecat.net/f/" + uid, ""},
	}
	for _, c := range cases {
		got, ok := Normalize(c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", c.in, got, ok, c.want)
		}
	}
}

// fake is a stand-in for FileCat's API with one account and a download
// request that counts down, asks a reCAPTCHA and then names the file.
type fake struct {
	*httptest.Server
	t *testing.T

	mu       sync.Mutex
	files    map[string]map[string]any
	premium  bool
	sessions int
	signIns  int
	reject   string
	headers  http.Header
	signedIn map[string]bool
}

func newFake(t *testing.T) *fake {
	f := &fake{t: t, files: map[string]map[string]any{}, premium: true, signedIn: map[string]bool{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func (f *fake) add(premonly bool) string {
	m := fixture(f.t, "file.json")
	m["premonly"] = premonly
	f.mu.Lock()
	f.files[uid] = m
	f.mu.Unlock()
	return "https://filecat.net/f/" + uid + "/Harbour.Lights.mkv"
}

// forget ends every session, as FileCat does with an idle one.
func (f *fake) forget() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.signedIn)
}

func (f *fake) client() *Client { return NewClient("https://filecat.net", f.URL, f.Client()) }

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sess, _ := r.Cookie(sessionCookie)
	signed := sess != nil && f.signedIn[sess.Value]
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/file/"):
		if m, ok := f.files[strings.TrimPrefix(r.URL.Path, "/file/")]; ok {
			send(w, http.StatusOK, m)
			return
		}
		send(w, http.StatusNotFound, fixture(f.t, "gone.json"))
	case r.Method == http.MethodGet && r.URL.Path == "/app":
		f.sessions++
		http.SetCookie(w, &http.Cookie{Name: "PHPSESSID", Value: "php1", Path: "/"})
		send(w, http.StatusOK, map[string]any{})
	case r.Method == http.MethodPost && r.URL.Path == "/user/signin":
		var in struct{ Email, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Email != email || in.Password != password {
			send(w, http.StatusBadRequest, map[string]string{"code": "wrong-credentials", "err": "Wrong email or password"})
			return
		}
		f.signIns++
		v := "sess" + string(rune('0'+f.signIns))
		f.signedIn[v] = true
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: v, Path: "/"})
		send(w, http.StatusOK, map[string]any{})
	case r.Method == http.MethodGet && r.URL.Path == "/user/get":
		if !signed {
			send(w, http.StatusUnauthorized, map[string]string{"code": "unauthorized"})
			return
		}
		m := fixture(f.t, "user.json")
		m["premium"] = f.premium
		send(w, http.StatusOK, m)
	case r.Method == http.MethodPost && r.URL.Path == "/dwnldreq":
		f.headers = r.Header.Clone()
		f.dwnldreq(w, r, signed)
	default:
		http.NotFound(w, r)
	}
}

func (f *fake) dwnldreq(w http.ResponseWriter, r *http.Request, signed bool) {
	var in struct {
		ID      *int64  `json:"id"`
		FileUID string  `json:"file_uid"`
		Captcha *string `json:"captcha_token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if _, ok := f.files[in.FileUID]; !ok {
		send(w, http.StatusNotFound, fixture(f.t, "gone.json"))
		return
	}
	m := fixture(f.t, "request.json")
	switch {
	case f.reject != "":
		m["state"], m["wait_sec"], m["captcha_needed"] = "rejected", 0, false
		m["reject_reason"], m["reject_msg"] = f.reject, "You have reached the daily downloads limit"
	case signed && f.premium:
		m["state"], m["wait_sec"], m["captcha_needed"], m["link"] = "ready", 0, false, fullLink
	case in.ID == nil:
	case in.Captcha == nil:
		m["wait_sec"] = 0
	case *in.Captcha == answer:
		m["state"], m["wait_sec"], m["captcha_success"], m["link"] = "ready", 0, true, freeLink
	default:
		m["wait_sec"], m["captcha_success"] = 0, false
	}
	send(w, http.StatusOK, m)
}

type handoff struct {
	url   string
	conns int
}

type fakeEngine struct {
	mu     sync.Mutex
	handed []handoff
	got    chan handoff
}

func (e *fakeEngine) Handover(_, url string, conns int, _ func(context.Context) (string, error)) {
	h := handoff{url, conns}
	e.mu.Lock()
	e.handed = append(e.handed, h)
	e.mu.Unlock()
	e.got <- h
}

func (e *fakeEngine) Pause(string)        {}
func (e *fakeEngine) Resume(string)       {}
func (e *fakeEngine) Remove(string, bool) {}

func (e *fakeEngine) handoffs() []handoff {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.handed)
}

var _ ownlogin.Downloader = (*fakeEngine)(nil)

type updates struct {
	mu  sync.Mutex
	all []core.Update
}

func (u *updates) add(_ string, up core.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all = append(u.all, up)
}

func (u *updates) list() []core.Update {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.all)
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
		if all := ups.list(); len(all) > 0 && all[len(all)-1].Status == core.StatusError {
			return all[len(all)-1]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the download never settled: %+v", ups.list())
	return core.Update{}
}

func newBackend(f *fake) (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	b := NewBackend(f.client(), eng, ups.add)
	b.inspectPause = 0
	return b, eng, ups
}

func TestEveryLinkIsNamedSizedAndCheckedWithoutALogin(t *testing.T) {
	f := newFake(t)
	live := f.add(false)
	b, _, _ := newBackend(f)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{live, "https://filecat.net/f/gone1", "https://example.com/f/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Harbour Lights.mkv", Size: 1610612736},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v\nwant      %+v", got, want)
	}
}

func TestALinkIsClaimedOnlyWhileAPremiumLoginIsThere(t *testing.T) {
	f := newFake(t)
	b, _, _ := newBackend(f)
	r := Resolver{Backend: b}
	link := "https://filecat.net/f/" + uid
	if r.Match(link) {
		t.Error("a link is claimed without a login")
	}
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Checked || !st.Premium || !st.Expiry.Equal(until) {
		t.Errorf("status = %+v, want premium until %v", st, until)
	}
	if !r.Match(link) || r.LoginHost() != Site {
		t.Error("a premium login does not claim the link at its own row")
	}
}

func TestAFreeAccountIsCheckedAndLeavesTheLinksToTheFreeClient(t *testing.T) {
	f := newFake(t)
	f.premium = false
	b, _, _ := newBackend(f)
	b.SetLogin(email, password)
	if st := b.Check(context.Background()); !st.Checked || st.Premium || st.Refused {
		t.Errorf("status = %+v, want a checked login without premium", st)
	}
	if b.Ready() {
		t.Error("a free account still claims links")
	}
}

func TestAWrongPasswordIsTurnedDown(t *testing.T) {
	f := newFake(t)
	b, _, _ := newBackend(f)
	b.SetLogin(email, "wrong")
	if st := b.Check(context.Background()); !st.Refused || !strings.Contains(st.Err, "turned the login down") {
		t.Errorf("status = %+v, want the login refused", st)
	}
}

func TestAPremiumDownloadGetsTheLinkAtOnceOnTheSession(t *testing.T) {
	f := newFake(t)
	link := f.add(false)
	b, eng, ups := newBackend(f)
	b.SetLogin(email, password)

	b.Download("t1", link, nil, 8)
	h := awaitHandoff(t, eng)
	if h.url != "https://"+fullLink || h.conns != 8 {
		t.Errorf("handed on %s over %d connections, want the premium link over 8", h.url, h.conns)
	}
	if !slices.ContainsFunc(ups.list(), func(u core.Update) bool { return u.Name == "Harbour Lights.mkv" && u.Size == 1610612736 }) {
		t.Errorf("the task never got the file's name and size: %+v", ups.list())
	}
	if got := f.headers.Get("X-URL"); got != "https://filecat.net/f/"+uid {
		t.Errorf("X-URL = %q, want the file's page", got)
	}
	if got := f.headers.Get("Origin"); got != "https://filecat.net" {
		t.Errorf("Origin = %q, want the site", got)
	}
}

func TestAnEndedSessionIsSignedInAgain(t *testing.T) {
	f := newFake(t)
	link := f.add(false)
	b, eng, _ := newBackend(f)
	b.SetLogin(email, password)
	b.Check(context.Background())
	f.forget()

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if f.signIns != 2 {
		t.Errorf("signed in %d times, want once more after the session ended", f.signIns)
	}
}

type freeHarness struct {
	mu       sync.Mutex
	answers  []string
	captchas []hoster.Captcha
	slept    time.Duration
}

func (h *freeHarness) solve(_ context.Context, _ string, c hoster.Captcha) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.captchas = append(h.captchas, c)
	a := h.answers[0]
	if len(h.answers) > 1 {
		h.answers = h.answers[1:]
	}
	return a, nil
}

func (h *freeHarness) sleep(_ context.Context, d time.Duration) error {
	h.mu.Lock()
	h.slept += d
	h.mu.Unlock()
	return nil
}

func newFreeBackend(f *fake, answers ...string) (*FreeBackend, *fakeEngine, *updates, *freeHarness) {
	eng := &fakeEngine{got: make(chan handoff, 4)}
	ups := &updates{}
	h := &freeHarness{answers: answers}
	b := NewFreeBackend(f.client(), eng, ups.add)
	b.Solve, b.Sleep = h.solve, h.sleep
	return b, eng, ups, h
}

func TestAFreeDownloadSitsOutTheCountdownThenAnswersTheRecaptcha(t *testing.T) {
	f := newFake(t)
	link := f.add(false)
	b, eng, _, h := newFreeBackend(f, answer)

	b.Download("t1", link, nil, 8)
	got := awaitHandoff(t, eng)
	if got.conns != 1 || got.url != "https://"+freeLink {
		t.Errorf("handed on %s over %d connections, want the free link over one", got.url, got.conns)
	}
	if h.slept != 31*time.Second {
		t.Errorf("slept %v, want the 30 s countdown and a second on top", h.slept)
	}
	want := hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: "example-site-key", PageURL: "https://filecat.net/f/" + uid}
	if len(h.captchas) != 1 || h.captchas[0].Kind != want.Kind || h.captchas[0].SiteKey != want.SiteKey || h.captchas[0].PageURL != want.PageURL {
		t.Errorf("captchas = %+v, want %+v", h.captchas, want)
	}
	if f.sessions != 1 {
		t.Errorf("opened %d sessions, want one", f.sessions)
	}
}

func TestAWrongAnswerIsAskedAgainOnAFreshRequest(t *testing.T) {
	f := newFake(t)
	link := f.add(false)
	b, eng, _, h := newFreeBackend(f, "nope", answer)

	b.Download("t1", link, nil, 1)
	awaitHandoff(t, eng)
	if len(h.captchas) != 2 || f.sessions != 2 {
		t.Errorf("asked %d captchas over %d sessions, want two of each", len(h.captchas), f.sessions)
	}
}

func TestTheDailyLimitIsSatOutBetweenFreeDownloads(t *testing.T) {
	f := newFake(t)
	f.reject = "ip_daily_downloads_limit"
	link := f.add(false)
	b, eng, ups, h := newFreeBackend(f, answer)

	b.Download("t1", link, nil, 1)
	u := awaitSettled(t, ups)
	if u.Reason != core.ReasonLimit || u.Retry != limitWait || !strings.Contains(u.Err, "daily downloads limit") {
		t.Errorf("settled as %+v, want the daily limit retried after %v", u, limitWait)
	}
	if h.slept != 3*limitWait || len(eng.handoffs()) > 0 {
		t.Errorf("slept %v and handed %d links, want three pauses and nothing handed", h.slept, len(eng.handoffs()))
	}
}

func TestAFreeDownloadThatCannotGoAheadFailsWithItsCause(t *testing.T) {
	for _, c := range []struct {
		name    string
		add     bool
		premium bool
		answer  string
		want    core.Reason
	}{
		{name: "gone", answer: answer, want: core.ReasonGone},
		{name: "premium only", add: true, premium: true, answer: answer, want: core.ReasonAuth},
		{name: "wrong answer", add: true, answer: "nope", want: core.ReasonCaptcha},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			link := "https://filecat.net/f/" + uid
			if c.add {
				link = f.add(c.premium)
			}
			b, eng, ups, _ := newFreeBackend(f, c.answer)

			b.Download("t1", link, nil, 1)
			if u := awaitSettled(t, ups); u.Reason != c.want {
				t.Errorf("settled as %+v, want %q", u, c.want)
			}
			if len(eng.handoffs()) > 0 {
				t.Error("a failed download reached the engine")
			}
		})
	}
}

func TestTheFreeClientClaimsEveryFileLinkBelowTheDebridServices(t *testing.T) {
	r := FreeResolver{}
	if !r.Match("https://filecat.net/f/"+uid) || r.Match("https://filecat.net/pricing") {
		t.Error("the free client claims the wrong links")
	}
	if r.Info().Prio != 42 || (Resolver{}).Info().Prio != 60 {
		t.Errorf("prios = %d and %d, want 42 free and 60 premium", r.Info().Prio, (Resolver{}).Info().Prio)
	}
	res, err := r.Resolve(context.Background(), resolver.Request{URL: "http://www.filecat.net/f/" + uid + "/a.bin"})
	if err != nil || res.DirectURL != "https://filecat.net/f/"+uid || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}
