package uploadhaven

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const id = "7c3e9a1f05b24d68a9e0c4f1b2d3e5a6"

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://uploadhaven.com/download/" + id:           "https://uploadhaven.com/download/" + id,
		"http://www.uploadhaven.com/download/" + id + "/":  "https://uploadhaven.com/download/" + id,
		"https://uploadhaven.com/download/" + id + "?r=f9": "https://uploadhaven.com/download/" + id,
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://uploadhaven.com/",
		"https://uploadhaven.com/download/7c3e9a1f05b2",
		"https://uploadhaven.com/download/" + strings.ToUpper(id),
		"https://uploadhaven.com/account/register?file=" + id,
		"https://download161.uploadhaven.com/1/application/zip/x.zip?key=k",
		"https://example.com/download/" + id,
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: "http://www.uploadhaven.com/download/" + id})
	if err != nil || res.DirectURL != "https://uploadhaven.com/download/"+id || res.Connections != 1 {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

const (
	siteKey = "0x4AAAAAAEOwKWvRziUZN0oV"
	token   = "turnstile-answer"
)

// fake is a stand-in for UploadHaven: the file page with its free form and
// Turnstile widget, the form's answer, the page of a file that is gone and
// the redirect to /error the site sends a removed file's page to.
type fake struct {
	*httptest.Server
	pages *template.Template

	mu      sync.Mutex
	files   map[string]string
	removed map[string]bool
	seconds int
	noKey   bool
	posts   []url.Values
}

func newFake(t *testing.T) *fake {
	f := &fake{files: map[string]string{}, removed: map[string]bool{}, seconds: 15, pages: template.Must(template.ParseGlob("testdata/*.html"))}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

// client sleeps not at all and keeps every wait it was asked for.
func (f *fake) client(slept *[]time.Duration) *Client {
	c := NewClient(f.URL, f.Client())
	c.Sleep = func(_ context.Context, d time.Duration) error {
		*slept = append(*slept, d)
		return nil
	}
	return c
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/error" {
		_ = f.pages.ExecuteTemplate(w, "gone.html", nil)
		return
	}
	fid, ok := strings.CutPrefix(r.URL.Path, "/download/")
	switch {
	case !ok:
		http.NotFound(w, r)
		return
	case f.removed[fid]:
		http.Redirect(w, r, "/error", http.StatusFound)
		return
	case f.files[fid] == "":
		w.WriteHeader(http.StatusNotFound)
		_ = f.pages.ExecuteTemplate(w, "gone.html", nil)
		return
	}
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		f.posts = append(f.posts, r.PostForm)
		if c, err := r.Cookie("uploadhaven_session"); err == nil && c.Value == "s-"+fid &&
			r.PostForm.Get("type") == "free" && r.PostForm.Get("_token") == "csrf-"+fid &&
			(f.noKey || r.PostForm.Get("cf-turnstile-response") == token) {
			_ = f.pages.ExecuteTemplate(w, "link.html", map[string]string{"Link": f.URL + "/1/application/zip/" + fid + ".zip?key=k&amp;expire=1797379382"})
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "uploadhaven_session", Value: "s-" + fid, Path: "/"})
	key := siteKey
	if f.noKey {
		key = ""
	}
	_ = f.pages.ExecuteTemplate(w, "file.html", map[string]any{
		"ID": fid, "Action": f.URL + "/download/" + fid, "CSRF": "csrf-" + fid, "Claim": "claim-" + fid,
		"Name": html.EscapeString(f.files[fid]), "Size": "5.16 GB", "SiteKey": key, "Seconds": f.seconds, "Limited": f.seconds > 15,
	})
}

// answering returns an ask that answers every captcha with token and keeps
// what it was asked.
func answering(token string, asked *[]hoster.Captcha) func(context.Context, hoster.Captcha) (string, error) {
	return func(_ context.Context, c hoster.Captcha) (string, error) {
		*asked = append(*asked, c)
		return token, nil
	}
}

