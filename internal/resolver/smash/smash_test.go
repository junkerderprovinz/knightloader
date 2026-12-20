package smash

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/smash/smashtest"
)

const harbour = "Qm3xP1a9Zk-ct"

func fake(t *testing.T) (*smashtest.Server, Resolver) {
	srv := smashtest.New(t)
	return srv, Resolver{Client: NewClient(Sites{Account: srv.URL, Link: srv.URL, Transfer: srv.Transfers}, srv.Client())}
}

func photos() smashtest.Transfer {
	return smashtest.Transfer{Title: "Harbour photos", Files: []smashtest.File{
		{ID: "f-1", Name: "harbour-01.jpg", Body: make([]byte, 16)},
		{ID: "f-2", Name: "harbour-02.jpg", Body: []byte("\xff\xd8\xff\xe0")},
		{ID: "f-3", Name: "harbour-03.jpg", Body: make([]byte, 32)},
	}}
}

func reason(err error) core.Reason {
	var ref *hoster.Refusal
	if errors.As(err, &ref) {
		return ref.Reason
	}
	return core.ReasonUnknown
}

func TestEveryLinkFormIsClaimedAndWrittenTheSameWay(t *testing.T) {
	for raw, want := range map[string]string{
		"https://fromsmash.com/Qm3xP1a9Zk-ct":                          "https://fromsmash.com/Qm3xP1a9Zk-ct",
		"https://www.fromsmash.com/Qm3xP1a9Zk-ct/":                     "https://fromsmash.com/Qm3xP1a9Zk-ct",
		"https://en.fromsmash.com/Qm3xP1a9Zk-ct":                       "https://fromsmash.com/Qm3xP1a9Zk-ct",
		"https://fromsmash.com/summer_2026":                            "https://fromsmash.com/summer_2026",
		"https://acme.fromsmash.com/summer-shoot":                      "https://acme.fromsmash.com/summer-shoot",
		"https://fromsmash.com/Qm3xP1a9Zk-ct#file=f-2":                 "https://fromsmash.com/Qm3xP1a9Zk-ct#file=f-2",
		"https://fromsmash.com/Qm3xP1a9Zk-ct?e=YUBiLmNv&utm_source=ml": "https://fromsmash.com/Qm3xP1a9Zk-ct?e=YUBiLmNv",
	} {
		l, ok := parse(raw)
		if !ok || l.String() != want {
			t.Errorf("parse(%q) = %q, %v; want %q", raw, l, ok, want)
		}
	}
	for _, raw := range []string{
		"https://fromsmash.com/",
		"https://fromsmash.com/pricing",
		"https://fromsmash.com/fr",
		"https://fromsmash.com/help/articles/13161394-what-does-transfer-expired-mean",
		"https://api.fromsmash.com/docs",
		"https://example.com/Qm3xP1a9Zk-ct",
		"https://en/Qm3xP1a9Zk-ct",
	} {
		if (Resolver{}).Match(raw) {
			t.Errorf("Match(%q) = true", raw)
		}
	}
}

