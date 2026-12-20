package transferit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transferit/ittest"
)

// The token for the password "sesame" on the transfer T0VxKswnwLBa, worked
// out with Python's hashlib the way the web client derives it.
const sesameToken = "ZIZOHduocuGhnKEJi3iNJ1LHgAACuH7_N3TcdoNPKjs"

func holiday() *ittest.Transfer {
	return &ittest.Transfer{Title: "Holiday", Nodes: []ittest.Node{
		{Handle: "root0001", Name: "Holiday", Folder: true},
		{Handle: "file0001", Parent: "root0001", Name: "beach.jpg", Body: []byte("beach")},
		{Handle: "fold0001", Parent: "root0001", Name: "videos", Folder: true},
		{Handle: "file0002", Parent: "fold0001", Name: "waves.mp4", Body: []byte("waves!")},
	}}
}

func TestEveryTransferLinkIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://transfer.it/t/5rX4PK41WDoB":                "https://transfer.it/t/5rX4PK41WDoB",
		"http://www.transfer.it/t/5rX4PK41WDoB/":            "https://transfer.it/t/5rX4PK41WDoB",
		"https://transfer.it/t/5rX4PK41WDoB?x=1":            "https://transfer.it/t/5rX4PK41WDoB",
		"https://transfer.it/t/5rX4PK41WDoB#file=file0001":  "https://transfer.it/t/5rX4PK41WDoB#file=file0001",
		"https://transfer.it/t/Zm9vYmFyYmF6cXV4cXV1eA_long": "https://transfer.it/t/Zm9vYmFyYmF6cXV4cXV1eA_long",
	} {
		got, ok := Normalize(raw)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"https://transfer.it/",
		"https://transfer.it/t/short",
		"https://transfer.it/start",
		"https://mega.nz/t/5rX4PK41WDoB",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestATransferOpensIntoOneRowPerFileUnderItsFolders(t *testing.T) {
	srv := ittest.New(t)
	srv.Add("5rX4PK41WDoB", holiday())
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}
	const link = "https://transfer.it/t/5rX4PK41WDoB"

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: link + "#file=file0001", Name: "beach.jpg", Size: 5, Folder: "Holiday"},
		{URL: link + "#file=file0002", Name: "waves.mp4", Size: 6, Folder: "Holiday/videos"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
	if files, err := r.List(context.Background(), got[0].URL, ""); err != nil || files != nil {
		t.Errorf("a file link listed %+v, %v; want nothing", files, err)
	}

	info := r.Inspect(context.Background(), []string{got[1].URL, link + "#file=nothere", link, "https://transfer.it/t/notThereAtAll"})
	if !slices.Equal(info, []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "waves.mp4", Size: 6},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOnline, Name: "Holiday"},
		{Availability: core.AvailOffline},
	}) {
		t.Errorf("Inspect = %+v", info)
	}
}

func TestAFileUnlocksToTheAddressMEGAServesItPlainFrom(t *testing.T) {
	srv := ittest.New(t)
	srv.Add("5rX4PK41WDoB", holiday())
	c := NewClient(srv.URL, srv.Client())

	l, err := c.Unlock(context.Background(), "https://transfer.it/t/5rX4PK41WDoB#file=file0002", "")
	if err != nil || l.URL != srv.URL+"/dl/file0002" || l.Name != "waves.mp4" || l.Size != 6 {
		t.Fatalf("Unlock = %+v, %v", l, err)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if _, err := c.Unlock(context.Background(), "https://transfer.it/t/5rX4PK41WDoB", ""); err == nil {
		t.Error("a transfer of two files unlocked as one download")
	}
	for _, q := range srv.Queries() {
		if q != "domain=transferit&v=3" && q != "domain=transferit&v=3&x=5rX4PK41WDoB" {
			t.Errorf("an API call went out with %q", q)
		}
	}
}

func TestATransferOfOneFileDownloadsFromItsOwnLink(t *testing.T) {
	srv := ittest.New(t)
	srv.Add("1ho6DDxXRZxS", &ittest.Transfer{Title: "notes", Nodes: []ittest.Node{
		{Handle: "root0002", Name: "notes", Folder: true},
		{Handle: "file0003", Parent: "root0002", Name: "notes.txt", Body: []byte("hello")},
	}})
	l, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://transfer.it/t/1ho6DDxXRZxS", "")
	if err != nil || l.Name != "notes.txt" || l.Size != 5 {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
}

func TestALockedTransferOpensWithTheLinkPasswordOnly(t *testing.T) {
	srv := ittest.New(t)
	tr := holiday()
	tr.Token = sesameToken
	srv.Add("T0VxKswnwLBa", tr)
	c := NewClient(srv.URL, srv.Client())
	r := Resolver{Client: c}
	const link = "https://transfer.it/t/T0VxKswnwLBa"

	var ref *hoster.Refusal
	if _, err := r.List(context.Background(), link, ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("List without a password = %v, want a refusal for the password", err)
	}
	if _, err := r.List(context.Background(), link, "wrong"); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("List with a wrong password = %v, want a refusal for the password", err)
	}
	if files, err := r.List(context.Background(), link, " sesame "); err != nil || len(files) != 2 {
		t.Errorf("List with the password = %+v, %v", files, err)
	}
	if l, err := c.Unlock(context.Background(), link+"#file=file0001", "sesame"); err != nil || l.Name != "beach.jpg" {
		t.Errorf("Unlock with the password = %+v, %v", l, err)
	}
	if info := r.Inspect(context.Background(), []string{link}); info[0] != (resolver.LinkInfo{Availability: core.AvailOnline}) {
		t.Errorf("Inspect of a locked transfer = %+v, want it there and unnamed", info[0])
	}
}

func TestASpentQuotaWaitsInsteadOfFailing(t *testing.T) {
	srv := ittest.New(t)
	srv.Add("5rX4PK41WDoB", holiday())
	srv.SpendQuota(600)
	_, err := NewClient(srv.URL, srv.Client()).Unlock(context.Background(), "https://transfer.it/t/5rX4PK41WDoB#file=file0001", "")
	var w *hoster.WaitError
	if !errors.As(err, &w) || w.Reason != core.ReasonLimit || w.Wait.Seconds() != 600 {
		t.Errorf("Unlock = %v, want a wait of ten minutes for the quota", err)
	}
}

func TestAnExpiredTransferIsGone(t *testing.T) {
	expired, err := os.ReadFile("testdata/expired.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(expired) }))
	defer srv.Close()
	r := Resolver{Client: NewClient(srv.URL, srv.Client())}
	if _, err := r.Client.Unlock(context.Background(), "https://transfer.it/t/17gC7K4xEJKT", ""); !hoster.IsGone(err) {
		t.Errorf("Unlock = %v, want it gone", err)
	}
	if info := r.Inspect(context.Background(), []string{"https://transfer.it/t/17gC7K4xEJKT"}); info[0].Availability != core.AvailOffline {
		t.Errorf("Inspect = %+v, want it offline", info[0])
	}
}

func TestResolvingAsksNothing(t *testing.T) {
	srv := ittest.New(t)
	res, err := Resolver{Client: NewClient(srv.URL, srv.Client())}.Resolve(context.Background(), resolver.Request{URL: "http://www.transfer.it/t/5rX4PK41WDoB/"})
	if err != nil || res.DirectURL != "https://transfer.it/t/5rX4PK41WDoB" {
		t.Errorf("Resolve = %+v, %v", res, err)
	}
	if len(srv.Queries()) != 0 {
		t.Errorf("Resolve asked the API %v", srv.Queries())
	}
}
