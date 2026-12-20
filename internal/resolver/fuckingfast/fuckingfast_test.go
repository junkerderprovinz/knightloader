package fuckingfast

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

const part = "https://fuckingfast.co/l4kpo9mhuo1v#Lighthouse_Keeper_--_fitgirl-repacks.site_--_.part01.rar"

func TestFileLinksAreClaimedAndWrittenWithoutTheirName(t *testing.T) {
	for raw, want := range map[string]string{
		part:                                     "https://fuckingfast.co/l4kpo9mhuo1v",
		"http://www.fuckingfast.co/l4kpo9mhuo1v": "https://fuckingfast.co/l4kpo9mhuo1v",
		"https://fuckingfast.co/l4kpo9mhuo1v/":   "https://fuckingfast.co/l4kpo9mhuo1v",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://fuckingfast.co/",
		"https://fuckingfast.co/l4kpo9mhuo",
		"https://fuckingfast.co/f/l4kpo9mhuo1v/go",
		"https://fuckingfast.co/dl/l4kpo9mhuo1v",
		"https://fuckingfast.net/l4kpo9mhuo1v",
		"https://example.com/l4kpo9mhuo1v",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestAPartIsNamedAfterItsLinkBeforeAnythingIsAsked(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: part})
	if err != nil || res.DirectURL != part || res.Name != "Lighthouse_Keeper_--_fitgirl-repacks.site_--_.part01.rar" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
}

// fake is a stand-in for FuckingFast: the file pages in their two forms,
// the button's htmx answer with HX-Redirect and the pages that refuse.
type fake struct {
	*httptest.Server
	pages *template.Template

	mu sync.Mutex
	// files maps an id to its name. A name in scripted gets the older page,
	// whose script opens the link.
	files    map[string]string
	scripted map[string]bool
	limit    bool
	posts    []*http.Request
}

func newFake(t *testing.T) *fake {
	f := &fake{files: map[string]string{}, scripted: map[string]bool{}, pages: template.Must(template.ParseGlob("testdata/*.html"))}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fake) client() *Client { return NewClient(f.URL, f.Client()) }

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.Trim(r.URL.Path, "/")
	if f.limit {
		_ = f.pages.ExecuteTemplate(w, "limit.html", nil)
		return
	}
	if id, ok := strings.CutPrefix(path, "f/"); ok && r.Method == http.MethodPost {
		id = strings.TrimSuffix(id, "/go")
		f.posts = append(f.posts, r)
		if r.Header.Get("HX-Request") != "true" || f.files[id] == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("HX-Redirect", f.URL+"/dl/"+id+"-signed")
		return
	}
	name := f.files[path]
	if name == "" {
		w.WriteHeader(http.StatusNotFound)
		_ = f.pages.ExecuteTemplate(w, "gone.html", nil)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "ff_session", Value: "s-" + path, Path: "/"})
	page := "file.html"
	if f.scripted[path] {
		page = "script.html"
	}
	_ = f.pages.ExecuteTemplate(w, page, map[string]string{
		"ID": path, "Name": html.EscapeString(name), "Size": "476.84 MB", "Direct": f.URL + "/dl/" + path + "-old",
	})
}

func TestTheButtonsAnswerBringsThePartWithThePagesSession(t *testing.T) {
	f := newFake(t)
	f.files["l4kpo9mhuo1v"] = "Lighthouse Keeper (part 1)"

	l, err := f.client().Unlock(context.Background(), part, "")
	if err != nil {
		t.Fatal(err)
	}
	page := f.URL + "/l4kpo9mhuo1v"
	if l.URL != f.URL+"/dl/l4kpo9mhuo1v-signed" || l.Name != "Lighthouse_Keeper_--_fitgirl-repacks.site_--_.part01.rar" || l.Size != 500002980 {
		t.Errorf("link = %+v, want the signed address, the link's name and the page's size", l)
	}
	if l.Headers["Referer"] != page || l.Headers["Cookie"] != "ff_session=s-l4kpo9mhuo1v" {
		t.Errorf("headers = %v, want the page as referer and its session", l.Headers)
	}
	if len(f.posts) != 1 || f.posts[0].Header.Get("HX-Current-URL") != page {
		t.Errorf("the button was posted %d times, without the page htmx names", len(f.posts))
	}
}

func TestTheOlderPageHandsOutTheLinkItsScriptOpens(t *testing.T) {
	f := newFake(t)
	f.files["untqjmsy57xu"] = "Setup.exe"
	f.scripted["untqjmsy57xu"] = true

	l, err := f.client().Unlock(context.Background(), "https://fuckingfast.co/untqjmsy57xu", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != f.URL+"/dl/untqjmsy57xu-old" || l.Name != "Setup.exe" || len(f.posts) != 0 {
		t.Errorf("link = %+v after %d posts, want the script's link and the page's name", l, len(f.posts))
	}
}

func TestAGoneFileAndTheRateLimitFailWithTheirReasons(t *testing.T) {
	f := newFake(t)
	if _, err := f.client().Unlock(context.Background(), "https://fuckingfast.co/zz9yx8wv7u6t", ""); !hoster.IsGone(err) {
		t.Errorf("err = %v, want the file gone", err)
	}
	f.files["l4kpo9mhuo1v"] = "a.rar"
	f.limit = true
	var w *hoster.WaitError
	if _, err := f.client().Unlock(context.Background(), part, ""); !errors.As(err, &w) || w.Wait != limitWait || w.Reason != core.ReasonLimit {
		t.Errorf("err = %v, want a wait for the rate limit", err)
	}
}

func TestInspectNamesEveryPartAfterItsLink(t *testing.T) {
	InspectPause = time.Millisecond
	f := newFake(t)
	f.files["l4kpo9mhuo1v"] = "Lighthouse Keeper"
	f.files["untqjmsy57xu"] = "Setup.exe"

	got := Resolver{Client: f.client()}.Inspect(context.Background(), []string{
		part, "https://fuckingfast.co/untqjmsy57xu", "https://fuckingfast.co/zz9yx8wv7u6t", "https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Lighthouse_Keeper_--_fitgirl-repacks.site_--_.part01.rar", Size: 500002980},
		{Availability: core.AvailOnline, Name: "Setup.exe", Size: 500002980},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
