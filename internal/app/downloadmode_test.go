package app

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/rapidgator"
)

// The download mode: whether a hoster link goes out on an account or in free
// mode.

// A file on a plain web server is neither free nor premium.
func TestModeIsUnknownForAnOrdinaryFile(t *testing.T) {
	a := newOrderApp(t)
	task := &core.Task{ID: "x", URL: "https://example.com/holiday.zip"}

	a.mu.Lock()
	got := a.modeForLocked(task, "direct")
	a.mu.Unlock()

	if got != core.ModeUnknown {
		t.Errorf("mode for a plain file = %q, want %q; only a hoster link gets a label", got, core.ModeUnknown)
	}
}

// A debrid resolver is the account, so anything routed to one is premium.
func TestModeIsPremiumThroughADebridService(t *testing.T) {
	a := newOrderApp(t)
	task := &core.Task{ID: "x", URL: "https://rapidgator.net/file/abc"}

	a.mu.Lock()
	got := a.modeForLocked(task, "torbox")
	a.mu.Unlock()

	if got != core.ModePremium {
		t.Errorf("mode through torbox = %q, want %q", got, core.ModePremium)
	}
}

// The same URL goes out free on the hoster's free client and premium on the
// client that signs in with the login.
func TestModeTellsTheFreeClientFromTheLoginOnTheSameHost(t *testing.T) {
	a := newOrderApp(t)
	task := &core.Task{ID: "x", URL: "https://rapidgator.net/file/abc"}

	a.mu.Lock()
	free := a.modeForLocked(task, rapidgator.FreeResolverID)
	paid := a.modeForLocked(task, rapidgator.ResolverID)
	a.mu.Unlock()
	if free != core.ModeFree {
		t.Errorf("mode on the free client = %q, want %q", free, core.ModeFree)
	}
	if paid != core.ModePremium {
		t.Errorf("mode on the login = %q, want %q", paid, core.ModePremium)
	}
}
