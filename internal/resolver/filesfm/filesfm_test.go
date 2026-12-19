package filesfm

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/filesfm/fftest"
)

func fake(t *testing.T) (*fftest.Server, Resolver) {
	srv := fftest.New(t)
	return srv, Resolver{Client: NewClient(srv.URL, srv.URL, srv.Client())}
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://files.fm/f/t88rskuyc9":                        "https://files.fm/f/t88rskuyc9",
		"https://es.files.fm/f/t88rskuyc9":                     "https://files.fm/f/t88rskuyc9",
		"https://files.fm/KDCRemodeling/f/wfp5fm3map":          "https://files.fm/f/wfp5fm3map",
		"https://fv5-2.files.fm/down.php?i=t88rskuyc9&n=a.pdf": "https://files.fm/f/t88rskuyc9",
		"https://files.fm/u/weq6dwf5yj#/view/p26xwpzggq":       "https://files.fm/f/p26xwpzggq",
		"https://files.fm/u/6x2qw2baeyhxfc2n":                  "https://files.fm/u/6x2qw2baeyhxfc2n",
		"https://de.files.fm/u/6x2qw2baeyhxfc2n?view=gallery":  "https://files.fm/u/6x2qw2baeyhxfc2n",
		"https://failiem.lv/u/6x2qw2baeyhxfc2n":                "https://files.fm/u/6x2qw2baeyhxfc2n",
		"http://www.failiem.lv/f/t88rskuyc9":                   "https://files.fm/f/t88rskuyc9",
	} {
		l, ok := parse(raw)
		if !ok || l.String() != want {
			t.Errorf("parse(%q) = %q, %v; want %q", raw, l, ok, want)
		}
	}
	for _, raw := range []string{
		"https://files.fm/",
		"https://files.fm/pricing",
		"https://files.fm/f/",
		"https://files.fm/f/NOT-A-HASH",
		"https://api.files.fm/api/docs/filesfm_api_v2.md",
		"https://example.com/f/t88rskuyc9",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestAFileIsNamedAndSizedFromItsPage(t *testing.T) {
	srv, r := fake(t)
	link := srv.AddFile("t88rskuyc9", fftest.File{Name: "Harbour plan - Month 4.pdf", Body: make([]byte, 1234)})

	got := r.Inspect(context.Background(), []string{link, "https://files.fm/f/zq9zq9zq9z", "https://files.fm/u/6x2qw2baeyhxfc2n", "https://example.com/x"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Harbour plan - Month 4.pdf", Size: 1234},
		{Availability: core.AvailOffline},
		{},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}

func TestAFileDownloadsThroughTheDownloadScript(t *testing.T) {
	srv, r := fake(t)
	link := srv.AddFile("t88rskuyc9", fftest.File{Name: "notes.txt", Body: []byte("tide tables")})

	l, err := r.Client.Unlock(context.Background(), link, "")
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != srv.URL+"/down.php?i=t88rskuyc9" || l.Name != "notes.txt" || l.Size != 11 {
		t.Errorf("Unlock = %+v", l)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "tide tables" {
		t.Errorf("the link fetched %q", body)
	}
}

func TestAFileThatIsGoneIsTold(t *testing.T) {
	_, r := fake(t)
	if _, err := r.Client.Unlock(context.Background(), "https://files.fm/f/zq9zq9zq9z", ""); !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want gone", err)
	}
}

func TestAFolderOpensIntoItsFilesAndSubfolders(t *testing.T) {
	srv, r := fake(t)
	srv.AddFile("mpudax3pafjfgmyy", fftest.File{Name: "recording.mp4", Body: make([]byte, 64)})
	srv.AddFile("p26xwpzggq", fftest.File{Name: "map.png", Body: make([]byte, 8)})
	srv.AddFolder("c8d3f7h2j9k4m6np", fftest.Folder{Name: "Maps", Items: []string{"p26xwpzggq"}})
	link := srv.AddFolder("6x2qw2baeyhxfc2n", fftest.Folder{Name: "Harbour", Items: []string{"mpudax3pafjfgmyy", "c8d3f7h2j9k4m6np"}})

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: "https://files.fm/f/mpudax3pafjfgmyy", Name: "recording.mp4", Size: 64, Folder: "6x2qw2baeyhxfc2n"},
		{URL: "https://files.fm/f/p26xwpzggq", Name: "map.png", Size: 8, Folder: "6x2qw2baeyhxfc2n/Maps"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
	for _, a := range srv.Asked() {
		if strings.HasPrefix(a, "/u/") {
			t.Errorf("asked for the folder page %s, which the listing makes needless", a)
		}
	}
}

func TestAFileLinkInsideAFolderYieldsNoListing(t *testing.T) {
	_, r := fake(t)
	if got, err := r.List(context.Background(), "https://files.fm/u/weq6dwf5yj#/view/p26xwpzggq", ""); got != nil || err != nil {
		t.Errorf("List = %+v, %v; want nothing", got, err)
	}
}

func TestAFolderThatIsGoneOrLockedIsTold(t *testing.T) {
	srv, r := fake(t)
	locked := srv.AddFolder("k7m2q9r4t6v8w3xy", fftest.Folder{Name: "Private", Locked: true})

	if _, err := r.List(context.Background(), "https://files.fm/u/zq9zq9zq9zq9zq9z", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown folder gave %v, want gone", err)
	}
	var ref *hoster.Refusal
	if _, err := r.List(context.Background(), locked, ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("a locked folder gave %v, want a refusal", err)
	}
}
