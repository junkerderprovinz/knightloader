package archiveorg

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/archiveorg/iatest"
)

func fake(t *testing.T) (*iatest.Server, Resolver) {
	srv := iatest.New(t)
	return srv, Resolver{Client: NewClient(srv.URL, srv.Client())}
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://archive.org/details/harbour-tapes":                                "https://archive.org/download/harbour-tapes",
		"http://www.archive.org/details/harbour-tapes/":                            "https://archive.org/download/harbour-tapes",
		"https://archive.org/details/harbour-book/page/n5/mode/2up":                "https://archive.org/download/harbour-book",
		"https://archive.org/compress/harbour-tapes/formats=FLAC&file=/x.zip":      "https://archive.org/download/harbour-tapes",
		"https://archive.org/details/harbour-tapes/side%20a.flac":                  "https://archive.org/download/harbour-tapes/side%20a.flac",
		"https://archive.org/embed/harbour-tapes":                                  "https://archive.org/download/harbour-tapes",
		"https://archive.org/download/harbour-tapes/live/side%20a.flac":            "https://archive.org/download/harbour-tapes/live/side%20a.flac",
		"https://ia801201.us.archive.org/3/items/harbour-tapes/live/side%20a.flac": "https://archive.org/download/harbour-tapes/live/side%20a.flac",
	} {
		if got, ok := Normalize(raw); !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://archive.org/",
		"https://archive.org/about/",
		"https://archive.org/details/",
		"https://archive.org/details/@john",
		"https://archive.org/search?query=harbour",
		"https://web.archive.org/web/2020/https://example.com/a.zip",
		"https://example.com/details/harbour-tapes",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func names(ls []resolver.Listing) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Folder+"/"+l.Name)
	}
	slices.Sort(out)
	return out
}

func TestAnItemOpensIntoWhatWasUploadedToIt(t *testing.T) {
	srv, r := fake(t)
	srv.Add("harbour-tapes", iatest.Item{Title: "Harbour / Tapes", MediaType: "audio", Files: map[string]iatest.File{
		"side a.flac":      {Source: "original", Format: "Flac", Body: "flac"},
		"side a.mp3":       {Source: "derivative", Format: "VBR MP3", Body: "mp3"},
		"live/side b.flac": {Source: "original", Format: "Flac", Body: "longer"},
	}})

	got, err := r.List(context.Background(), "https://archive.org/details/harbour-tapes", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Harbour - Tapes/live/side b.flac", "Harbour - Tapes/side a.flac"}; !slices.Equal(names(got), want) {
		t.Errorf("the item opens into %v, want %v", names(got), want)
	}
	if i := slices.IndexFunc(got, func(l resolver.Listing) bool { return l.Name == "side b.flac" }); i < 0 ||
		got[i].Size != 6 || got[i].URL != "https://archive.org/download/harbour-tapes/live/side%20b.flac" {
		t.Errorf("the listing is %+v, want side b with its size and link", got)
	}

	got, err = r.List(context.Background(), "https://archive.org/download/harbour-tapes/live/", "")
	if want := []string{"Harbour - Tapes/live/side b.flac"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("one folder opens into %v, %v; want %v", names(got), err, want)
	}
	got, err = r.List(context.Background(), "https://archive.org/download/harbour-tapes/side%20a.mp3", "")
	if len(got) != 0 || err != nil {
		t.Errorf("a file link opens into %v, %v; want it staged as itself", got, err)
	}
}

func TestAnItemMadeFromATorrentOpensIntoTheTorrentsFiles(t *testing.T) {
	srv, r := fake(t)
	srv.Add("film", iatest.Item{Title: "Film", MediaType: "movies", Files: map[string]iatest.File{
		"film.torrent":     {Source: "original", Format: "BitTorrent", Body: "d8"},
		"film_torrent.txt": {Source: "derivative", Format: "BitTorrentContents", Original: "film.torrent", Body: "list"},
		"Content/film.avi": {Source: "derivative", Format: "Cinepack", Original: "film.torrent", Body: "video"},
		"Content/film.ogv": {Source: "derivative", Format: "Ogg Video", Original: "Content/film.avi", Body: "small"},
	}})
	got, err := r.List(context.Background(), "https://archive.org/details/film", "")
	if want := []string{"Film/Content/film.avi"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("the item opens into %v, %v; want %v", names(got), err, want)
	}
}

func TestAnItemThatHoldsNoFilesToFetchSaysWhy(t *testing.T) {
	srv, r := fake(t)
	srv.Add("harbours", iatest.Item{Title: "Harbours", MediaType: "collection"})
	srv.Add("a-book", iatest.Item{Title: "A Book", MediaType: "texts", Collection: []string{"internetarchivebooks", "inlibrary"},
		Files: map[string]iatest.File{"scan.tar": {Source: "original", Format: "Single Page Original JP2 Tar", Body: "x", Kept: true}}})
	for id, want := range map[string]error{"harbours": errCollection, "a-book": errLent} {
		link := "https://archive.org/details/" + id
		if _, err := r.List(context.Background(), link, ""); !errors.Is(err, want) {
			t.Errorf("%s opens with %v, want %v", id, err, want)
		}
		if _, err := r.Client.Unlock(context.Background(), link, ""); !errors.Is(err, want) {
			t.Errorf("%s downloads with %v, want %v", id, err, want)
		}
	}
	if _, err := r.List(context.Background(), "https://archive.org/details/gone", ""); !hoster.IsGone(err) {
		t.Errorf("an item that is not there answers %v, want it gone", err)
	}
}

