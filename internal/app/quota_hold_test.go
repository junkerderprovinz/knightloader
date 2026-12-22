package app

// A daily allowance is a wait, not a failure. These tests hold the wait to
// outliving the process that noticed it while keeping it to its own host: a
// queue the start policy stopped stays stopped until the user starts it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/resolver/keep2share"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

// writeQuotaHolds leaves holds on disk as a process that stopped during a
// daily wait does.
func writeQuotaHolds(t *testing.T, dataDir string, recs ...quotaHoldRecord) {
	t.Helper()
	data, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, quotaHoldsFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// bootWithAKeep2ShareHold boots a data directory holding one queued
// Rapidgator link and a Keep2Share hold until until.
func bootWithAKeep2ShareHold(t *testing.T, mutate func(s *settings.Settings), url string, until time.Time) *App {
	t.Helper()
	f := newBootFixture(t, mutate, core.Task{
		ID: "rg", URL: url, Name: "x.mp4", Status: core.StatusQueued, Enabled: true,
	})
	writeQuotaHolds(t, f.dataDir, quotaHoldRecord{Site: "keep2share.cc", Resolver: "keep2share", Until: until})
	return f.boot(t)
}

func TestAQuotaHoldOutlivesTheProcess(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a.holdOwnQuota("keep2share", "k2s.cc", until)

	data, err := os.ReadFile(filepath.Join(dir, quotaHoldsFile))
	if err != nil {
		t.Fatalf("the hold was not written: %v", err)
	}
	var recs []quotaHoldRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		t.Fatalf("the hold does not read: %v", err)
	}
	if len(recs) != 1 || recs[0].Site != "keep2share.cc" || !recs[0].Until.Equal(until) || recs[0].Resolver != "keep2share" {
		t.Fatalf("the written hold = %+v", recs)
	}
	a.Close()

	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	b.mu.Lock()
	held, ok := b.quotaHold["keep2share.cc"]
	b.mu.Unlock()
	if !ok || !held.until.Equal(until) || held.resolver != "keep2share" {
		t.Fatalf("the restored hold = %+v, present %v", held, ok)
	}

	b.releaseOwnQuota("keep2share.cc", until)

	b.mu.Lock()
	_, stillHeld := b.quotaHold["keep2share.cc"]
	b.mu.Unlock()
	if stillHeld {
		t.Error("the hold stays after its reset")
	}
	data, err = os.ReadFile(filepath.Join(dir, quotaHoldsFile))
	if err != nil {
		t.Fatalf("the holds file went missing: %v", err)
	}
	if string(data) != "[]" {
		t.Errorf("the holds file still lists a wait: %s", data)
	}
}

// "Never resume" is the user's word on the whole queue. A hold on disk keeps
// one host waiting and has no say over the others.
func TestARestoredQuotaHoldKeepsTheStartPolicyHalt(t *testing.T) {
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a := bootWithAKeep2ShareHold(t, nil, "https://rapidgator.net/file/abc/x.mp4", until)

	a.mu.Lock()
	halted, manual := a.halted, a.manualHalt
	_, held := a.quotaHold["keep2share.cc"]
	a.mu.Unlock()
	if !held {
		t.Fatal("the daily hold was not restored")
	}
	if !halted || !manual {
		t.Errorf("the queue came up live under \"never\" (halted %v, manual %v)", halted, manual)
	}
}

