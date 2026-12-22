package alfafile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	email    = "john@example.com"
	password = "hunter2"
	token    = "token-of-john"
)

// fakeAlfafile answers as the API documentation and the link checker do.
type fakeAlfafile struct {
	srv *httptest.Server

	mu      sync.Mutex
	premium bool
	left    int64
	files   map[string]File
	busy    string
	logins  int
}

func newFake(t *testing.T) *fakeAlfafile {
	f := &fakeAlfafile{premium: true, left: 20 << 30, files: map[string]File{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAlfafile) reply(w http.ResponseWriter, status int, details string, response any) {
	var d any
	if details != "" {
		d = details
	}
	json.NewEncoder(w).Encode(map[string]any{"response": response, "status": status, "details": d})
}

func (f *fakeAlfafile) user() map[string]any {
	var end any
	if f.premium {
		end = time.Now().AddDate(0, 1, 0).Unix()
	}
	return map[string]any{"email": email, "is_premium": f.premium, "premium_end_time": end, "state": 1,
		"traffic": map[string]int64{"total": 50 << 30, "left": f.left}}
}

func (f *fakeAlfafile) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	if r.URL.Path == "/link_checker" {
		var rows strings.Builder
		for _, link := range strings.Split(r.PostForm.Get("links"), "\n") {
			fl, ok := f.files[strings.TrimPrefix(link, "https://alfafile.net/file/")]
			if !ok {
				fmt.Fprintf(&rows, `<tr><td class="cell"></td><td>%s</td><td></td><td></td><td class="status"><img src="/img/sep6.png" alt="Not found" title="Not found"/></td><td class="cell"></td></tr>`, link)
				continue
			}
			fmt.Fprintf(&rows, `<tr><td class="cell"></td><td>%s</td><td>%s</td><td>%.1f MB</td><td class="status"><img src="/img/sep5.png" alt="Active" title="Active"/></td><td class="cell"></td></tr>`,
				link, fl.Name, float64(fl.Size)/(1<<20))
		}
		fmt.Fprintf(w, `<html><table class="payouts-table"><thead><tr><th class="period" colspan="2">URL</th><th>Name</th><th>Size</th><th colspan="2">Status</th></tr></thead><tbody>%s</tbody></table></html>`, rows.String())
		return
	}
	method := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if method != "user/login" && r.PostForm.Get("token") != token {
		f.reply(w, 401, "Unauthorized. Token doesn't exist", nil)
		return
	}
	switch method {
	case "user/login":
		if r.PostForm.Get("login") != email || r.PostForm.Get("password") != password {
			f.reply(w, 401, "Unauthorized. Wrong login or password.", nil)
			return
		}
		f.logins++
		f.reply(w, 200, "", map[string]any{"token": token, "user": f.user()})
	case "user/info":
		f.reply(w, 200, "", map[string]any{"user": f.user()})
	case "file/info", "file/download":
		id := r.PostForm.Get("file_id")
		fl, ok := f.files[id]
		switch {
		case !ok:
			f.reply(w, 404, fmt.Sprintf("File with file_id: '%s' doesn't exist", id), nil)
		case method == "file/info":
			f.reply(w, 200, "", map[string]any{"file": map[string]any{"file_id": id, "mode": 1, "name": fl.Name, "size": fl.Size}})
		case f.busy != "":
			f.reply(w, 409, f.busy, nil)
		default:
			f.reply(w, 200, "", map[string]string{"download_url": "http://a1.alfafile.net/dl/8j/" + fl.Name})
		}
	default:
		f.reply(w, 400, "Bad request.", nil)
	}
}

type handoff struct {
	url   string
	conns int
}

type fakeEngine struct{ got chan handoff }

func (e *fakeEngine) Handover(_, url string, conns int, _ func(context.Context) (string, error)) {
	e.got <- handoff{url, conns}
}
func (e *fakeEngine) Pause(string)        {}
func (e *fakeEngine) Resume(string)       {}
func (e *fakeEngine) Remove(string, bool) {}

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

func newBackend(f *fakeAlfafile) (*Backend, *fakeEngine, *updates) {
	eng := &fakeEngine{got: make(chan handoff, 2)}
	ups := &updates{}
	return NewBackend(NewClient(f.srv.URL, f.srv.Client()), eng, ups.add), eng, ups
}

func awaitFailure(t *testing.T, ups *updates) core.Update {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if u := ups.last(); u.Status == core.StatusError {
			return u
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the task never failed")
	return core.Update{}
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://alfafile.net/file/Gc":             "https://alfafile.net/file/Gc",
		"http://www.alfafile.net/file/9xQ2b/a.zip": "https://alfafile.net/file/9xQ2b",
		"https://alfafile.net/file/9xQ2b/":         "https://alfafile.net/file/9xQ2b",
	} {
		if got, ok := Normalize(raw); !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"https://alfafile.net/", "https://alfafile.net/folder/E", "https://example.com/file/Gc"} {
		if _, ok := Normalize(raw); ok {
			t.Errorf("Normalize(%q) claimed it", raw)
		}
	}
}

func TestAPremiumLoginDownloadsOnItsTokenOverFiveConnections(t *testing.T) {
	f := newFake(t)
	f.files["Gc"] = File{Name: "file_1.zip", Size: 2010338}
	b, eng, ups := newBackend(f)
	b.SetLogin(email, password)

	st := b.Check(context.Background())
	if !st.Checked || !st.Premium || st.TrafficLeft != 20<<30 || st.TrafficMax != 50<<30 || st.Expiry.IsZero() {
		t.Fatalf("status = %+v, want premium with its traffic", st)
	}
	if !(Resolver{Backend: b}).Match("https://alfafile.net/file/Gc") {
		t.Error("the resolver does not claim a link on a checked premium login")
	}
	b.Download("t1", "https://alfafile.net/file/Gc", nil, 8)
	select {
	case h := <-eng.got:
		if h.url != "http://a1.alfafile.net/dl/8j/file_1.zip" || h.conns != conns {
			t.Errorf("handed on %+v, want the download_url over %d connections", h, conns)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was handed to the engine")
	}
	ups.mu.Lock()
	named := slices.ContainsFunc(ups.all, func(u core.Update) bool { return u.Name == "file_1.zip" && u.Size == 2010338 })
	ups.mu.Unlock()
	if !named {
		t.Error("the task was never named")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.logins != 1 {
		t.Errorf("signed in %d times, want the token of the check reused", f.logins)
	}
}

func TestEveryFailureReadsAsItsCause(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeAlfafile)
		link  string
		want  core.Reason
	}{
		{"a missing file is gone", func(*fakeAlfafile) {}, "https://alfafile.net/file/Gh", core.ReasonGone},
		{"a free login is turned down", func(f *fakeAlfafile) { f.premium = false }, "https://alfafile.net/file/Gc", core.ReasonAuth},
		{"too little traffic is the limit", func(f *fakeAlfafile) { f.left = 10 }, "https://alfafile.net/file/Gc", core.ReasonLimit},
		{"a file held back is unavailable", func(f *fakeAlfafile) { f.busy = "Conflict. File temporarily unavailable." }, "https://alfafile.net/file/Gc", core.ReasonUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			f.files["Gc"] = File{Name: "file_1.zip", Size: 2010338}
			c.setup(f)
			b, _, ups := newBackend(f)
			b.SetLogin(email, password)
			b.Download("t1", c.link, nil, 1)
			if u := awaitFailure(t, ups); u.Reason != c.want {
				t.Errorf("failed as %+v, want %q", u, c.want)
			}
		})
	}
}

