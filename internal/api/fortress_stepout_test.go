package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	"github.com/junkerderprovinz/parleyport/kit/group"
	"github.com/junkerderprovinz/parleyport/kit/member"
	"github.com/junkerderprovinz/parleyport/kit/signin"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

type standing struct {
	Joined     bool                 `json:"joined"`
	SteppedOut bool                 `json:"steppedOut"`
	Phrase     bool                 `json:"phrase"`
	Members    []fortressMemberView `json:"members"`
}

func standingAt(t *testing.T, base string) standing {
	t.Helper()
	var v standing
	if code := getJSON(t, base+"/api/fortress", &v); code != http.StatusOK {
		t.Fatalf("GET /api/fortress answered %d", code)
	}
	return v
}

// sendFortress asks the fortress route path at base with method and wants it
// done.
func sendFortress(t *testing.T, method, base, path string) standing {
	t.Helper()
	code, raw := postJSON(t, method, base+path, nil)
	if code != http.StatusOK {
		t.Fatalf("%s %s answered %d: %s", method, path, code, raw)
	}
	var v standing
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func listsIn(t *testing.T, base, id string) bool {
	return slices.ContainsFunc(standingAt(t, base).Members, func(m fortressMemberView) bool { return m.ID == id })
}

// pairedIn pairs a, kept at dir, and b on one phrase, each approving the
// other, which puts both in the fortress of that phrase.
func pairedIn(t *testing.T) (dir string, srvA *httptest.Server, a *app.App, srvB *httptest.Server, b *app.App) {
	t.Helper()
	dir = t.TempDir()
	srvA, a = serverAt(t, dir)
	srvB, b = testServer(t)
	t.Cleanup(srvB.Close)
	relayURL := ownRelay(t, a, srvA.URL)
	if code, cfg := putRelayConfig(t, srvB.URL, `{"relayUrl":"`+relayURL+`","mode":"own"}`); code != http.StatusOK {
		t.Fatalf("PUT /api/relay/config = %d %+v", code, cfg)
	}
	_, words := newWords(t)
	for _, base := range []string{srvA.URL, srvB.URL} {
		if code, raw := postJSON(t, http.MethodPost, base+"/api/connect/join", map[string]string{"phrase": words}); code != http.StatusOK {
			t.Fatalf("pairing answered %d: %s", code, raw)
		}
	}
	approveInstance(t, a, b)
	approveInstance(t, b, a)
	waitFor(t, "b to list a in the fortress", func() bool { return listsIn(t, srvB.URL, memberKey(a).ID()) })
	return dir, srvA, a, srvB, b
}

func TestAnInstancePairedBeforeIsInTheFortressOfItsPhraseWithItsApprovals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	srv, a := serverAt(t, dir)
	relayURL := ownRelay(t, a, srv.URL)
	secret := phraseGroup(t, a)
	// The group as a release before the fortress kept it.
	g, err := openPhraseGroup(a, nil)
	if err != nil || g == nil {
		t.Fatalf("opening the group on the phrase: %v", err)
	}
	var paired []group.Member
	for label, kind := range map[string]member.Kind{"phone": member.KindMobile, "office": member.KindInstance} {
		key := keyOf(label).Public().(ed25519.PublicKey)
		paired = append(paired, group.Member{ID: member.ID(kind, key), Kind: kind, Key: key, State: group.StateApproved})
	}
	if err := g.Import(group.Roster{Members: paired}); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}

	srv, a = serverAt(t, dir)
	if fortressOf(a) == nil {
		t.Fatal("the instance paired on its phrase opened no fortress")
	}
	if v := standingAt(t, srv.URL); !v.Joined || v.Phrase || v.SteppedOut {
		t.Errorf("the fortress reads %+v, want in it on the pairing's phrase", v)
	}
	for _, d := range []struct {
		label string
		kind  member.Kind
	}{{"phone", member.KindMobile}, {"office", member.KindInstance}} {
		if m, _ := memberOfGroup(a, idAs(d.label, d.kind)); m.State != group.StateApproved {
			t.Errorf("the %s paired before is %q in the fortress, want approved", d.label, m.State)
		}
	}
	_, loop := arrowLoopOpen(t, relayURL, secret)
	own := memberKey(a).ID()
	waitFor(t, "an ArrowLoop on the same phrase to list KnightLoader", func() bool {
		return slices.ContainsFunc(loop.Members(), func(m fortress.Member) bool { return m.ID == own && m.App.ID == appID })
	})
}

