package app

// Account health: an unread account's tier is "unknown", never "free";
// unlimited traffic never gets a made-up limit; and the read path behind every
// AccountState row never reaches the live per-service call, only the cache the
// ticker fills.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/bytesize"
	"github.com/junkerderprovinz/knightloader/internal/resolver/debrid"
)

// An unread account must not be shown as "free"; "not checked" and "confirmed
// free" would be indistinguishable.
func TestAccountTierDefaultsUnknownNotFree(t *testing.T) {
	a := newAccountsTestApp(t)
	// Seeded through the store, so rewireBackends sees no routed credential
	// and the health ticker has nothing to read.
	if err := a.Accounts.SetCredential("alldebrid", "", accounts.Credential{APIKey: "fake-key"}); err != nil {
		t.Fatal(err)
	}

	rows := a.AccountStates()
	if len(rows) != 1 {
		t.Fatalf("AccountStates() = %+v, want exactly one row", rows)
	}
	if got := rows[0].Tier; got != "unknown" {
		t.Fatalf("Tier = %q for an account the health ticker has not read yet, want %q (never %q)", got, "unknown", "free")
	}
	if got := rows[0].Traffic; got != (TrafficState{}) {
		t.Fatalf("Traffic = %+v for an unread account, want the zero value", got)
	}

	// TestAccount reads the same cache through fillHealth and must report the
	// same default.
	if got := a.TestAccount("alldebrid", "").Tier; got != "unknown" {
		t.Fatalf("TestAccount(...).Tier = %q, want %q", got, "unknown")
	}
}

// Unlimited is checked before anything divides Used by Limit, at every layer
// up to the plain-text column.
func TestUnlimitedTrafficNeverFabricatesALimit(t *testing.T) {
	// What AllDebrid and Real-Debrid return for a premium tier: neither API
	// exposes a byte cap, so there are no figures beside Unlimited.
	h := healthFromDebrid(debrid.AccountInfo{Tier: "premium", Traffic: debrid.TrafficInfo{Unlimited: true}})
	if !h.Traffic.Unlimited {
		t.Fatal("Unlimited did not survive the fold from debrid.AccountInfo into AccountHealth")
	}
	if h.Traffic.Limit != 0 || h.Traffic.Used != 0 {
		t.Fatalf("Traffic = %+v for an unlimited account, want Used and Limit at zero", h.Traffic)
	}

	// The plain-text column (fmtTrafficLeft) must read as unlimited, never
	// as "0 byte", which would look like no traffic left.
	if got := fmtTrafficLeft(h.Traffic); got != "∞" {
		t.Fatalf("fmtTrafficLeft(unlimited) = %q, want the unlimited symbol, not a byte figure or empty string", got)
	}

	// A finite reading shows its figure as web/src/lib/format.ts's fmtBytes
	// does, in steps of 1024.
	for _, c := range []struct {
		state TrafficState
		want  string
	}{
		{TrafficState{Used: 300, Limit: 1000}, "700 byte"},
		{TrafficState{Limit: 5*bytesize.MB + bytesize.MB/2}, "5.5 MB"},
		{TrafficState{Limit: 200 * bytesize.MB}, "200 MB"},
		{TrafficState{Limit: 200_000_000}, "191 MB"},
	} {
		if got := fmtTrafficLeft(c.state); got != c.want {
			t.Fatalf("fmtTrafficLeft(%+v) = %q, want %q", c.state, got, c.want)
		}
	}

	// A row never fetched must not read as "0 byte" either, which would look like
	// confirmed zero traffic.
	if got := fmtTrafficLeft(TrafficState{}); got != "" {
		t.Fatalf("fmtTrafficLeft(never fetched) = %q, want empty; Accounts.tsx renders that as a dash", got)
	}
}