// The allowance coming back releases the host, not the queue: a halt the start
// policy set waits for the user, as a pause does.
func TestTheQuotaComingBackLeavesTheStartPolicyHalt(t *testing.T) {
	for _, tc := range []struct {
		name string
		back func(a *App, until time.Time)
	}{
		{"at the reset", func(a *App, until time.Time) { a.releaseOwnQuota("keep2share.cc", until) }},
		{"on a reading with traffic", func(a *App, _ time.Time) { a.holdOwnQuota("keep2share", "k2s.cc", time.Time{}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
			a := bootWithAKeep2ShareHold(t, nil, "https://rapidgator.net/file/abc/x.mp4", until)

			tc.back(a, until)

			a.mu.Lock()
			halted, manual := a.halted, a.manualHalt
			_, held := a.quotaHold["keep2share.cc"]
			a.mu.Unlock()
			if held {
				t.Error("the host is still held after its allowance came back")
			}
			if !halted || !manual {
				t.Errorf("the allowance started a queue \"never\" stopped (halted %v, manual %v)", halted, manual)
			}
		})
	}
}

// A queue the policy brings up live keeps running past a restored hold.
func TestARestoredQuotaHoldLeavesALiveQueueRunning(t *testing.T) {
	if raceEnabled {
		t.Skip("gopeed v1.9.3 races on a task's status when a real transfer starts")
	}
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a := bootWithAKeep2ShareHold(t, func(s *settings.Settings) { s.ResumeOnStart = settings.ResumeAll },
		silentServer(t)+"/x.mp4", until)

	a.mu.Lock()
	halted := a.halted
	_, held := a.quotaHold["keep2share.cc"]
	a.mu.Unlock()
	if !held {
		t.Fatal("the daily hold was not restored")
	}
	if halted {
		t.Error("a hold for one host stopped the queue \"all\" brings up live")
	}
	if got := taskOf(t, a, "rg"); !requeued(a, got) {
		t.Errorf("the other host's link = %q, want it queued or started", got.Status)
	}
}

// The held host's own clients wait. Other hosts, and a debrid service on the
// held host's link, are left alone.
func TestARestoredQuotaHoldKeepsOnlyItsHostOutOfRouting(t *testing.T) {
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	a := bootWithAKeep2ShareHold(t, nil, "https://rapidgator.net/file/abc/x.mp4", until)
	k2s := "https://k2s.cc/file/abc/x.mp4"
	rg := "https://rapidgator.net/file/abc/x.mp4"

	for _, tc := range []struct {
		resolver, url string
		blocked       bool
	}{
		{"keep2share", k2s, true},
		{"keep2share-free", k2s, true},
		{"torbox", k2s, false},
		{"rapidgator", rg, false},
	} {
		a.mu.Lock()
		got := a.quotaBlocksLocked(tc.resolver, tc.url)
		a.mu.Unlock()
		if got != tc.blocked {
			t.Errorf("%s on %s blocked = %v, want %v", tc.resolver, tc.url, got, tc.blocked)
		}
	}
}

// An account check at boot that finds traffic is not a quota release. Without
// a hold there is nothing to put back.
func TestTheFirstReadingWithTrafficLeavesAHaltInPlace(t *testing.T) {
	a := newQueueApp(t)
	a.mu.Lock()
	a.tasks["t1"] = &core.Task{ID: "t1", URL: "https://k2s.cc/file/abc/x.mp4", Status: core.StatusDone}
	a.halted, a.manualHalt = true, true
	a.mu.Unlock()

	a.holdOwnQuota("keep2share", "k2s.cc", time.Time{})

	a.mu.Lock()
	halted, manual := a.halted, a.manualHalt
	a.mu.Unlock()
	if !halted || !manual {
		t.Errorf("a reading with traffic and no hold lifted the halt (halted %v, manual %v)", halted, manual)
	}
}

func TestAQuotaHoldReleaseLeavesAHaltSetByHand(t *testing.T) {
	a := newQueueApp(t)
	until := time.Now().Add(time.Hour)
	a.SetHalted(true)
	a.mu.Lock()
	a.quotaHold["keep2share.cc"] = ownQuota{until: until, resolver: "keep2share"}
	a.mu.Unlock()

	a.releaseOwnQuota("keep2share.cc", until)

	a.mu.Lock()
	halted, manual := a.halted, a.manualHalt
	a.mu.Unlock()
	if !halted || !manual {
		t.Errorf("a stop set by hand was lifted at a reset (halted %v, manual %v)", halted, manual)
	}
}

// A reset that falls after Close finds the app gone and writes nothing.
func TestAClosedAppLeavesTheQuotaHoldsFileAlone(t *testing.T) {
	for _, tc := range []struct {
		name string
		boot func(t *testing.T, until time.Time) (*App, string)
	}{
		{"a hold armed while running", func(t *testing.T, until time.Time) (*App, string) {
			dir := t.TempDir()
			a, err := newApp(dir)
			if err != nil {
				t.Fatal(err)
			}
			a.holdOwnQuota("keep2share", "k2s.cc", until)
			return a, dir
		}},
		{"a hold restored at boot", func(t *testing.T, until time.Time) (*App, string) {
			dir := t.TempDir()
			writeQuotaHolds(t, dir, quotaHoldRecord{Site: "keep2share.cc", Resolver: "keep2share", Until: until})
			a, err := newApp(dir)
			if err != nil {
				t.Fatal(err)
			}
			return a, dir
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Far enough ahead that the boot finishes before the reset.
			until := time.Now().Add(3 * time.Second)
			a, dir := tc.boot(t, until)
			path := filepath.Join(dir, quotaHoldsFile)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("the hold was not on disk: %v", err)
			}
			a.Close()

			time.Sleep(time.Until(until) + 2*time.Second)

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("the holds file went missing: %v", err)
			}
			if string(after) != string(before) {
				t.Errorf("the holds file changed after Close: %s, was %s", after, before)
			}
		})
	}
}

