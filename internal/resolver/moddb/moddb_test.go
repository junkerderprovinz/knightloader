package moddb

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/moddb/mdtest"
)

const page = "/mods/brutal-doom/downloads/brutal-doom-v21-beta"

func fake(t *testing.T) (*mdtest.Server, Resolver) {
	srv := mdtest.New(t)
	return srv, Resolver{Client: NewClient(srv.URL, srv.Client())}
}

func brutal() mdtest.File {
	return mdtest.File{ID: "95667", Title: "Brutal Doom v21", Name: "brutalv21.rar", Body: bytes.Repeat([]byte("rar!"), 1200)}
}

func TestEveryLinkFormIsClaimed(t *testing.T) {
	for _, raw := range []string{
		"https://www.moddb.com/mods/brutal-doom/downloads/brutal-doom-v21-beta",
		"https://moddb.com/games/doom/downloads/doom-shareware",
		"https://www.moddb.com/games/half-life-2/addons/cinematic-mod/downloads/cm-2013",
		"https://www.moddb.com/downloads/beta-particles",
		"https://www.moddb.com/downloads/start/95667",
		"https://www.moddb.com/downloads/start/95667/all",
	} {
		if !(Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = false", raw)
		}
	}
	for _, raw := range []string{
		"https://www.moddb.com/",
		"https://www.moddb.com/mods/brutal-doom",
		"https://www.moddb.com/mods/brutal-doom/downloads",
		"https://www.moddb.com/mods/brutal-doom/downloads/add",
		"https://www.moddb.com/mods/brutal-doom/downloads/feed/rss.xml",
		"https://www.moddb.com/downloads/mirror/95667/136/a42f7a1f4fbec5b19591ece7f9811034",
		"https://www.indiedb.com/games/foo/downloads/bar",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestAFileDownloadsFromWhereItsMirrorLinkRedirects(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(page, brutal())

	l, err := r.Client.Unlock(context.Background(), link, "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "brutalv21.rar" || l.Size != 4800 || !strings.Contains(l.URL, "/dl/95667/brutalv21.rar?st=") {
		t.Errorf("Unlock = %+v", l)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if len(body) != 4800 {
		t.Errorf("the link fetched %d bytes", len(body))
	}
	asked := srv.Asked()
	if len(asked) < 3 || asked[0] != "GET "+page || asked[1] != "GET /downloads/start/95667" || !strings.HasPrefix(asked[2], "GET /downloads/mirror/95667/136/") {
		t.Errorf("asked %v, want the file page, its start page and the mirror link", asked)
	}
}

func TestAStartLinkSkipsTheFilePage(t *testing.T) {
	srv, r := fake(t)
	srv.Add(page, brutal())

	l, err := r.Client.Unlock(context.Background(), "https://www.moddb.com/downloads/start/95667", "")
	if err != nil || l.Name != "brutalv21.rar" || l.URL == "" {
		t.Fatalf("Unlock = %+v, %v", l, err)
	}
	for _, a := range srv.Asked() {
		if a == "GET "+page {
			t.Errorf("read the file page for a start link")
		}
	}
}

func TestAFileThatIsGoneIsTold(t *testing.T) {
	_, r := fake(t)
	if _, err := r.Client.Unlock(context.Background(), "https://www.moddb.com"+page, ""); !hoster.IsGone(err) {
		t.Errorf("a missing file page gave %v, want gone", err)
	}
	if _, err := r.Client.Unlock(context.Background(), "https://www.moddb.com/downloads/start/1", ""); !hoster.IsGone(err) {
		t.Errorf("a missing start page gave %v, want gone", err)
	}
}

func TestInspectNamesAndSizesAFileFromItsPage(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(page, brutal())

	got := r.Inspect(context.Background(), []string{link, "https://www.moddb.com/downloads/start/95667", "https://www.moddb.com/downloads/gone-file"})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "brutalv21.rar", Size: 4800},
		{Availability: core.AvailOnline, Name: "brutalv21.rar"},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}