func TestTheFreeFormGoesBackWithTheTurnstileAnswerAfterTheCountdown(t *testing.T) {
	f := newFake(t)
	f.files[id] = "Harbour Lights.zip"
	var asked []hoster.Captcha
	var slept []time.Duration

	l, err := f.client(&slept).UnlockAsking(context.Background(), "https://uploadhaven.com/download/"+id, "", answering(token, &asked))
	if err != nil {
		t.Fatal(err)
	}
	page := f.URL + "/download/" + id
	if l.URL != f.URL+"/1/application/zip/"+id+".zip?key=k&expire=1797379382" || l.Conns != 1 || l.Name != "Harbour Lights.zip" || l.Size != 5540507812 {
		t.Errorf("link = %+v", l)
	}
	if l.Headers["Referer"] != page {
		t.Errorf("headers = %v, want the page as referer", l.Headers)
	}
	if len(asked) != 1 || asked[0].Kind != hoster.Turnstile || asked[0].SiteKey != siteKey || asked[0].PageURL != page {
		t.Errorf("asked %+v, want the page's widget", asked)
	}
	if len(slept) != 1 || slept[0] <= 15*time.Second || slept[0] > 15*time.Second+slack {
		t.Errorf("slept %v, want the page's fifteen seconds", slept)
	}
	if len(f.posts) != 1 || f.posts[0].Get("claim") != "claim-"+id || f.posts[0].Get("hash") == "" {
		t.Errorf("posts = %v, want the page's hidden fields along", f.posts)
	}
}

func TestARefusedAnswerIsAskedForAgainOnAFreshPage(t *testing.T) {
	f := newFake(t)
	f.files[id] = "a.zip"
	var asked []hoster.Captcha
	var slept []time.Duration

	_, err := f.client(&slept).UnlockAsking(context.Background(), "https://uploadhaven.com/download/"+id, "", answering("wrong", &asked))
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonCaptcha || len(asked) != maxCaptchaTries {
		t.Errorf("err = %v after %d answers, want a captcha refusal after %d", err, len(asked), maxCaptchaTries)
	}
}

func TestAPageWithoutAWidgetIsSentWithoutAnAnswer(t *testing.T) {
	f := newFake(t)
	f.files[id] = "a.zip"
	f.noKey = true
	var asked []hoster.Captcha
	var slept []time.Duration

	if _, err := f.client(&slept).UnlockAsking(context.Background(), "https://uploadhaven.com/download/"+id, "", answering(token, &asked)); err != nil || len(asked) != 0 {
		t.Errorf("err = %v after %d answers, want the link without a captcha", err, len(asked))
	}
}

func TestALongCountdownIsThePauseBetweenFreeDownloads(t *testing.T) {
	f := newFake(t)
	f.files[id] = "a.zip"
	f.seconds = 1800
	var asked []hoster.Captcha
	var slept []time.Duration

	_, err := f.client(&slept).UnlockAsking(context.Background(), "https://uploadhaven.com/download/"+id, "", answering(token, &asked))
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Wait != 30*time.Minute || w.Reason != core.ReasonLimit || len(asked) != 0 || len(slept) != 0 {
		t.Errorf("err = %v, want the task to wait the half hour out without a captcha", err)
	}
}

func TestAGoneAndARemovedFileAreBothGone(t *testing.T) {
	f := newFake(t)
	removed := "08f5d1d8e063dab88718dda75395478f"
	f.removed[removed] = true
	var slept []time.Duration
	for _, fid := range []string{"5bf7e6cc10940fa5b416016b05f28ad0", removed} {
		if _, err := f.client(&slept).Unlock(context.Background(), "https://uploadhaven.com/download/"+fid, ""); !hoster.IsGone(err) {
			t.Errorf("%s: err = %v, want the file gone", fid, err)
		}
	}
}

func TestNobodyToAnswerTheCaptchaFailsTheUnlock(t *testing.T) {
	f := newFake(t)
	f.files[id] = "a.zip"
	var slept []time.Duration
	if _, err := f.client(&slept).Unlock(context.Background(), "https://uploadhaven.com/download/"+id, ""); !errors.Is(err, hoster.ErrNoAnswer) {
		t.Errorf("err = %v, want no answer", err)
	}
}

func TestInspectNamesAndSizesLiveFilesAndMarksGoneOnes(t *testing.T) {
	InspectPause = time.Millisecond
	f := newFake(t)
	f.files[id] = "Harbour Lights.zip"
	var slept []time.Duration

	got := Resolver{Client: f.client(&slept)}.Inspect(context.Background(), []string{
		"https://uploadhaven.com/download/" + id, "https://uploadhaven.com/download/5bf7e6cc10940fa5b416016b05f28ad0", "https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Harbour Lights.zip", Size: 5540507812},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
