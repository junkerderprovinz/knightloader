package fourshared

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

const fileLink = "https://www.4shared.com/file/A9rxrrTt"

// newSite serves /file/A9rxrrTt as a file and every other id as gone, with
// the 404 4shared answers it with. change rewrites the file page.
func newSite(t *testing.T, change func(string) string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("4langcookie"); err != nil || c.Value != "en" {
			t.Errorf("%s was asked for without the English page", r.URL.Path)
		}
		name := "file.html"
		if r.URL.Path != "/file/A9rxrrTt" {
			name = "gone.html"
			w.WriteHeader(http.StatusNotFound)
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		page := string(b)
		if change != nil && name == "file.html" {
			page = change(page)
		}
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newClient(srv *httptest.Server, slept *time.Duration) *Client {
	c := NewClient(srv.URL, srv.Client())
	c.Sleep = func(_ context.Context, d time.Duration) error {
		if slept != nil {
			*slept += d
		}
		return nil
	}
	return c
}

func TestFileLinksAreClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.4shared.com/file/A9rxrrTt":                                       fileLink,
		"http://www.4shared.com/audio/A9rxrrTt/01Chahargah-Mastiye_Asheghan-T.htm":    fileLink,
		"http://www.4shared.com/get/A9rxrrTt/01Chahargah-Mastiye_Asheghan-T.htm":      fileLink,
		"https://4shared.com/account/video/hO2HRB0Z/clip.html":                        "https://www.4shared.com/file/hO2HRB0Z",
		"https://www.4s.io/mp3/E_cXqDno/song.htm":                                     "https://www.4shared.com/file/E_cXqDno",
		"https://www.4shared-china.com/rar/t0YTy9Et/pack.html?locale=de":              "https://www.4shared.com/file/t0YTy9Et",
		"http://www.4shared.com/file/109571739/5be926a4/Shqiperia_po_ndryshon.html": "",
		"https://www.4shared.com/folder/AbCdEf12/stuff.html":                          "",
		"https://dc716.4shared.com/download/A9rxrrTt/x.wma":                           "",
		"https://example.com/file/A9rxrrTt":                                           "",
	} {
		got, ok := Normalize(raw)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestTheFilePageNamesAndSizesTheFile(t *testing.T) {
	srv := newSite(t, nil)
	pause := InspectPause
	InspectPause = 0
	t.Cleanup(func() { InspectPause = pause })
	r := Resolver{Client: newClient(srv, nil)}

	got := r.Inspect(context.Background(), []string{fileLink, "https://www.4shared.com/file/gone0000", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "01chahargah-mastiye asheghan-the drunkenness of lovers(radio orchestra no.1;gh.banan;poem-navab safa).wma", Size: 1863 << 10},
		{Availability: core.AvailOffline},
		{},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAFreeDownloadWaitsOutThePagesCountdownForItsLink(t *testing.T) {
	srv := newSite(t, nil)
	var slept time.Duration
	l, err := newClient(srv, &slept).Unlock(context.Background(), fileLink, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://dc716.4shared.com/download/A9rxrrTt/01chahargah-mastiye_asheghan-t.wma?tsid=20261219-000000-00000000&sbsr=0000000000000000000000000000000000&bip=MTkyLjAuMi4x&lgfp=30"
	if l.URL != want || l.Size != 1863<<10 || l.Headers["Referer"] != srv.URL+"/file/A9rxrrTt" {
		t.Errorf("Unlock = %+v, want %s", l, want)
	}
	if slept != 20*time.Second {
		t.Errorf("waited %v before the download, want the page's 20 s", slept)
	}
}

func TestAGoneFileIsGone(t *testing.T) {
	srv := newSite(t, nil)
	if _, err := newClient(srv, nil).Unlock(context.Background(), "https://www.4shared.com/file/gone0000", ""); !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestASpentFreeTrafficWaitsAnHour(t *testing.T) {
	for name, change := range map[string]func(string) string{
		"flag": func(p string) string {
			return strings.Replace(p, `id="jsFreeUserTrafficLimitExceeded" value="false"`, `id="jsFreeUserTrafficLimitExceeded" value="true"`, 1)
		},
		"message": func(p string) string {
			return strings.Replace(p, "<body>", `<body><div class="limitErrorMsg"><span>The download limit has been reached.</span></div>`, 1)
		},
	} {
		srv := newSite(t, change)
		_, err := newClient(srv, nil).Unlock(context.Background(), fileLink, "")
		var w *hoster.WaitError
		if !errors.As(err, &w) || w.Wait != time.Hour || w.Reason != core.ReasonLimit {
			t.Errorf("%s: Unlock = %v, want a wait of an hour", name, err)
		}
	}
}

func TestAFileForSignedInUsersIsRefused(t *testing.T) {
	srv := newSite(t, func(p string) string {
		p = strings.Replace(p, `id="jsDirectDownloadLink" value="https://dc716.4shared.com/download/`, `id="jsDirectDownloadLink" value="`, 1)
		return strings.Replace(p, "<body>", "<body><div>You should log in to download this file.</div>", 1)
	})
	_, err := newClient(srv, nil).Unlock(context.Background(), fileLink, "")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("Unlock = %v, want a refusal for the login", err)
	}
}

func TestAFileLockedWithAPasswordIsRefused(t *testing.T) {
	srv := newSite(t, func(p string) string {
		return strings.Replace(p, "<body>", `<body><form name="theForm">Please enter a password to access this file</form>`, 1)
	})
	_, err := newClient(srv, nil).Unlock(context.Background(), fileLink, "sesame")
	var r *hoster.Refusal
	if !errors.As(err, &r) || r.Reason != core.ReasonAuth {
		t.Errorf("Unlock = %v, want a refusal for the password", err)
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	res, err := Resolver{}.Resolve(context.Background(), resolver.Request{URL: "http://www.4shared.com/get/A9rxrrTt/x.htm"})
	if err != nil || res.DirectURL != fileLink {
		t.Errorf("Resolve = %+v, %v; want %s", res, err, fileLink)
	}
}