// The live per-service call is replaced by one that blocks forever, and
// AccountStates, behind GET /api/accounts and the shell-bar strip, must still
// return at once.
func TestAccountHealthStripNeverBlocksOnLiveCall(t *testing.T) {
	prev := accountInfoFetcher
	block := make(chan struct{})
	t.Cleanup(func() {
		accountInfoFetcher = prev
		close(block) // lets anything that did reach the stub exit
	})
	reached := make(chan struct{}, 1)
	accountInfoFetcher = func(context.Context, string, accounts.Credential) (AccountHealth, bool, error) {
		select {
		case reached <- struct{}{}:
		default:
		}
		<-block
		return AccountHealth{}, false, nil
	}

	a := newAccountsTestApp(t)
	if err := a.Accounts.SetCredential("alldebrid", "", accounts.Credential{APIKey: "fake-key"}); err != nil {
		t.Fatal(err)
	}

	done := make(chan []AccountState, 1)
	go func() { done <- a.AccountStates() }()

	select {
	case rows := <-done:
		if len(rows) != 1 || rows[0].Tier != "unknown" {
			t.Fatalf("AccountStates() = %+v, want one row reading %q; no ticker sweep has run in this test", rows, "unknown")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AccountStates() did not return within 2s; the strip's read path must only read the cache")
	}

	// And the stub was never called.
	select {
	case <-reached:
		t.Fatal("the live fetcher was invoked on the read path; AccountStates must only read the cache")
	default:
	}
}

// checkedApp holds one account whose service answers the check and the reading
// with what the test sets.
func checkedApp(t *testing.T, service string) (a *App, check *error, read func(AccountHealth, bool, error)) {
	t.Helper()
	a = newAccountsTestApp(t)
	if err := a.Accounts.SetCredential(service, "", accounts.Credential{APIKey: "k"}); err != nil {
		t.Fatal(err)
	}
	var refused error
	var health AccountHealth
	var reads bool
	var failed error
	origProbe, origFetch := probeCredential, accountInfoFetcher
	probeCredential = func(context.Context, string, accounts.Credential) (bool, int, error) {
		if refused != nil {
			return false, 0, refused
		}
		return true, 7, nil
	}
	accountInfoFetcher = func(context.Context, string, accounts.Credential) (AccountHealth, bool, error) {
		return health, reads, failed
	}
	t.Cleanup(func() { probeCredential, accountInfoFetcher = origProbe, origFetch })
	return a, &refused, func(h AccountHealth, ok bool, err error) { health, reads, failed = h, ok, err }
}

func onlyRow(t *testing.T, a *App) AccountState {
	t.Helper()
	rows := a.AccountStates()
	if len(rows) != 1 {
		t.Fatalf("AccountStates() = %+v, want one row", rows)
	}
	return rows[0]
}

func TestAPassedCheckStaysOnTheAccountsPage(t *testing.T) {
	a, _, _ := checkedApp(t, "offcloud")

	a.TestAccount("offcloud", "")

	if row := onlyRow(t, a); !row.OK || row.Detail == "" || row.Hosts != 7 {
		t.Errorf("the next read of the page shows %+v, want the check that passed", row)
	}
}

func TestACheckByHandReadsThePlanAgain(t *testing.T) {
	a, _, read := checkedApp(t, "realdebrid")
	read(AccountHealth{Tier: "premium", Traffic: TrafficState{Unlimited: true}}, true, nil)

	if st := a.TestAccount("realdebrid", ""); st.Tier != "premium" || st.TrafficLeft != "∞" {
		t.Errorf("the check answered tier %q and traffic %q, want the fresh reading", st.Tier, st.TrafficLeft)
	}
	if row := onlyRow(t, a); row.Tier != "premium" || !row.OK {
		t.Errorf("the next read of the page shows %+v, want the fresh reading", row)
	}
}

func TestAFailedCheckStaysUntilTheServiceAnswersAgain(t *testing.T) {
	a, refused, read := checkedApp(t, "realdebrid")
	read(AccountHealth{Tier: "premium"}, true, nil)
	a.refreshAccountHealth()
	*refused = errors.New("realdebrid: 401 Unauthorized")

	if st := a.TestAccount("realdebrid", ""); st.OK || st.Detail != (*refused).Error() {
		t.Errorf("the check answered OK %t and %q, want the refusal", st.OK, st.Detail)
	}
	if row := onlyRow(t, a); row.OK || row.Detail != (*refused).Error() {
		t.Errorf("the next read of the page shows OK %t and %q, want the refusal", row.OK, row.Detail)
	}

	a.refreshAccountHealth()

	if row := onlyRow(t, a); !row.OK {
		t.Errorf("the row still shows %q after a reading that worked", row.Detail)
	}
}

func TestTheSweepChecksAServiceWithoutAReading(t *testing.T) {
	for _, service := range []string{"offcloud", "2captcha"} {
		a, _, _ := checkedApp(t, service)

		a.refreshAccountHealth()

		if row := onlyRow(t, a); !row.OK || row.Detail == "" {
			t.Errorf("%s: the row shows %+v after the sweep, want it checked", service, row)
		}
	}
}

func TestTheSweepReportsARefusedKeyButNotAnUnreachableService(t *testing.T) {
	a, _, read := checkedApp(t, "realdebrid")

	read(AccountHealth{}, true, errors.New("dial tcp: connection refused"))
	a.refreshAccountHealth()
	if row := onlyRow(t, a); row.Detail != "" {
		t.Errorf("an unreachable service left %q on the row", row.Detail)
	}

	read(AccountHealth{}, true, errors.New("realdebrid: 401 Unauthorized"))
	a.refreshAccountHealth()
	if row := onlyRow(t, a); row.OK || row.Detail == "" {
		t.Errorf("the row shows %+v, want the refused key", row)
	}
}

func TestANewCredentialForgetsTheOldCheck(t *testing.T) {
	a, _, read := checkedApp(t, "2captcha")
	read(AccountHealth{Tier: "premium"}, true, nil)
	a.TestAccount("2captcha", "")

	if err := a.SetAccountCredential("2captcha", "", accounts.Credential{APIKey: "other"}); err != nil {
		t.Fatal(err)
	}

	if row := onlyRow(t, a); row.Tier != tierUnknown || row.Detail != "" {
		t.Errorf("the row shows %+v, want nothing of the old key", row)
	}
}