// closeDuringAKeep2ShareWait runs a process under resume whose one download
// waits on a spent Keep2Share allowance while the queue plays, halts the queue
// by hand when halt is set, and closes it.
func closeDuringAKeep2ShareWait(t *testing.T, resume string, halt bool) bootFixture {
	t.Helper()
	f := newBootFixture(t, func(s *settings.Settings) { s.ResumeOnStart = resume }, core.Task{
		ID: "k2s", URL: "https://k2s.cc/file/" + k2sFile + "/x.mp4", Name: "x.mp4", Status: core.StatusQueued, Enabled: true,
	})
	a, err := newApp(f.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	a.holdOwnQuota("keep2share", "k2s.cc", time.Now().Add(time.Hour))
	a.SetHalted(false)
	if halt {
		a.SetHalted(true)
	}
	a.mu.Lock()
	status, active := a.tasks["k2s"].Status, a.active["k2s"]
	a.mu.Unlock()
	if status != core.StatusQueued || active {
		t.Fatalf("the held link = %q, active %v; want it waiting in the queue", status, active)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	return f
}

// haltedAfterBoot reports whether the queue came up halted, and fails when
// the held link did not come back to the queue.
func haltedAfterBoot(t *testing.T, a *App) bool {
	t.Helper()
	if got := taskOf(t, a, "k2s"); got.Status != core.StatusQueued {
		t.Fatalf("the held link = %q, want it queued", got.Status)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, held := a.quotaHold["keep2share.cc"]; !held {
		t.Fatal("the daily hold was not restored")
	}
	return a.halted
}

// A queue whose downloads were waiting only for the allowance was playing, so
// "running" brings it back playing and the downloads start at the reset.
func TestAQueueWaitingOnAQuotaCountsAsRunning(t *testing.T) {
	f := closeDuringAKeep2ShareWait(t, settings.ResumeRunning, false)
	if haltedAfterBoot(t, f.boot(t)) {
		t.Error("the queue came up halted, so the downloads wait past the reset for a press on play")
	}
}

func TestAQuotaWaitLeavesTheQueueHaltedUnderNever(t *testing.T) {
	f := closeDuringAKeep2ShareWait(t, settings.ResumeNever, false)
	if !haltedAfterBoot(t, f.boot(t)) {
		t.Error("the queue came up playing under \"never\"")
	}
}

func TestAQueueHaltedByHandDuringAQuotaWaitStaysHalted(t *testing.T) {
	f := closeDuringAKeep2ShareWait(t, settings.ResumeRunning, true)
	if !haltedAfterBoot(t, f.boot(t)) {
		t.Error("the queue the user halted came up playing")
	}
}

// The wait counts for the restart that follows it. A queue halted by hand in
// the next session stays halted after the one after.
func TestAQuotaWaitCountsForOneRestart(t *testing.T) {
	f := closeDuringAKeep2ShareWait(t, settings.ResumeRunning, false)
	a, err := newApp(f.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	a.SetHalted(true)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if !haltedAfterBoot(t, f.boot(t)) {
		t.Error("a queue halted by hand came up playing on an older quota wait")
	}
}

// TestALearnedAllowanceOutlivesTheProcess: what Keep2Share's readings taught
// about the daily allowance is written to the data folder and read back.
func TestALearnedAllowanceOutlivesTheProcess(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	al := keep2share.Allowance{Period: time.Date(2026, 12, 1, 5, 59, 59, 0, time.UTC), DayMax: 50_000_000_000}
	a.saveAllowance("keep2share.cc", al)
	a.Close()

	b, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := b.loadAllowance("keep2share.cc")
	if !got.Period.Equal(al.Period) || got.DayMax != al.DayMax {
		t.Errorf("read back %+v, want %+v", got, al)
	}
	if other := b.loadAllowance("k2s.cc"); other.Total() != 0 {
		t.Errorf("another site read back %+v", other)
	}
}

// TestALinkHeldForTheDailyQuotaSaysSo: a link that waits because its host's
// daily traffic is spent reads as short of traffic, not as an account
// problem. Other hosts, and the same host once the refill is past, keep the
// account reason.
func TestALinkHeldForTheDailyQuotaSaysSo(t *testing.T) {
	a := newQueueApp(t)
	k2s := "https://k2s.cc/file/abc123/x.mp4"
	a.holdOwnQuota("keep2share", "k2s.cc", time.Now().Add(time.Hour))

	a.mu.Lock()
	held, other := a.accountWaitLocked(k2s), a.accountWaitLocked("https://rapidgator.net/file/abc")
	a.quotaHold["keep2share.cc"] = ownQuota{until: time.Now().Add(-time.Minute), resolver: "keep2share"}
	past := a.accountWaitLocked(k2s)
	a.mu.Unlock()

	if held != core.WaitingQuota {
		t.Errorf("a link held for the daily quota waits with %q, want %q", held, core.WaitingQuota)
	}
	if other != core.WaitingAccount {
		t.Errorf("another host's link waits with %q, want %q", other, core.WaitingAccount)
	}
	if past != core.WaitingAccount {
		t.Errorf("a link whose refill is past waits with %q, want %q", past, core.WaitingAccount)
	}
}

// An account check can answer while the boot is still loading the list. Its
// reading puts nothing back then, so the one pass after loading still finds
// every download a captcha stopped, not only those loaded so far.
func TestAReadingWithTrafficDuringTheBootWaitsForTheWholeList(t *testing.T) {
	a := newQueueApp(t)
	a.mu.Lock()
	// Halted, so a download put back stays queued instead of failing again
	// against a host that does not exist.
	a.halted, a.manualHalt = true, true
	a.listLoaded = false
	a.tasks["f"] = &core.Task{ID: "f", URL: "https://k2s.cc/file/abc/x.mp4", Status: core.StatusError,
		Reason: core.ReasonCaptcha, Enabled: true}
	a.mu.Unlock()

	a.holdOwnQuota("keep2share", "k2s.cc", time.Time{})
	if got := taskOf(t, a, "f"); got.Status != core.StatusError {
		t.Fatalf("a reading during the boot put back a download (status %q)", got.Status)
	}

	a.mu.Lock()
	a.listLoaded = true
	a.mu.Unlock()
	a.holdOwnQuota("keep2share", "k2s.cc", time.Time{})
	if got := taskOf(t, a, "f"); got.Status != core.StatusQueued {
		t.Errorf("the reading after the list was loaded left the download a captcha stopped as %q, want it queued", got.Status)
	}
}
