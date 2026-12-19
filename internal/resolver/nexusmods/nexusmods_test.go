package nexusmods

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/nexusmods/nmtest"
)

func fake(t *testing.T) (*nmtest.Server, Resolver) {
	srv := nmtest.New(t)
	c := NewClient(srv.URL, srv.Client())
	c.Key = func() string { return nmtest.Key }
	return srv, Resolver{Client: c}
}

func lanterns() nmtest.Mod {
	return nmtest.Mod{Name: "Harbour Lanterns", Files: []nmtest.File{
		{ID: 1000, Name: "Harbour Lanterns", FileName: "Harbour Lanterns-266-1-2-1797717224.7z", Body: make([]byte, 4096)},
		{ID: 1001, Name: "Brighter flames", FileName: "Brighter flames-266-1-0.7z", Category: "OPTIONAL", Body: make([]byte, 2048)},
		{ID: 900, Name: "Harbour Lanterns", FileName: "Harbour Lanterns-266-1-1.7z", Category: "OLD_VERSION", Body: make([]byte, 4000)},
		{ID: 800, Name: "Harbour Lanterns", FileName: "Harbour Lanterns-266-1-0.7z", Category: "ARCHIVED", Body: make([]byte, 3900)},
	}}
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000": "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000",
		"https://nexusmods.com/skyrimspecialedition/mods/266?file_id=1000&nmm=1":         "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000",
		"https://www.nexusmods.com/skyrimspecialedition/mods/266":                        "https://www.nexusmods.com/skyrimspecialedition/mods/266",
		"https://www.nexusmods.com/skyrimspecialedition/mods/266/?tab=files":             "https://www.nexusmods.com/skyrimspecialedition/mods/266",
		"http://www.nexusmods.com/stardewvalley/mods/2400?tab=description":               "https://www.nexusmods.com/stardewvalley/mods/2400",
	} {
		l, ok := parse(raw)
		if !ok || l.String() != want {
			t.Errorf("parse(%q) = %q, %v; want %q", raw, l, ok, want)
		}
	}
	for _, raw := range []string{
		"https://www.nexusmods.com/",
		"https://www.nexusmods.com/skyrimspecialedition",
		"https://www.nexusmods.com/skyrimspecialedition/mods/trending",
		"https://www.nexusmods.com/games/skyrimspecialedition",
		"https://users.nexusmods.com/auth/sign_in",
		"https://example.com/skyrimspecialedition/mods/266",
	} {
		if _, ok := parse(raw); ok {
			t.Errorf("parse(%q) claimed it", raw)
		}
	}
}

func TestLinksAreLeftToOthersWithoutAKey(t *testing.T) {
	_, r := fake(t)
	link := "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000"
	if !r.Match(link) || r.LoginHost() != "nexusmods.com" {
		t.Errorf("with a key Match = %v, LoginHost = %q", r.Match(link), r.LoginHost())
	}
	r.Client.Key = func() string { return "" }
	if r.Match(link) || r.LoginHost() != "" {
		t.Errorf("without a key Match = %v, LoginHost = %q; want the link left alone", r.Match(link), r.LoginHost())
	}
}

func TestAModOpensIntoItsCurrentFilesUnderItsName(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())

	got, err := r.List(context.Background(), mod, "")
	want := []resolver.Listing{
		{URL: mod + "?tab=files&file_id=1000", Name: "Harbour Lanterns-266-1-2-1797717224.7z", Size: 4096, Folder: "Harbour Lanterns"},
		{URL: mod + "?tab=files&file_id=1001", Name: "Brighter flames-266-1-0.7z", Size: 2048, Folder: "Harbour Lanterns"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestAFileLinkYieldsNoListing(t *testing.T) {
	_, r := fake(t)
	if got, err := r.List(context.Background(), "https://www.nexusmods.com/skyrimspecialedition/mods/266?tab=files&file_id=1000", ""); got != nil || err != nil {
		t.Errorf("List = %+v, %v; want nothing", got, err)
	}
}

func TestInspectNamesAndSizesEveryFile(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())

	got := r.Inspect(context.Background(), []string{mod + "?tab=files&file_id=1001", mod + "?tab=files&file_id=4242", mod})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Brighter flames-266-1-0.7z", Size: 2048},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
}

func TestAPremiumKeyDownloadsFromThePreferredMirror(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())

	l, err := r.Client.Unlock(context.Background(), mod+"?tab=files&file_id=1001", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.URL, "/cdn/skyrimspecialedition/266/1001?md5=") || l.Name != "Brighter flames-266-1-0.7z" || l.Size != 2048 {
		t.Errorf("Unlock = %+v", l)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if len(body) != 2048 {
		t.Errorf("the link fetched %d bytes", len(body))
	}
}

func TestAKeyWithoutPremiumIsTurnedDown(t *testing.T) {
	srv, r := fake(t)
	srv.Premium = false
	mod := srv.Add("skyrimspecialedition", 266, lanterns())

	var ref *hoster.Refusal
	if _, err := r.Client.Unlock(context.Background(), mod+"?tab=files&file_id=1000", ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth || !strings.Contains(ref.Msg, "premium") {
		t.Errorf("Unlock = %v, want a refusal naming premium", err)
	}
}

func TestAWrongKeyIsTurnedDown(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())
	r.Client.Key = func() string { return "not-the-key" }

	var ref *hoster.Refusal
	if _, err := r.Client.Unlock(context.Background(), mod+"?tab=files&file_id=1000", ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("Unlock = %v, want a refusal", err)
	}
}

func TestAFileOrModThatIsGoneIsTold(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())

	if _, err := r.Client.Unlock(context.Background(), mod+"?tab=files&file_id=4242", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown file gave %v, want gone", err)
	}
	if _, err := r.List(context.Background(), "https://www.nexusmods.com/skyrimspecialedition/mods/9999", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown mod gave %v, want gone", err)
	}
}

func TestTheHourlyLimitWaitsUntilItsReset(t *testing.T) {
	srv, r := fake(t)
	mod := srv.Add("skyrimspecialedition", 266, lanterns())
	srv.Limited, srv.Reset = true, time.Now().Add(20*time.Minute)

	var w *hoster.WaitError
	_, err := r.Client.Unlock(context.Background(), mod+"?tab=files&file_id=1000", "")
	if !errors.As(err, &w) || w.Wait < 18*time.Minute || w.Wait > 22*time.Minute || w.Reason != core.ReasonLimit {
		t.Errorf("Unlock = %v, want a wait of about twenty minutes", err)
	}
}
