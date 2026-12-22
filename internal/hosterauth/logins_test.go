package hosterauth

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

func newTestLogins(t *testing.T) (*Logins, *Store) {
	t.Helper()
	acc, err := accounts.Open(t.TempDir())
	if err != nil {
		t.Fatalf("accounts.Open: %v", err)
	}
	store := NewStore(acc)
	return NewLogins(store), store
}

// ownDdownload stands in for KnightLoader's own ddownload client, which keeps
// what its check found for a username until the stored login changes.
type ownDdownload struct {
	store *Store
	found map[string]OwnState
}

func newOwnDdownload(store *Store) *ownDdownload {
	return &ownDdownload{store: store, found: map[string]OwnState{}}
}

func (d *ownDdownload) own(host string) (OwnState, bool) {
	if hostalias.Canonical(host) != "ddownload.com" {
		return OwnState{}, false
	}
	cred, _ := d.store.Get(host)
	if st, ok := d.found[cred.Username]; ok {
		return st, true
	}
	return OwnState{Waiting: true}, true
}

// LoginState is what every API response and every log line built from the
// logins can see, and it has no field a password could occupy.
func TestLoginStateNeverCarriesTheCredential(t *testing.T) {
	const secret = "hunter2-do-not-leak-me"
	r, store := newTestLogins(t)
	r.Own = newOwnDdownload(store).own
	if err := store.Set("ddl.to", accounts.Credential{Username: "u", Password: secret}); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(r.States())
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(b), secret) {
		t.Fatalf("marshalled login states contain the secret: %s", b)
	}
}

func TestALoginSavedUnderAnotherDomainOfTheHosterReplacesTheStoredOne(t *testing.T) {
	r, store := newTestLogins(t)
	if err := r.SetLogin("rapidgator.net", "a", "pa"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetLogin("rg.to", "b", "pb"); err != nil {
		t.Fatal(err)
	}
	if hosts := store.Hosts(); !slices.Equal(hosts, []string{"rapidgator.net"}) {
		t.Fatalf("stored hosts %v, want the one login under rapidgator.net", hosts)
	}
	if cred, _ := store.Get("rapidgator.net"); cred.Username != "b" {
		t.Errorf("stored login %q, want the one saved last", cred.Username)
	}
}

// A login kept from an earlier version for a hoster KnightLoader has no
// client for stays visible, so it can be removed, but reads as unused.
func TestALoginForAHosterWithoutAClientReadsAsUnused(t *testing.T) {
	r, store := newTestLogins(t)
	r.Own = newOwnDdownload(store).own
	if err := store.Set("uploaded.net", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	got := r.States()
	if len(got) != 1 || got[0].Status != StatusOff || got[0].Code != codeNoClient || got[0].Username != "u" {
		t.Fatalf("the login reads %+v, want it off with code %q", got, codeNoClient)
	}
	if r.TrafficSpent("uploaded.net") {
		t.Error("a login nothing uses reads as spent")
	}
}

func TestALoginKnightLoaderUsesItselfShowsWhatItsOwnCheckFound(t *testing.T) {
	r, store := newTestLogins(t)
	client := newOwnDdownload(store)
	r.Own = client.own
	if err := store.Set("ddl.to", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}

	if got := r.States(); len(got) != 1 || got[0].Status != StatusQueued || got[0].Code != codeWaiting {
		t.Fatalf("before a check = %+v, want queued for the next check", got)
	}
	client.found["u"] = OwnState{Checked: true, Premium: true, TrafficMax: 200e9}
	got := r.States()
	if len(got) != 1 || got[0].Status != StatusActive || got[0].Host != "ddl.to" || got[0].Username != "u" || !got[0].Enabled {
		t.Fatalf("after the check = %+v, want the active row under ddl.to", got)
	}
	if !r.TrafficSpent("ddownload.com") {
		t.Error("a quota with nothing left does not read as spent")
	}

	r.Enabled = func(string) bool { return false }
	if got := r.States(); got[0].Status != StatusOff || got[0].Code != codeOwnOff {
		t.Errorf("switched off = %+v, want off with code %q", got[0], codeOwnOff)
	}

	if err := r.RemoveLogin("ddl.to"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("ddl.to", accounts.Credential{Username: "v", Password: "q"}); err != nil {
		t.Fatal(err)
	}
	r.Enabled = nil
	if got := r.States(); got[0].Status != StatusQueued {
		t.Errorf("a login saved again after a removal reads %+v, want it waiting for its check", got[0])
	}
}

func TestALoginWaitingForATwoFactorCodeAsksForIt(t *testing.T) {
	r, store := newTestLogins(t)
	client := newOwnDdownload(store)
	r.Own = client.own
	if err := store.Set("ddl.to", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ ask, code string }{
		{"needed", codeOwnCodeNeeded},
		{"wrong", codeOwnCodeWrong},
		{"ended", codeOwnCodeEnded},
	}
	for _, c := range cases {
		client.found["u"] = OwnState{Checked: true, Refused: true, Detail: "the hoster wants a code", Code: c.ask}
		got := r.States()[0]
		if got.Status != StatusRejected || got.Code != c.code || !got.AskCode {
			t.Errorf("a login waiting for a code (%s) reads %+v, want it rejected with code %q and asking for one", c.ask, got, c.code)
		}
	}

	client.found["u"] = OwnState{Checked: true, Refused: true, Detail: "wrong password"}
	if got := r.States()[0]; got.AskCode {
		t.Errorf("a wrong password asks for a code: %+v", got)
	}
}

func TestALoginThatSignsInOnTheSitesOwnPageSaysSoAndOffersIt(t *testing.T) {
	r, store := newTestLogins(t)
	client := newOwnDdownload(store)
	r.Own = client.own
	if err := store.Set("ddl.to", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}

	client.found["u"] = OwnState{Checked: true, Refused: true, SignInHere: true, SignInSite: "ddownload", Detail: "the site wants a code"}
	got := r.States()[0]
	if got.Status != StatusRejected || got.Code != codeOwnSignInHere || !got.SignInHere || got.SignInSite != "ddownload" {
		t.Errorf("a login waiting for a sign-in on the site's page reads %+v", got)
	}

	client.found["u"] = OwnState{Checked: true, Premium: true, SignInSite: "ddownload"}
	if got := r.States()[0]; got.Status != StatusActive || got.SignInHere || got.SignInSite != "ddownload" {
		t.Errorf("a working login reads %+v, want it active and still offering the site's own sign-in", got)
	}
}

func TestAnOwnPremiumLoginWithNoTrafficLeftReadsAsSpentWithoutATotal(t *testing.T) {
	r, store := newTestLogins(t)
	client := newOwnDdownload(store)
	r.Own = client.own
	if err := store.Set("ddl.to", accounts.Credential{Username: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}

	client.found["u"] = OwnState{Checked: true, Premium: true, TrafficKnown: true}
	if !r.TrafficSpent("ddownload.com") {
		t.Error("a premium login whose page says no traffic is left does not read as spent")
	}
	client.found["u"] = OwnState{Checked: true, Premium: true}
	if r.TrafficSpent("ddownload.com") {
		t.Error("a premium login that states no traffic at all reads as spent")
	}
	client.found["u"] = OwnState{Checked: true, TrafficKnown: true}
	if r.TrafficSpent("ddownload.com") {
		t.Error("a free login reads as spent")
	}
}