func TestATransferOpensIntoOneRowPerFile(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())

	got, err := r.List(context.Background(), link, "")
	want := []resolver.Listing{
		{URL: link + "#file=f-1", Name: "harbour-01.jpg", Size: 16, Folder: "Harbour photos"},
		{URL: link + "#file=f-2", Name: "harbour-02.jpg", Size: 4, Folder: "Harbour photos"},
		{URL: link + "#file=f-3", Name: "harbour-03.jpg", Size: 32, Folder: "Harbour photos"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestALinkOfTheSendersOwnChoiceLeadsToItsTransfer(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Link, tr.Title = "acme.fromsmash.com/summer-shoot", ""
	link := srv.Add(harbour, tr)

	got, err := r.List(context.Background(), link, "")
	if err != nil || len(got) != 3 || got[0].URL != link+"#file=f-1" || got[0].Folder != "summer-shoot" {
		t.Errorf("List = %+v, %v; want the three files under the link's name", got, err)
	}
}

func TestAFileDownloadsFromTheSignedLinkTheAPIHandsOut(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())

	l, err := r.Client.Unlock(context.Background(), link+"#file=f-2", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "harbour-02.jpg" || l.Size != 4 || !strings.Contains(l.URL, "Signature=") {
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
	link := srv.Add("Zx81Kp4mQa-ct", smashtest.Transfer{Files: []smashtest.File{{ID: "f-1", Name: "minutes.pdf", Body: []byte("%PDF")}}})

	l, err := r.Client.Unlock(context.Background(), link, "")
	if err != nil || l.Name != "minutes.pdf" {
		t.Errorf("Unlock = %+v, %v", l, err)
	}
	if _, err := r.Client.Unlock(context.Background(), srv.Add(harbour, photos()), ""); err == nil || hoster.IsGone(err) {
		t.Errorf("a transfer of several files unlocked as one, or went as gone: %v", err)
	}
}

func TestAPasswordOpensALockedTransfer(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Password = "hunter 2+ü%"
	link := srv.Add(harbour, tr)
	ctx := context.Background()

	_, missing := r.List(ctx, link, "")
	_, wrong := r.List(ctx, link, "hunter3")
	if reason(missing) != core.ReasonAuth || reason(wrong) != core.ReasonAuth || missing.Error() == wrong.Error() {
		t.Errorf("without a password List = %v and with a wrong one %v, want two refusals that differ", missing, wrong)
	}
	if rows, err := r.List(ctx, link, tr.Password); err != nil || len(rows) != 3 {
		t.Errorf("with the password List = %+v, %v", rows, err)
	}
	if l, err := r.Client.Unlock(ctx, link+"#file=f-1", tr.Password); err != nil || l.URL == "" {
		t.Errorf("with the password Unlock = %+v, %v", l, err)
	}
}

func TestATransferThatAsksForAnEmailOpensWithTheOneInItsLink(t *testing.T) {
	srv, r := fake(t)
	tr := photos()
	tr.Email = true
	link := srv.Add(harbour, tr)
	ctx := context.Background()

	if _, err := r.List(ctx, link, ""); reason(err) != core.ReasonAuth || !strings.Contains(err.Error(), "email") {
		t.Errorf("without an email address List = %v, want a refusal that names it", err)
	}
	rows, err := r.List(ctx, link+"?e=YUBiLmNv", "")
	if err != nil || len(rows) != 3 {
		t.Fatalf("with an email address List = %+v, %v", rows, err)
	}
	if l, err := r.Client.Unlock(ctx, rows[1].URL, ""); err != nil || l.Name != "harbour-02.jpg" {
		t.Errorf("Unlock(%q) = %+v, %v", rows[1].URL, l, err)
	}
}

func TestEveryWayATransferIsGoneIsTold(t *testing.T) {
	srv, r := fake(t)
	ctx := context.Background()
	for _, status := range []string{"Expired", "Deleted", "Deleting"} {
		tr := photos()
		tr.Status = status
		if _, err := r.List(ctx, srv.Add(harbour, tr), ""); !hoster.IsGone(err) {
			t.Errorf("a transfer that is %s gave %v, want gone", status, err)
		}
	}
	if _, err := r.List(ctx, "https://fromsmash.com/Unknown123-ct", ""); !hoster.IsGone(err) {
		t.Errorf("an unknown transfer gave %v, want gone", err)
	}
	if _, err := r.Client.Unlock(ctx, srv.Add(harbour, photos())+"#file=f-9", ""); !hoster.IsGone(err) {
		t.Errorf("a file the transfer does not hold gave %v, want gone", err)
	}
}

func TestATransferSmashHoldsBackIsNotToldAsGone(t *testing.T) {
	srv, r := fake(t)
	suspended, spent := photos(), photos()
	suspended.Status = "Suspended"
	spent.Refuse = "OwnerUsageExceededError"

	if _, err := r.List(context.Background(), srv.Add(harbour, suspended), ""); reason(err) != core.ReasonUnavailable {
		t.Errorf("a suspended transfer gave %v", err)
	}
	if _, err := r.List(context.Background(), srv.Add(harbour, spent), ""); reason(err) != core.ReasonUnavailable {
		t.Errorf("a transfer past its sender's traffic gave %v", err)
	}
}

func TestInspectReadsEachTransferOnce(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())
	locked := photos()
	locked.Password = "hunter2"

	got := r.Inspect(context.Background(), []string{
		link + "#file=f-3",
		link + "#file=f-1",
		"https://fromsmash.com/Unknown123-ct#file=f-1",
		srv.Add("Lk0cK3dUp1-ct", locked) + "#file=f-1",
		"https://example.com/x",
	})
	want := []resolver.LinkInfo{
		{Availability: core.AvailOnline, Name: "harbour-03.jpg", Size: 32},
		{Availability: core.AvailOnline, Name: "harbour-01.jpg", Size: 16},
		{Availability: core.AvailOffline},
		{Availability: core.AvailOnline},
		{},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Inspect = %+v, want %+v", got, want)
	}
	if n := srv.Asked("GET /target/fromsmash.com%2F" + harbour); n != 1 {
		t.Errorf("looked the transfer up %d times, want once", n)
	}
}

func TestOneVisitorAccountServesEveryRequest(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := r.List(context.Background(), link, ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := srv.Asked("POST /account"); n != 1 {
		t.Errorf("made %d accounts, want one", n)
	}
}

func TestAnExpiredOrRefusedTokenIsRenewedOnTheSameAccount(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())
	ctx := context.Background()

	srv.SetLife(-time.Minute)
	if _, err := r.Client.token(ctx, ""); err != nil {
		t.Fatal(err)
	}
	srv.SetLife(time.Hour)
	if _, err := r.List(ctx, link, ""); err != nil || srv.Asked("PUT /token") != 1 {
		t.Errorf("past its token's expiry List gave %v after %d renewals, want one", err, srv.Asked("PUT /token"))
	}
	srv.Revoke()
	if _, err := r.List(ctx, link, ""); err != nil || srv.Asked("PUT /token") != 2 {
		t.Errorf("after a refused token List gave %v after %d renewals, want two", err, srv.Asked("PUT /token"))
	}
	if n := srv.Asked("POST /account"); n != 1 {
		t.Errorf("made %d accounts, want one", n)
	}
}

func TestAnAccountSmashDroppedIsReplaced(t *testing.T) {
	srv, r := fake(t)
	link := srv.Add(harbour, photos())
	ctx := context.Background()

	if _, err := r.List(ctx, link, ""); err != nil {
		t.Fatal(err)
	}
	srv.Forget()
	if _, err := r.List(ctx, link, ""); err != nil {
		t.Errorf("List = %v, want a new account to carry on", err)
	}
	if n := srv.Asked("POST /account"); n != 2 {
		t.Errorf("made %d accounts, want a second one", n)
	}
}
