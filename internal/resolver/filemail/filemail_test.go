package filemail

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
	"github.com/junkerderprovinz/knightloader/internal/resolver/filemail/fmtest"
)

func fake(t *testing.T) (*fmtest.Server, Resolver) {
	srv := fmtest.New(t)
	return srv, Resolver{Client: NewClient(srv.URL, srv.Client())}
}

func photos() fmtest.Transfer {
	return fmtest.Transfer{
		Subject: "Hochzeit Fotos",
		Files: []fmtest.File{
			{ID: "8f1d2c3b-0001", Name: "IMG_0001.jpg", Body: []byte("jpeg-one")},
			{ID: "8f1d2c3b-0002", Name: "Ablauf.pdf", Body: []byte("%PDF-1.7")},
		},
	}
}

func TestEveryLinkFormIsClaimed(t *testing.T) {
	for _, raw := range []string{
		"https://www.filemail.com/d/qwertyuiopasdfg",
		"https://filemail.com/d/qwertyuiopasdfg",
		"https://app.filemail.com/d/qwertyuiopasdfg",
		"https://www.filemail.com/t/abcdefgh12",
		"https://www.filemail.com/d/qwertyuiopasdfg?skipreg=true#file=8f1d2c3b-0001",
	} {
		if !(Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = false", raw)
		}
	}
	for _, raw := range []string{
		"https://www.filemail.com/",
		"https://www.filemail.com/pricing",
		"https://www.filemail.com/d/",
		"https://www.filemail.com/r/qwertyuiopasdfg",
		"https://example.com/d/qwertyuiopasdfg",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestATransferOpensIntoOneRowPerFile(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("qwertyuiopasdfg", photos())

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: link + "#file=8f1d2c3b-0001", Name: "IMG_0001.jpg", Size: 8, Folder: "Hochzeit Fotos"},
		{URL: link + "#file=8f1d2c3b-0002", Name: "Ablauf.pdf", Size: 8, Folder: "Hochzeit Fotos"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestAFileDownloadsFromTheLinkTheFileListHandsOut(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("qwertyuiopasdfg", photos())

	l, err := r.Client.Unlock(context.Background(), link+"#file=8f1d2c3b-0002", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Ablauf.pdf" || l.Size != 8 || !strings.Contains(l.URL, "skipreg=true") || !strings.Contains(l.URL, "filekey=") {
		t.Errorf("Unlock = %+v", l)
	}
	resp, err := srv.Client().Get(l.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "%PDF-1.7" {
		t.Errorf("the link fetched %q", body)
	}
}

func TestATransferOfOneFileDownloadsFromItsOwnLink(t *testing.T) {
	srv, r := fake(t)
	one := photos()
	one.Files = one.Files[:1]
	link := srv.Add("onefileonly", one)

	if l, err := r.Client.Unlock(context.Background(), link, ""); err != nil || l.Name != "IMG_0001.jpg" {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
	if _, err := r.Client.Unlock(context.Background(), srv.Add("twofiles", photos()), ""); err == nil {
		t.Error("a transfer of two files unlocked as one")
	}
}

func TestAPasswordFromTheLinkOpensALockedTransfer(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Password = "hunter2"
	link := srv.Add("lockedtransfer", tr)

	var ref *hoster.Refusal
	if _, err := r.List(context.Background(), link, ""); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("without a password List = %v, want a refusal asking for one", err)
	}
	if _, err := r.List(context.Background(), link, "wrong"); !errors.As(err, &ref) || ref.Reason != core.ReasonAuth {
		t.Errorf("with a wrong password List = %v, want a refusal", err)
	}
	rows, err := r.List(context.Background(), link, "hunter2")
	if err != nil || len(rows) != 2 {
		t.Fatalf("List = %+v, %v", rows, err)
	}
	if l, err := r.Client.Unlock(context.Background(), rows[0].URL, "hunter2"); err != nil || l.URL == "" {
		t.Errorf("a file of the locked transfer gave %+v, %v", l, err)
	}
}

func TestEveryWayATransferIsGoneIsTold(t *testing.T) {
	srv, r := fake(t)
	old := photos()
	old.Expired = true
	expired := srv.Add("expiredtransfer", old)

	if _, err := r.List(context.Background(), expired, ""); !hoster.IsGone(err) {
		t.Errorf("an expired transfer gave %v, want gone", err)
	}
	if _, err := r.List(context.Background(), "https://www.filemail.com/d/neverexisted", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown transfer gave %v, want gone", err)
	}
	if _, err := r.Client.Unlock(context.Background(), srv.Add("twofiles", photos())+"#file=nosuchfile", ""); !hoster.IsGone(err) {
		t.Errorf("a file the transfer does not hold gave %v, want gone", err)
	}
}

func TestATransferClosedToDownloadsIsRefused(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Blocked = true
	link := srv.Add("blockedtransfer", tr)

	var ref *hoster.Refusal
	if _, err := r.Client.Unlock(context.Background(), link+"#file=8f1d2c3b-0001", ""); !errors.As(err, &ref) || ref.Reason != core.ReasonUnavailable {
		t.Errorf("Unlock = %v, want a refusal", err)
	}
}

func TestInspectReadsEachTransferOnce(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add("qwertyuiopasdfg", photos())

	got := r.Inspect(context.Background(), []string{
		link + "#file=8f1d2c3b-0002",
		link + "#file=8f1d2c3b-0001",
		"https://www.filemail.com/d/neverexisted#file=x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "Ablauf.pdf", Size: 8},
		{Availability: core.AvailOnline, Name: "IMG_0001.jpg", Size: 8},
		{Availability: core.AvailOffline},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	reads := 0
	for _, a := range srv.Asked() {
		if strings.HasPrefix(a, "GET /downloadpage/transfer?") {
			reads++
		}
	}
	if reads != 2 {
		t.Errorf("read %d transfers, want one per transfer", reads)
	}
}