func TestAnInstanceThatStepsOutStaysOutAcrossARestartAndKeepsItsPairing(t *testing.T) {
	t.Parallel()
	dir, srvA, a, srvB, b := pairedIn(t)
	own := memberKey(a).ID()

	if v := sendFortress(t, http.MethodPost, srvA.URL, "/api/fortress/step-out"); v.Joined || !v.SteppedOut {
		t.Fatalf("after stepping out the fortress reads %+v", v)
	}
	waitFor(t, "b to stop listing a in the fortress", func() bool { return !listsIn(t, srvB.URL, own) })

	srvA.Close()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	srvA, a = serverAt(t, dir)
	if v := standingAt(t, srvA.URL); v.Joined || !v.SteppedOut {
		t.Errorf("after a restart the fortress reads %+v, want stepped out", v)
	}
	if fortressOf(a) != nil {
		t.Error("the instance opened the fortress again on its restart")
	}
	waitFor(t, "b to reach a through the pairing", func() bool {
		g := b.Federation.View()
		if g == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		code, _, err := g.Call(ctx, own, http.MethodGet, "/api/tasks", nil)
		return err == nil && code == http.StatusOK
	})
	if listsIn(t, srvB.URL, own) {
		t.Error("b lists a in the fortress again after its restart")
	}
}

func TestAnInstanceThatRejoinsIsInTheFortressAgain(t *testing.T) {
	t.Parallel()
	_, srvA, a, srvB, _ := pairedIn(t)
	own := memberKey(a).ID()
	sendFortress(t, http.MethodPost, srvA.URL, "/api/fortress/step-out")
	waitFor(t, "b to stop listing a in the fortress", func() bool { return !listsIn(t, srvB.URL, own) })
	// Calls carry the second they leave in, and b takes one from the second of
	// stepping out for a call from before it.
	time.Sleep(time.Second)

	if v := sendFortress(t, http.MethodPost, srvA.URL, "/api/fortress/rejoin"); !v.Joined || v.SteppedOut {
		t.Fatalf("after rejoining the fortress reads %+v", v)
	}
	if fortressOf(a) == nil {
		t.Error("rejoining opened no fortress")
	}
	waitFor(t, "b to list a in the fortress again", func() bool { return listsIn(t, srvB.URL, own) })
}

func TestLeavingWhileSteppedOutTellsThePairedInstances(t *testing.T) {
	t.Parallel()
	_, srvA, a, _, b := pairedIn(t)
	own := memberKey(a).ID()
	sendFortress(t, http.MethodPost, srvA.URL, "/api/fortress/step-out")

	if v := sendFortress(t, http.MethodDelete, srvA.URL, "/api/fortress"); v.Joined || v.SteppedOut {
		t.Errorf("after leaving the fortress reads %+v", v)
	}
	if groupSecret(a) != nil || fortressOf(a) != nil {
		t.Error("the phrase that held the fortress outlived the leave")
	}
	waitFor(t, "b to drop a from the pairing", func() bool { _, listed := memberOfGroup(b, own); return !listed })
}

func TestSteppingOutOrRejoiningNeedsAPhrase(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	defer srv.Close()
	for _, path := range []string{"/api/fortress/step-out", "/api/fortress/rejoin"} {
		code, raw := postJSON(t, http.MethodPost, srv.URL+path, nil)
		var refused struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(raw, &refused)
		if code != http.StatusNotFound || refused.Code != "fortress.noFortress" {
			t.Errorf("%s without a phrase answered %d %s", path, code, raw)
		}
	}
}

func TestAGroupThatMovedToANewPhraseIsInTheFortressOfItOnceEveryoneFollowed(t *testing.T) {
	t.Parallel()
	_, a, _, b, _, _ := joinedTwo(t)
	waitFor(t, "a to reach b", func() bool { m, _ := memberOfGroup(a, memberKey(b).ID()); return m.Online() })

	if err := signInEnded(a)(context.Background(), "newcomer", signin.EndBlocked); err != nil {
		t.Fatal(err)
	}
	secret := groupSecret(a)
	for _, n := range []*app.App{a, b} {
		waitFor(t, "the fortress on the new phrase", func() bool {
			g := fortressOf(n)
			return g != nil && bytes.Equal(g.secret, secret)
		})
	}
}

func TestAnInstanceThatSteppedOutStaysOutWhenItsGroupMovesIntoAnotherFortress(t *testing.T) {
	t.Parallel()
	_, srvA, a, _, _ := pairedIn(t)
	sendFortress(t, http.MethodPost, srvA.URL, "/api/fortress/step-out")

	other, _ := newWords(t)
	if err := (moveKeeper{a}).Keep(other); err != nil {
		t.Fatal(err)
	}
	if err := regroup(a, nil); err != nil {
		t.Fatal(err)
	}
	if v := standingAt(t, srvA.URL); v.Joined || !v.SteppedOut {
		t.Errorf("after its group moved the fortress reads %+v, want stepped out", v)
	}
	if !bytes.Equal(fortressSecret(a), other) {
		t.Error("the instance did not keep the phrase of the fortress its group moved into")
	}
}
