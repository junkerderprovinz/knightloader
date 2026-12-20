package pcloud

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const (
	fileCode   = "XZR9gLXZWREwfp3svoRW1WNKY0H5bFxaufkk"
	folderCode = "XZ7Bww5ZoKb93VNf7ISOdR5UzVo6JzBLs7AX"
	lockedCode = "XZdjuv0ZtabS8BN58thUiE8FGjznajoMc6Qy"
	busyCode   = "XZpzNWXZSCkVs6BKd5RzyNhoRzfJCJoaqSok"
	goneCode   = "XZgHNWXZkdvT8L18drSSgLP9vqBIDmbPreD7"
)

// api answers showpublink and getpublinkdownload from the fixtures in
// testdata, the way pCloud's API does for one region.
type api struct {
	*httptest.Server
	mu      sync.Mutex
	queries []string
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newAPI(t *testing.T, codes map[string]string) *api {
	a := &api{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.queries = append(a.queries, r.URL.Path+"?"+r.URL.RawQuery)
		a.mu.Unlock()
		q := r.URL.Query()
		code := q.Get("code")
		name, ok := codes[code]
		if !ok {
			w.Write(fixture(t, "invalid.json"))
			return
		}
		if code == lockedCode {
			switch q.Get("linkpassword") {
			case "":
				w.Write([]byte(`{"result": 2258}`))
				return
			case "sesame":
			default:
				w.Write([]byte(`{"result": 1125}`))
				return
			}
		}
		switch r.URL.Path {
		case "/showpublink":
			w.Write(fixture(t, name))
		case "/getpublinkdownload":
			if q.Get("fileid") == "" || q.Get("forcedownload") != "1" {
				w.Write([]byte(`{"result": 1000}`))
				return
			}
			w.Write(fixture(t, "download.json"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) seen() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.queries)
}

func newClient(t *testing.T) (*Client, *api, *api) {
	us := newAPI(t, map[string]string{
		fileCode: "file.json", folderCode: "folder.json", lockedCode: "file.json",
		busyCode: "limit.json", goneCode: "deleted.json",
	})
	eu := newAPI(t, map[string]string{fileCode: "file.json"})
	return NewClient(us.URL, eu.URL, us.Client()), us, eu
}

func TestEveryLinkFormIsClaimedAndWrittenForItsRegion(t *testing.T) {
	for raw, want := range map[string]string{
		"https://u.pcloud.link/publink/show?code=" + fileCode:                    "https://u.pcloud.link/publink/show?code=" + fileCode,
		"http://my.pcloud.com/publink/show?code=" + fileCode:                     "https://u.pcloud.link/publink/show?code=" + fileCode,
		"https://my.pcloud.com/#page=publink&code=" + fileCode:                   "https://u.pcloud.link/publink/show?code=" + fileCode,
		"https://pc.cd/publink/show?code=" + fileCode:                            "https://u.pcloud.link/publink/show?code=" + fileCode,
		"https://e.pcloud.link/publink/show?code=" + fileCode + "&x=1":           "https://e.pcloud.link/publink/show?code=" + fileCode,
		"https://e1.pcloud.com/#page=publink&code=" + fileCode:                   "https://e.pcloud.link/publink/show?code=" + fileCode,
		"https://u.pcloud.link/publink/show?code=" + folderCode + "#file=618280": "https://u.pcloud.link/publink/show?code=" + folderCode + "#file=618280",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://www.pcloud.com/",
		"https://u.pcloud.link/publink/show",
		"https://my.pcloud.com/#page=filemanager",
		"https://pcloud.example.com/publink/show?code=" + fileCode,
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestAFileIsNamedAndUnlockedThroughThePublicLinkAPI(t *testing.T) {
	c, _, _ := newClient(t)
	r := Resolver{Client: c}

	got := r.Inspect(context.Background(), []string{
		"https://u.pcloud.link/publink/show?code=" + fileCode,
		"https://u.pcloud.link/publink/show?code=" + goneCode,
		"https://u.pcloud.link/publink/show?code=XZnotThere",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "rife_1_4_converted.pth", Size: 42044281},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}

	l, err := c.Unlock(context.Background(), "https://my.pcloud.com/publink/show?code="+fileCode, "")
	const dl = "https://p-lux2.pcloud.com/D4ZnUJfcaZ03fBJm7ZZZRQLAJkZ2ZZFoRZkZyKkZ9zZF4Z6TZdjuv0ZvpDU7j2BzDpML6spNL7duXzy7X8y/rife_1_4_converted.pth"
	if err != nil || l.URL != dl || l.Name != "rife_1_4_converted.pth" || l.Size != 42044281 {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
	if _, err := c.Unlock(context.Background(), "https://u.pcloud.link/publink/show?code="+goneCode, ""); !hoster.IsGone(err) {
		t.Errorf("a deleted link unlocked with %v, want it gone", err)
	}
}

func TestAEuropeanLinkAsksTheEuropeanAPI(t *testing.T) {
	c, us, eu := newClient(t)
	if _, err := c.Unlock(context.Background(), "https://e.pcloud.link/publink/show?code="+fileCode, ""); err != nil {
		t.Fatal(err)
	}
	if len(us.seen()) != 0 || len(eu.seen()) != 2 {
		t.Errorf("asked the US API %v and the European one %v", us.seen(), eu.seen())
	}
}

func TestAFolderOpensIntoEveryFileUnderItsFolders(t *testing.T) {
	c, _, _ := newClient(t)
	r := Resolver{Client: c}
	link := "https://u.pcloud.link/publink/show?code=" + folderCode

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: link + "#file=618279", Name: "readme.txt", Size: 12, Folder: "models"},
		{URL: link + "#file=618280", Name: "rife_1_4_converted.pth", Size: 42044281, Folder: "models/weights"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
	if info := r.Inspect(context.Background(), []string{got[1].URL, link + "#file=1"}); !slices.Equal(info, []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "rife_1_4_converted.pth", Size: 42044281},
		{Availability: core.AvailOffline},
	}) {
		t.Errorf("Inspect of the folder's files = %+v", info)
	}
	if _, err := c.Unlock(context.Background(), link, ""); err == nil {
		t.Error("a folder unlocked as one download")
	}
	if files, err := r.List(context.Background(), got[0].URL, ""); err != nil || files != nil {
		t.Errorf("a file link listed %+v, %v; want nothing", files, err)
	}
	if files, err := r.List(context.Background(), "https://u.pcloud.link/publink/show?code="+fileCode, ""); err != nil || files != nil {
		t.Errorf("a shared file listed %+v, %v; want nothing", files, err)
	}
}

func TestALockedLinkOpensWithTheLinkPasswordOnly(t *testing.T) {
	c, us, _ := newClient(t)
	link := "https://u.pcloud.link/publink/show?code=" + lockedCode
	var ref *hoster.Refusal
	if _, err := c.Unlock(context.Background(), link, ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("Unlock without a password = %v, want a refusal for the password", err)
	}
	if _, err := c.Unlock(context.Background(), link, "wrong"); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("Unlock with a wrong password = %v, want a refusal for the password", err)
	}
	if l, err := c.Unlock(context.Background(), link, "sesame"); err != nil || l.Name != "rife_1_4_converted.pth" {
		t.Errorf("Unlock with the password = %+v, %v", l, err)
	}
	if info := (Resolver{Client: c}).Inspect(context.Background(), []string{link}); info[0] != (resolver.LinkInfo{Availability: core.AvailOnline}) {
		t.Errorf("Inspect of a locked link = %+v, want it there and unnamed", info[0])
	}
	if q := us.seen(); !slices.Contains(q, "/getpublinkdownload?code="+lockedCode+"&fileid=26506152786&forcedownload=1&linkpassword=sesame") {
		t.Errorf("the password went to pCloud as %v", q)
	}
}

func TestALinkOverItsTrafficLimitWaitsInsteadOfFailing(t *testing.T) {
	c, _, _ := newClient(t)
	_, err := c.Unlock(context.Background(), "https://u.pcloud.link/publink/show?code="+busyCode, "")
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Reason != core.ReasonLimit {
		t.Errorf("Unlock = %v, want a wait for the limit", err)
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	c, us, _ := newClient(t)
	res, err := Resolver{Client: c}.Resolve(context.Background(), resolver.Request{URL: "https://my.pcloud.com/#page=publink&code=" + fileCode})
	if err != nil || res.DirectURL != "https://u.pcloud.link/publink/show?code="+fileCode {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
	if len(us.seen()) != 0 {
		t.Errorf("Resolve asked pCloud %v", us.seen())
	}
}
