package transfernow

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/transfernow/tntest"
)

func fake(t *testing.T) (*tntest.Server, Resolver) {
	srv := tntest.New(t)
	return srv, Resolver{Client: NewClient(srv.URL, srv.Client())}
}

func photos() tntest.Transfer {
	return tntest.Transfer{Name: "Harbour photos", Files: []tntest.File{
		{ID: "7aDZU8", Name: "harbour-01.jpg", Body: make([]byte, 16)},
		{ID: "Qm3xP1", Name: "harbour-02.jpg", Body: []byte("\xff\xd8\xff\xe0")},
	}}
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR":                                  "https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR",
		"https://transfernow.net/dl/20261214AbCdEfGh":                                               "https://www.transfernow.net/dl/20261214AbCdEfGh",
		"https://flashlight.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR/":                          "https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR",
		"https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR#file=7aDZU8":                      "https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR#file=7aDZU8",
		"https://www.transfernow.net/fr/dltransfer?utm_source=20261214AbCdEfGh&utm_medium=HmFZ9GYR": "https://www.transfernow.net/dl/20261214AbCdEfGh/HmFZ9GYR",
	} {
		l, ok := parse(raw)
		if !ok || l.String() != want {
			t.Errorf("parse(%q) = %q, %v; want %q", raw, l, ok, want)
		}
	}
	for _, raw := range []string{
		"https://www.transfernow.net/",
		"https://www.transfernow.net/en/premium",
		"https://www.transfernow.net/dl/not-an-id",
		"https://www.transfernow.net/fr/dltransfer",
		"https://example.com/dl/20261214AbCdEfGh",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestTheMetadataOfTheLiveAPIIsRead(t *testing.T) {
	raw, err := os.ReadFile("testdata/metadata.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Name != "Harbour photos" || tr.Status != "ENABLED" || tr.NeedPassword || len(tr.Files) != 2 ||
		tr.Files[1] != (file{ID: "Qm3xP1", Name: "harbour-02.jpg", Size: 6811904}) {
		t.Errorf("decode = %+v", tr)
	}
}

func TestATransferOpensIntoOneRowPerFile(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("20261214AbCdEfGh", "HmFZ9GYR", photos())

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: link + "#file=7aDZU8", Name: "harbour-01.jpg", Size: 16, Folder: "Harbour photos"},
		{URL: link + "#file=Qm3xP1", Name: "harbour-02.jpg", Size: 4, Folder: "Harbour photos"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
	if asked := srv.Asked(); len(asked) != 1 || !strings.Contains(asked[0], "userSecret=HmFZ9GYR") {
		t.Errorf("asked %v, want the metadata once with the link's secret", asked)
	}
}

func TestAFileDownloadsFromTheSignedLinkTheAPIHandsOut(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("20261214AbCdEfGh", "HmFZ9GYR", photos())

	l, err := r.Client.Unlock(context.Background(), link+"#file=Qm3xP1", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "harbour-02.jpg" || l.Size != 4 || !strings.Contains(l.URL, "X-Amz-Signature=") {
		t.Errorf("Unlock = %+v", l)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "\xff\xd8\xff\xe0" {
		t.Errorf("the link fetched %q", body)
	}
}

func TestATransferOfOneFileDownloadsFromItsOwnLink(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("20261211OcZQ5hM2", "", tntest.Transfer{Files: []tntest.File{{ID: "Zx81Kp", Name: "minutes.pdf", Body: []byte("%PDF")}}})

	l, err := r.Client.Unlock(context.Background(), link, "")
	if err != nil || l.Name != "minutes.pdf" {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
	if _, err := r.Client.Unlock(context.Background(), srv.Add("20261214AbCdEfGh", "HmFZ9GYR", photos()), ""); err == nil {
		t.Error("a transfer of several files unlocked as one")
	}
}

func TestAPasswordFromTheLinkOpensALockedTransfer(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Password = "hunter2"
	link := srv.Add("20261214AbCdEfGh", "HmFZ9GYR", tr) + "#file=7aDZU8"

	var ref *hoster.Refusal
	if _, err := r.Client.Unlock(context.Background(), link, ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("without a password Unlock = %v, want a refusal asking for one", err)
	}
	if _, err := r.Client.Unlock(context.Background(), link, "wrong"); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("with a wrong password Unlock = %v, want a refusal", err)
	}
	if l, err := r.Client.Unlock(context.Background(), link, "hunter2"); err != nil || l.URL == "" {
		t.Errorf("with the password Unlock = %+v, %v", l, err)
	}
}

func TestEveryWayATransferIsGoneIsTold(t *testing.T) {
	srv, r := fake(t)
	deleted := photos()
	deleted.Status = "DELETED"
	link := srv.Add("20261211OcZQ5hM2", "", deleted)

	if _, err := r.List(context.Background(), link, ""); !hoster.IsGone(err) {
		t.Errorf("a deleted transfer gave %v, want gone", err)
	}
	if _, err := r.List(context.Background(), "https://www.transfernow.net/dl/20260101Unknown1", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown transfer gave %v, want gone", err)
	}
	live := srv.Add("20261214AbCdEfGh", "HmFZ9GYR", photos())
	if _, err := r.Client.Unlock(context.Background(), live+"#file=Gone00", ""); !hoster.IsGone(err) {
		t.Errorf("a file the transfer does not hold gave %v, want gone", err)
	}
}

func TestInspectReadsEachTransferOnce(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("20261214AbCdEfGh", "HmFZ9GYR", photos())

	got := r.Inspect(context.Background(), []string{
		link + "#file=Qm3xP1",
		link + "#file=7aDZU8",
		"https://www.transfernow.net/dl/20260101Unknown1#file=x",
		"https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "harbour-02.jpg", Size: 4},
		{Availability: core.AvailOnline, Name: "harbour-01.jpg", Size: 16},
		{Availability: core.AvailOffline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if n := len(srv.Asked()); n != 2 {
		t.Errorf("asked %d times, want once per transfer", n)
	}
}