func TestAWaitBetweenDownloadsIsReadFromItsMinutes(t *testing.T) {
	err := classify(409, "Conflict. Delay between downloads must be not less than 60 minutes. Try again in 51 minutes.")
	var p *ownlogin.PauseError
	if !errors.As(err, &p) || p.Wait != 51*time.Minute {
		t.Errorf("classify = %v, want a pause of 51 minutes", err)
	}
}

func TestAWrongPasswordIsTurnedDownAndAnEndedTokenSignsInAgain(t *testing.T) {
	f := newFake(t)
	b, _, _ := newBackend(f)
	b.SetLogin(email, "wrong")
	if st := b.Check(context.Background()); !st.Refused {
		t.Errorf("status = %+v, want the login refused", st)
	}
	if !errors.Is(classify(401, "Unauthorized. Token doesn't exist"), errExpired) {
		t.Error("an unknown token does not read as an ended session")
	}
}

func TestTheLinkCheckerNamesEveryLinkWithoutALogin(t *testing.T) {
	f := newFake(t)
	f.files["Gc"] = File{Name: "file_1.zip", Size: 3 << 20}
	b, _, _ := newBackend(f)

	got := Resolver{Backend: b}.Inspect(context.Background(), []string{
		"https://alfafile.net/file/Gc",
		"https://example.com/x",
		"https://alfafile.net/file/A1b2C",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "file_1.zip", Size: 3 << 20},
		{},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}

func TestSizesAreReadAsTheSiteWritesThem(t *testing.T) {
	for s, want := range map[string]int64{"310452 B": 310452, "1.5 KB": 1536, "2,0 MB": 2 << 20, "1 GB": 1 << 30, "": 0} {
		if got := sizeOf(s); got != want {
			t.Errorf("sizeOf(%q) = %d, want %d", s, got, want)
		}
	}
}
