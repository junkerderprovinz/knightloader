package uploady

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs/xfstest"
)

//go:embed testdata/*.html
var testdata embed.FS

func pages(t *testing.T) fs.FS {
	sub, err := fs.Sub(testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestEveryDomainAndLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for in, want := range map[string]string{
		"https://uploady.io/3k8vq2zt5mna":                "https://uploady.io/3k8vq2zt5mna",
		"https://uploady.io/3k8vq2zt5mna/Fox.Badger.mkv": "https://uploady.io/3k8vq2zt5mna",
		"http://www.uploady.io/3K8VQ2ZT5MNA":             "https://uploady.io/3k8vq2zt5mna",
		"https://uploady.to/3k8vq2zt5mna":                "https://uploady.io/3k8vq2zt5mna",
		"https://uploadydl.com/3k8vq2zt5mna":             "",
		"https://uploady.io/?op=registration":            "",
		"https://uploady.io/3k8vq2zt5mn":                 "",
	} {
		got, ok := Site.Normalize(in)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// The free form goes in after the file page's two minutes, and only with the
// token the start of the countdown handed out.
func TestUploadysOwnPagesPassTheHosterChecks(t *testing.T) {
	xfstest.CheckHoster(t, xfstest.Hoster{Site: Site, Pages: pages(t), GoneStatus: http.StatusNotFound,
		Countdown: 2 * time.Minute, TrafficLeft: 20480 << 20})
}

func TestAnAddressThatDownloadedTooRecentlyWaitsAsLongAsTheSiteSays(t *testing.T) {
	const guest = " before starting another download. Upgrade to Premium to skip waiting times and download instantly."
	for _, c := range []struct {
		says string
		want time.Duration
	}{
		{"Delay between downloads must not be less than 15 minutes", 15 * time.Minute},
		{"Oops! As a Guest user, you must wait 1 hour, 29 minutes and 36 seconds" + guest, time.Hour + 29*time.Minute + 36*time.Second},
		{"<b>Oops!</b> As a Guest user, you must wait <b>2 hours</b>, <b>5 minutes</b> and <b>1 second</b>" + guest, 2*time.Hour + 5*time.Minute + time.Second},
		{"Oops! As a Guest user, you must wait 42 seconds" + guest, 42 * time.Second},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<html><body><div class="dp-note is-err">` + c.says + `</div></body></html>`))
		}))
		cl := xfs.NewClient(Site, srv.URL, srv.Client())

		_, err := cl.Open(context.Background(), cl.NewSession(), "https://uploady.io/3k8vq2zt5mna")
		srv.Close()
		var w *xfs.WaitError
		if !errors.As(err, &w) || w.Wait != c.want {
			t.Errorf("%q: Open = %v, want a wait of %s", c.says, err, c.want)
		}
	}
}

func TestAUsedUpDailyLimitPutsEveryFileOffForADayWithoutAnotherCaptcha(t *testing.T) {
	const limit = `<html><body><div class="dp-note is-err"><b>Oops!</b> You&#39;ve reached your daily bandwidth limit of <b>5 GB</b>. ` +
		`Upgrade to Premium for more bandwidth and faster downloads.</div></body></html>`
	srv := xfstest.New(t, Site.Host, fstest.MapFS{"link.html": {Data: []byte(limit)}})
	srv.Captcha(xfstest.Turnstile)
	updates := make(chan core.Update, 64)
	b := xfs.NewBackend(xfs.NewClient(Site, srv.URL, srv.Client()), nil, func(_ string, u core.Update) { updates <- u })
	b.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	captchas := make(chan string, 8)
	b.Solve = func(_ context.Context, id string, _ xfs.Captcha) (string, error) {
		captchas <- id
		return xfstest.Token, nil
	}

	for id, file := range map[string]string{"t1": "3k8vq2zt5mna", "t2": "7p4wn9xc2hfd"} {
		b.Download(id, srv.Add(file, xfstest.File{Name: file + ".bin", Body: make([]byte, 1024)}), nil, 1)
		u := awaitFailure(t, updates)
		if u.Reason != core.ReasonLimit || u.Final || u.Retry <= 23*time.Hour || u.Retry > 24*time.Hour {
			t.Errorf("%s ended with %+v, want another try in a day", id, u)
		}
	}
	if len(captchas) != 1 {
		t.Errorf("%d captchas asked, want the first file's alone", len(captchas))
	}
}

const usedUp = "You've reached your daily bandwidth limit of 5 GB."

// limited is a backend on a server of two files, with a clock the test moves.
type limited struct {
	*xfs.Backend
	srv      *xfstest.Server
	links    map[string]string
	updates  chan core.Update
	mu       sync.Mutex
	passed   time.Duration
	captchas []string
}

func newLimited(t *testing.T, onCaptcha func(*xfstest.Server)) *limited {
	l := &limited{srv: xfstest.New(t, Site.Host, nil), updates: make(chan core.Update, 64)}
	l.srv.Captcha(xfstest.Turnstile)
	l.links = map[string]string{
		"t1": l.srv.Add("3k8vq2zt5mna", xfstest.File{Name: "a.bin", Body: make([]byte, 1024)}),
		"t2": l.srv.Add("7p4wn9xc2hfd", xfstest.File{Name: "b.bin", Body: make([]byte, 1024)}),
	}
	l.Backend = xfs.NewBackend(xfs.NewClient(Site, l.srv.URL, l.srv.Client()), nil, func(_ string, u core.Update) { l.updates <- u })
	l.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	start := time.Now()
	l.Now = func() time.Time {
		l.mu.Lock()
		defer l.mu.Unlock()
		return start.Add(l.passed)
	}
	l.Solve = func(_ context.Context, id string, _ xfs.Captcha) (string, error) {
		l.mu.Lock()
		l.captchas = append(l.captchas, id)
		l.mu.Unlock()
		if onCaptcha == nil {
			return "", errors.New("nobody answers")
		}
		onCaptcha(l.srv)
		return xfstest.Token, nil
	}
	return l
}

// both starts the two files together and returns how each go ended.
func (l *limited) both(t *testing.T) []core.Update {
	for id, link := range l.links {
		l.Download(id, link, nil, 1)
	}
	return []core.Update{awaitFailure(t, l.updates), awaitFailure(t, l.updates)}
}

func (l *limited) pass(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.passed += d
}

func looksAgain(u core.Update) bool {
	return u.Reason == core.ReasonLimit && !u.Final && u.Retry > 0 && u.Retry <= 30*time.Minute
}

func TestADailyLimitTheFilePageShowsIsLookedAtAgainWithOneFileWithinHalfAnHour(t *testing.T) {
	l := newLimited(t, nil)
	l.srv.Refuse(usedUp)

	l.Download("t1", l.links["t1"], nil, 1)
	if u := awaitFailure(t, l.updates); !looksAgain(u) || u.KeepAddress {
		t.Errorf("the first file ended with %+v, want another look within half an hour and a new address welcome", u)
	}
	for round := range 3 {
		l.pass(31 * time.Minute)
		seen := len(l.srv.Requests())
		for _, u := range l.both(t) {
			if !looksAgain(u) || !u.KeepAddress {
				t.Errorf("round %d ended with %+v, want another look within half an hour on the same address", round, u)
			}
		}
		if n := len(l.srv.Requests()) - seen; n != 1 {
			t.Errorf("round %d took %d requests, want one", round, n)
		}
	}
	if len(l.captchas) != 0 {
		t.Errorf("captchas asked for %v, want none", l.captchas)
	}
}

func TestEveryFileGoesOnOnceTheFilePageNoLongerShowsTheDailyLimit(t *testing.T) {
	l := newLimited(t, nil)
	l.srv.Refuse(usedUp)
	l.both(t)

	l.srv.Refuse("")
	l.pass(31 * time.Minute)
	l.both(t)

	slices.Sort(l.captchas)
	if !slices.Equal(l.captchas, []string{"t1", "t2"}) {
		t.Errorf("captchas asked for %v, want both files on their way", l.captchas)
	}
}

func TestADailyLimitReachedAnewWelcomesANewAddressAgain(t *testing.T) {
	l := newLimited(t, nil)
	try := func(refusal string) core.Update {
		l.srv.Refuse(refusal)
		l.pass(31 * time.Minute)
		l.Download("t1", l.links["t1"], nil, 1)
		return awaitFailure(t, l.updates)
	}
	try(usedUp)
	try("")

	if u := try(usedUp); !looksAgain(u) || u.KeepAddress {
		t.Errorf("ended with %+v, want another look and a new address welcome", u)
	}
}

func TestADailyLimitMetAfterACaptchaIsLookedAtAgainIfTheFilePageShowsItToo(t *testing.T) {
	l := newLimited(t, func(srv *xfstest.Server) { srv.Refuse(usedUp) })

	l.Download("t1", l.links["t1"], nil, 1)
	if u := awaitFailure(t, l.updates); !looksAgain(u) {
		t.Errorf("ended with %+v, want another look within half an hour", u)
	}
	if len(l.captchas) != 1 {
		t.Errorf("%d captchas asked, want one", len(l.captchas))
	}
}

func awaitFailure(t *testing.T, updates <-chan core.Update) core.Update {
	t.Helper()
	for {
		select {
		case u := <-updates:
			if u.Status == core.StatusError {
				return u
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the download never ended")
		}
	}
}
