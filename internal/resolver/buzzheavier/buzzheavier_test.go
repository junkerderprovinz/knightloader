package buzzheavier

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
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

func TestFileLinksOfEveryDomainAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://buzzheavier.com/5k85yhxnlu2v":      "https://buzzheavier.com/5k85yhxnlu2v",
		"http://www.buzzheavier.com/5k85yhxnlu2v/":  "https://buzzheavier.com/5k85yhxnlu2v",
		"https://bzzhr.co/5k85yhxnlu2v":             "https://buzzheavier.com/5k85yhxnlu2v",
		"https://bzzhr.to/2gtemvaqgfm32?ref=forum":  "https://buzzheavier.com/2gtemvaqgfm32",
		"https://buzzheavier.com/5k85yhxnlu2v#part": "https://buzzheavier.com/5k85yhxnlu2v",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://buzzheavier.com/",
		"https://buzzheavier.com/help",
		"https://buzzheavier.com/5k85yhxnlu2v/download",
		"https://ts.buzzheavier.com/d/5k85yhxnlu2v",
		"https://buzzheavier.org/5k85yhxnlu2v",
		"ftp://buzzheavier.com/5k85yhxnlu2v",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: "https://bzzhr.co/5k85yhxnlu2v"})
	if err != nil || res.DirectURL != "https://buzzheavier.com/5k85yhxnlu2v" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

const token = "Xbhx4Eo7jv"

// fake is a stand-in for BuzzHeavier: the file and folder pages, the htmx
// download link that answers with HX-Redirect and the download server.
type fake struct {
	*httptest.Server
	pages *template.Template

	mu      sync.Mutex
	files   map[string]string
	folders map[string]bool
	// busy answers every request with 429.
	busy bool
	asks []*http.Request
}

func newFake(t *testing.T) *fake {
	f := &fake{files: map[string]string{}, folders: map[string]bool{}, pages: template.Must(template.ParseFiles("testdata/file.html", "testdata/folder.html"))}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fake) client() *Client { return NewClient(f.URL, f.Client()) }

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 1 && f.folders[parts[0]]:
		_ = f.pages.ExecuteTemplate(w, "folder.html", nil)
	case len(parts) == 1 && f.files[parts[0]] != "":
		http.SetCookie(w, &http.Cookie{Name: "bh_session", Value: "s-" + parts[0], Path: "/"})
		_ = f.pages.ExecuteTemplate(w, "file.html", map[string]string{
			"ID": parts[0], "Name": html.EscapeString(f.files[parts[0]]), "Size": "4.0 KB", "Token": token,
		})
	case len(parts) == 2 && parts[1] == "download":
		f.asks = append(f.asks, r)
		if r.Header.Get("HX-Request") != "true" || r.URL.Query().Get("t") != token {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		to := "/d/" + parts[0]
		if r.URL.Query().Get("alt") == "true" {
			to += "?server=slow"
		}
		w.Header().Set("HX-Redirect", f.URL+to)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func TestTheHtmxLinkOfTheFastServerBringsTheFileWithThePagesSession(t *testing.T) {
	f := newFake(t)
	f.files["5k85yhxnlu2v"] = "Holiday & Friends.7z"

	l, err := f.client().Unlock(context.Background(), "https://bzzhr.co/5k85yhxnlu2v", "")
	if err != nil {
		t.Fatal(err)
	}
	page := f.URL + "/5k85yhxnlu2v"
	if l.URL != f.URL+"/d/5k85yhxnlu2v" || l.Name != "Holiday & Friends.7z" {
		t.Errorf("link = %+v, want the fast server's address and the page's name", l)
	}
	if l.Headers["Referer"] != page || l.Headers["Cookie"] != "bh_session=s-5k85yhxnlu2v" {
		t.Errorf("headers = %v, want the page as referer and its session", l.Headers)
	}
	if len(f.asks) != 1 || f.asks[0].Header.Get("HX-Current-URL") != page || f.asks[0].Referer() != page {
		t.Errorf("the download link was asked %d times, without the page htmx names", len(f.asks))
	}
}

func TestAGoneFileAndAFolderFailWithTheirReasons(t *testing.T) {
	f := newFake(t)
	f.folders["k3m9x2pq7v1a"] = true
	var r *hoster.Refusal

	_, err := f.client().Unlock(context.Background(), "https://buzzheavier.com/zz9yx8wv7u6t", "")
	if !hoster.IsGone(err) {
		t.Errorf("err = %v, want the file gone", err)
	}
	_, err = f.client().Unlock(context.Background(), "https://buzzheavier.com/k3m9x2pq7v1a", "")
	if !errors.As(err, &r) || r.Reason != core.ReasonUnsupported {
		t.Errorf("err = %v, want a folder refused as unsupported", err)
	}
}

func TestTooManyRequestsWaitsBeforeTheNextTry(t *testing.T) {
	f := newFake(t)
	f.files["5k85yhxnlu2v"] = "a.rar"
	f.busy = true
	var w *hoster.WaitError
	_, err := f.client().Unlock(context.Background(), "https://buzzheavier.com/5k85yhxnlu2v", "")
	if !errors.As(err, &w) || w.Wait != busyWait || w.Reason != core.ReasonLimit {
		t.Errorf("err = %v, want a wait", err)
	}
}

func TestAPageWithoutTheDownloadLinkIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><title>Just a file</title><body>Maintenance</body></html>"))
	}))
	t.Cleanup(srv.Close)
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://buzzheavier.com/5k85yhxnlu2v", "")
	if err == nil || hoster.IsGone(err) {
		t.Errorf("err = %v, want a page the client cannot read", err)
	}
}

func TestInspectNamesLiveFilesAndMarksGoneOnes(t *testing.T) {
	InspectPause = time.Millisecond
	f := newFake(t)
	f.files["5k85yhxnlu2v"] = "Lighthouse Keeper.rar"
	f.folders["k3m9x2pq7v1a"] = true

	got := Resolver{Client: f.client()}.Inspect(context.Background(), []string{
		"https://buzzheavier.com/5k85yhxnlu2v", "https://buzzheavier.com/zz9yx8wv7u6t",
		"https://buzzheavier.com/k3m9x2pq7v1a", "https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Lighthouse Keeper.rar"},
		{Availability: core.AvailOffline},
		{},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