func TestTheFilesOfOneItemAreNamedWithOneQuestion(t *testing.T) {
	srv, r := fake(t)
	srv.Add("harbour-tapes", iatest.Item{Title: "Harbour Tapes", Files: map[string]iatest.File{
		"live/side a.flac": {Source: "original", Format: "Flac", Body: "flac"},
		"side b.flac":      {Source: "original", Format: "Flac", Body: "longer"},
	}})
	got := r.Inspect(context.Background(), []string{
		"https://archive.org/download/harbour-tapes/live/side%20a.flac",
		"https://archive.org/download/harbour-tapes/side%20b.flac",
		"https://archive.org/download/harbour-tapes/side%20c.flac",
		"https://archive.org/details/harbour-tapes",
		"https://archive.org/download/gone/x.zip",
		"https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "side a.flac", Size: 4},
		{Availability: core.AvailOnline, Name: "side b.flac", Size: 6},
		{Availability: core.AvailOffline},
		{},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if n := srv.Asked(); n != 2 {
		t.Errorf("two items took %d questions", n)
	}
}

// fetch downloads l the way the engine does.
func fetch(t *testing.T, l hoster.Link) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, l.URL, nil)
	for k, v := range l.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func membersItem() iatest.Item {
	return iatest.Item{Title: "Radio", Files: map[string]iatest.File{
		"open.html":   {Source: "original", Format: "HTML", Body: "<p>open"},
		"members.mp3": {Source: "original", Format: "VBR MP3", Body: "members only", Members: true},
		"kept.mp3":    {Source: "original", Format: "VBR MP3", Body: "kept", Kept: true},
	}}
}

func TestAnOpenFileDownloadsWithoutSigningIn(t *testing.T) {
	srv, r := fake(t)
	srv.Add("radio", membersItem())
	r.Client.Login.SetLogin(iatest.Email, iatest.Password)
	l, err := r.Client.Unlock(context.Background(), "https://archive.org/download/radio/open.html", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := fetch(t, l); got != "<p>open" || l.Name != "open.html" {
		t.Errorf("the link %+v brings %q", l, got)
	}
	if n := srv.SignIns(); n != 0 {
		t.Errorf("an open file took %d sign-ins", n)
	}
	if _, err := r.Client.Unlock(context.Background(), "https://archive.org/download/radio/no.mp3", ""); !hoster.IsGone(err) {
		t.Errorf("a file that is not there answers %v, want it gone", err)
	}
}

func TestAFileForSignedInVisitorsGoesOutOnTheLogin(t *testing.T) {
	srv, r := fake(t)
	srv.Add("radio", membersItem())
	const members = "https://archive.org/download/radio/members.mp3"
	if _, err := r.Client.Unlock(context.Background(), members, ""); !errors.Is(err, errNeedsLogin) {
		t.Errorf("without a login it answers %v, want %v", err, errNeedsLogin)
	}

	r.Client.Login.SetLogin(iatest.Email, iatest.Password)
	for range 2 {
		l, err := r.Client.Unlock(context.Background(), members, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := fetch(t, l); got != "members only" || l.Size != 12 {
			t.Errorf("the login's link %+v brings %q", l, got)
		}
	}
	if _, err := r.Client.Unlock(context.Background(), "https://archive.org/download/radio/kept.mp3", ""); !errors.Is(err, errKeptBack) {
		t.Errorf("a file kept from everybody answers %v, want %v", err, errKeptBack)
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("three downloads took %d sign-ins, want one", n)
	}
	if r.LoginHost() != Site {
		t.Error("a login the archive took does not rank the client at its row")
	}
}

func TestALoginTheArchiveTurnsDownIsNotTriedAgain(t *testing.T) {
	srv, r := fake(t)
	srv.Add("radio", membersItem())
	r.Client.Login.SetLogin(iatest.Email, "wrong")
	for range 2 {
		var refusal *hoster.Refusal
		_, err := r.Client.Unlock(context.Background(), "https://archive.org/download/radio/members.mp3", "")
		if !errors.As(err, &refusal) || refusal.Reason != core.ReasonAuth || !strings.Contains(refusal.Msg, "password") {
			t.Errorf("a wrong password answers %v, want it named", err)
		}
	}
	if n := srv.SignIns(); n != 1 {
		t.Errorf("the wrong password went out %d times, want once", n)
	}
	if st := r.Client.Login.Status(); !st.Refused || r.LoginHost() != "" {
		t.Errorf("the login stands as %+v, want it refused", st)
	}
}

func TestATroubledSignInSaysNothingAboutTheLogin(t *testing.T) {
	srv, r := fake(t)
	r.Client.Login.SetLogin(iatest.Email, iatest.Password)
	srv.Refuse("internal_error")
	if st := r.Client.Login.Check(context.Background()); st.Checked {
		t.Errorf("an archive in trouble leaves %+v, want the login unchecked", st)
	}
	srv.Refuse("account_not_verified")
	if st := r.Client.Login.Check(context.Background()); !st.Refused || !st.Activate {
		t.Errorf("an unverified account leaves %+v, want it waiting for the mailed link", st)
	}
}
