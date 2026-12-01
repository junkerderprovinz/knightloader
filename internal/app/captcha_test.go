package app

// Captcha wiring (app_captcha.go), the paid solvers (app_captcha_solvers.go)
// and dispatchLocked's captcha check. KL_JD is unset, so captcha.JDSource
// answers ErrJDNotConfigured without a network call; the tests seed challenges
// straight into the store instead of faking a Source.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/settings"
)

func newCaptchaTestApp(t *testing.T) *App {
	t.Helper()
	a, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
	}); err != nil {
		t.Fatal(err)
	}
	return a
}

// A task waiting on a captcha stays in the queue like a held one: not
// dispatched and not failed.
func TestDispatchLockedHoldsCaptchaWaitingTask(t *testing.T) {
	a := newCaptchaTestApp(t)

	a.mu.Lock()
	a.tasks["t1"] = &core.Task{ID: "t1", URL: "https://host.example/t1", Status: core.StatusQueued, Enabled: true, Resolver: "jd"}
	a.queue = append(a.queue, "t1")
	a.mu.Unlock()

	a.captchaStateFor().store.Sync([]captcha.Challenge{
		{ID: "c1", Host: "host.example", TaskID: "t1", Kind: captcha.KindImage},
	})

	a.mu.Lock()
	a.dispatchLocked()
	inQueue := len(a.queue) == 1 && a.queue[0] == "t1"
	dispatched := a.active["t1"]
	status := a.tasks["t1"].Status
	a.mu.Unlock()

	if !inQueue {
		t.Errorf("task t1 left the queue while its captcha was still pending")
	}
	if dispatched {
		t.Errorf("task t1 was dispatched while its captcha was still pending")
	}
	if status == core.StatusError {
		t.Errorf("task t1 settled as a hard failure while merely waiting on a captcha")
	}
}

// Without a challenge in the store, a queued task dispatches normally.
func TestDispatchLockedDispatchesOnceTheCaptchaIsGone(t *testing.T) {
	a := newCaptchaTestApp(t)

	a.mu.Lock()
	a.tasks["t1"] = &core.Task{ID: "t1", URL: "https://host.example/t1", Status: core.StatusQueued, Enabled: true}
	a.queue = append(a.queue, "t1")
	a.mu.Unlock()

	a.mu.Lock()
	a.dispatchLocked()
	dispatched := a.active["t1"]
	a.mu.Unlock()

	if !dispatched {
		t.Errorf("a task with no captcha pending was held anyway")
	}
}

// A new challenge stamps core.ReasonCaptcha on its task.
func TestMarkCaptchaTasksStampsReasonOnce(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.mu.Lock()
	a.tasks["t1"] = &core.Task{ID: "t1", URL: "https://host.example/t1", Status: core.StatusRunning, Enabled: true}
	a.mu.Unlock()

	a.markCaptchaTasks([]captcha.Challenge{{ID: "c1", Host: "host.example", TaskID: "t1"}})

	a.mu.Lock()
	reason := a.tasks["t1"].Reason
	a.mu.Unlock()
	if reason != core.ReasonCaptcha {
		t.Fatalf("Reason = %q after markCaptchaTasks, want %q", reason, core.ReasonCaptcha)
	}

	// A challenge without a TaskID has nothing to mark and must not panic.
	a.markCaptchaTasks([]captcha.Challenge{{ID: "c2", Host: "other.example", TaskID: ""}})
}

// Settling clears ReasonCaptcha but leaves a newer reason, such as a real
// failure, alone.
func TestSettleCaptchaClearsReasonOnlyWhenStillCaptcha(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.mu.Lock()
	a.tasks["still-waiting"] = &core.Task{ID: "still-waiting", Status: core.StatusRunning, Reason: core.ReasonCaptcha}
	a.tasks["moved-on"] = &core.Task{ID: "moved-on", Status: core.StatusError, Reason: core.ReasonNetwork}
	a.mu.Unlock()

	a.settleCaptcha(captcha.Challenge{ID: "c1", Host: "h", TaskID: "still-waiting"}, "solved")
	a.settleCaptcha(captcha.Challenge{ID: "c2", Host: "h", TaskID: "moved-on"}, "timedOut")

	a.mu.Lock()
	r1 := a.tasks["still-waiting"].Reason
	r2 := a.tasks["moved-on"].Reason
	a.mu.Unlock()

	if r1 != core.ReasonUnknown {
		t.Errorf("still-waiting.Reason = %q after settling, want cleared to %q", r1, core.ReasonUnknown)
	}
	if r2 != core.ReasonNetwork {
		t.Errorf("moved-on.Reason = %q after settling, want the real failure reason left alone", r2)
	}
}

// A download that failed because nobody answered its captcha keeps that as its
// reason when the captcha leaves the list after the failure.
func TestSettleCaptchaLeavesAFailureOnTheCaptchaAlone(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.mu.Lock()
	a.tasks["unanswered"] = &core.Task{ID: "unanswered", Status: core.StatusError, Reason: core.ReasonCaptcha}
	a.mu.Unlock()

	a.settleCaptcha(captcha.Challenge{ID: "c1", Host: "h", TaskID: "unanswered"}, "timedOut")

	a.mu.Lock()
	got := a.tasks["unanswered"].Reason
	a.mu.Unlock()
	if got != core.ReasonCaptcha {
		t.Errorf("Reason = %q after settling, want the failure's %q kept", got, core.ReasonCaptcha)
	}
}

// A challenge whose task was deleted meanwhile must not panic.
func TestSettleCaptchaIsSafeWithNoMatchingTask(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.settleCaptcha(captcha.Challenge{ID: "c1", Host: "h", TaskID: "gone"}, "resolved")
}

func TestCaptchaWaitingLockedReflectsTheStore(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.mu.Lock()
	waiting := a.captchaWaitingLocked("t1")
	a.mu.Unlock()
	if waiting {
		t.Fatalf("captchaWaitingLocked(t1) = true before anything was ever seeded")
	}

	a.captchaStateFor().store.Sync([]captcha.Challenge{{ID: "c1", Host: "h", TaskID: "t1"}})
	a.mu.Lock()
	waiting = a.captchaWaitingLocked("t1")
	a.mu.Unlock()
	if !waiting {
		t.Fatalf("captchaWaitingLocked(t1) = false right after Sync seeded a challenge for it")
	}

	a.captchaStateFor().store.Remove("c1")
	a.mu.Lock()
	waiting = a.captchaWaitingLocked("t1")
	a.mu.Unlock()
	if waiting {
		t.Fatalf("captchaWaitingLocked(t1) = true after its challenge was removed")
	}
}

// A failing Source (here ErrJDNotConfigured) keeps the last good list rather
// than reading as "everything resolved".
func TestPollCaptchasOnceKeepsLastGoodListOnError(t *testing.T) {
	a := newCaptchaTestApp(t)
	st := a.captchaStateFor()
	st.store.Sync([]captcha.Challenge{{ID: "c1", Host: "h", TaskID: "t1"}})

	got := a.pollCaptchasOnce(st)
	if len(got) != 1 || got[0].ID != "c1" {
		t.Fatalf("pollCaptchasOnce against an unconfigured JD returned %+v, want the seeded challenge untouched", got)
	}
}

// CaptchaChallenges reads the cache and returns at once, although it also
// starts the poll loop.
func TestCaptchaChallengesStartsThePollerWithoutBlocking(t *testing.T) {
	a := newCaptchaTestApp(t)
	if got := a.CaptchaChallenges(); len(got) != 0 {
		t.Fatalf("CaptchaChallenges on a fresh App = %+v, want empty", got)
	}
}

// Without a sidecar both return an error rather than hanging; the routes map
// ErrJDNotConfigured to 503.
func TestAnswerAndAbortCaptchaReportJDNotConfigured(t *testing.T) {
	a := newCaptchaTestApp(t)

	if _, err := a.AnswerCaptcha(t.Context(), "c1", "text"); err == nil {
		t.Error("AnswerCaptcha with no JD configured returned no error")
	}
	if err := a.AbortCaptcha(t.Context(), "c1", captcha.AbortSkipOnce); err == nil {
		t.Error("AbortCaptcha with no JD configured returned no error")
	}
}

// fakeSolver is a captcha.Solver for solveCaptchaWith, so no real solving API
// is reached.
type fakeSolver struct {
	calls atomic.Int32
	text  string
	err   error
	// refuse is what Takes answers.
	refuse error
	// waitForDone blocks Solve until ctx is done and returns ctx.Err(), as a
	// real HTTP client does with an expired context.
	waitForDone bool
	// during runs inside Solve, where the request would be on its way.
	during func()
}

func (f *fakeSolver) Takes(captcha.Challenge) error { return f.refuse }

func (f *fakeSolver) Solve(ctx context.Context, _ captcha.Challenge) (string, error) {
	f.calls.Add(1)
	if f.during != nil {
		f.during()
	}
	if f.waitForDone {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return f.text, f.err
}

func paid(fs ...*fakeSolver) []paidSolver {
	out := make([]paidSolver, len(fs))
	for i, f := range fs {
		out[i] = paidSolver{label: fmt.Sprintf("solver %d", i+1), Solver: f}
	}
	return out
}

func imageChallenge(id string) captcha.Challenge {
	return captcha.Challenge{ID: id, Host: "h", Kind: captcha.KindImage, Payload: &captcha.ImagePayload{DataURL: "data:image/png;base64,Zm9v"}}
}

// pending puts c in the store the way a poll does before the solvers are
// started.
func pending(a *App, c captcha.Challenge) captcha.Challenge {
	a.captchaStateFor().store.Sync([]captcha.Challenge{c})
	return c
}

func solverReport(t *testing.T, a *App, id string) *captcha.SolverReport {
	t.Helper()
	c, ok := a.captchaStateFor().store.Get(id)
	if !ok {
		t.Fatalf("challenge %s has left the store", id)
	}
	return c.Solver
}

// The first solver to succeed wins and later ones are not tried.
func TestSolveCaptchaWithStopsAtFirstSuccess(t *testing.T) {
	a := newCaptchaTestApp(t)
	first := &fakeSolver{text: "ABCD"}
	second := &fakeSolver{text: "should never run"}

	a.solveCaptchaWith(paid(first, second), pending(a, imageChallenge("c1")))

	if first.calls.Load() != 1 {
		t.Errorf("first solver called %d times, want exactly 1", first.calls.Load())
	}
	if second.calls.Load() != 0 {
		t.Errorf("second solver called %d times, want 0; the first already succeeded", second.calls.Load())
	}
}

// A refusal costs nothing, so the next solver gets the captcha, and the prompt
// learns why the first one declined.
func TestARefusalPassesTheCaptchaToTheNextSolver(t *testing.T) {
	a := newCaptchaTestApp(t)
	broke := &fakeSolver{err: &captcha.Refusal{Code: "ERROR_ZERO_BALANCE", Detail: "no funds"}}
	next := &fakeSolver{text: "EFGH"}

	a.solveCaptchaWith(paid(broke, next), pending(a, imageChallenge("c1")))

	if broke.calls.Load() != 1 || next.calls.Load() != 1 {
		t.Fatalf("solvers called %d and %d times, want once each", broke.calls.Load(), next.calls.Load())
	}
	r := solverReport(t, a, "c1")
	if r == nil || len(r.Refusals) != 1 {
		t.Fatalf("report = %+v, want the one refusal on it", r)
	}
	if got := r.Refusals[0]; got.Solver != "solver 1" || got.Code != "ERROR_ZERO_BALANCE" || got.Detail != "no funds" {
		t.Errorf("refusal = %+v, want the provider's reason under the first solver's name", got)
	}
}

// A provider that took the task may bill it whether or not an answer came
// back, so the captcha is not paid for a second time elsewhere.
func TestATakenTaskIsNotSentToAnotherSolver(t *testing.T) {
	a := newCaptchaTestApp(t)
	silent := &fakeSolver{err: fmt.Errorf("%w: connection reset", captcha.ErrTaskTaken)}
	next := &fakeSolver{text: "should never run"}

	a.solveCaptchaWith(paid(silent, next), pending(a, imageChallenge("c1")))

	if next.calls.Load() != 0 {
		t.Errorf("second solver called %d times after the first took the task", next.calls.Load())
	}
	r := solverReport(t, a, "c1")
	if r == nil || r.State != captcha.SolverStopped || len(r.Refusals) != 1 || r.Refusals[0].Code != captcha.RefusalNoAnswer || !r.Refusals[0].Taken {
		t.Errorf("report = %+v, want stopped with a taken noAnswer line", r)
	}
}

// Anti-Captcha bills a task its workers gave up on, so that verdict ends the
// walk like any other failure of a task the provider took, and the prompt
// still shows the provider's reason.
func TestAProviderGivingUpOnATakenTaskEndsTheWalk(t *testing.T) {
	a := newCaptchaTestApp(t)
	gaveUp := &fakeSolver{err: fmt.Errorf("%w: %w", captcha.ErrTaskTaken, &captcha.Refusal{Code: "ERROR_CAPTCHA_UNSOLVABLE", Detail: "workers could not solve it"})}
	next := &fakeSolver{text: "should never run"}

	a.solveCaptchaWith(paid(gaveUp, next), pending(a, imageChallenge("c1")))

	if next.calls.Load() != 0 {
		t.Errorf("second solver called %d times after the first gave up on a task it had taken", next.calls.Load())
	}
	r := solverReport(t, a, "c1")
	if r == nil || len(r.Refusals) != 1 || r.Refusals[0].Code != "ERROR_CAPTCHA_UNSOLVABLE" || !r.Refusals[0].Taken {
		t.Errorf("report = %+v, want the provider's code on a taken line", r)
	}
}

// JD keeps its captchas across a restart of this app, so a captcha is written
// down before a solver is asked, and the next process does not send it again.
func TestACaptchaSentToASolverIsNotSentAgainAfterARestart(t *testing.T) {
	a := newCaptchaTestApp(t)
	restart := func() *paidLedger { return &paidLedger{path: filepath.Join(a.DataDir, paidLedgerFile)} }
	sentAgain := true
	s := &fakeSolver{text: "ABCD", during: func() { sentAgain = restart().claim("c1", time.Now()) }}

	a.solveCaptchaWith(paid(s), pending(a, imageChallenge("c1")))

	if s.calls.Load() != 1 {
		t.Fatalf("solver called %d times, want 1", s.calls.Load())
	}
	if sentAgain {
		t.Error("a process started while the solver worked would send the captcha again")
	}
}

// A captcha still held back for a watcher went to nobody, so after a restart
// the solvers may take it.
func TestACaptchaHeldBackAtARestartIsStillSolved(t *testing.T) {
	path := filepath.Join(t.TempDir(), paidLedgerFile)
	now := time.Now()
	before := &paidLedger{path: path}
	before.claim("held", now)
	before.claim("sent", now)
	before.markSent("sent", now)

	after := &paidLedger{path: path}
	if !after.claim("held", now) {
		t.Error("a captcha nobody was sent was lost with the restart")
	}
	if after.claim("sent", now) {
		t.Error("a captcha a solver was sent came back after the restart")
	}
}

// JD can list a challenge again after it dropped out of one poll; the solvers
// must not be paid for it twice.
func TestTheSameCaptchaIsNeverSentToTheSolversTwice(t *testing.T) {
	a := newCaptchaTestApp(t)
	s := &fakeSolver{err: &captcha.Refusal{Code: "ERROR_CAPTCHA_UNSOLVABLE"}}
	c := pending(a, imageChallenge("c1"))

	a.solveCaptchaWith(paid(s), c)
	a.solveCaptchaWith(paid(s), c)

	if s.calls.Load() != 1 {
		t.Errorf("solver called %d times for one captcha, want 1", s.calls.Load())
	}
}

// A captcha held back for a watcher went to nobody, so when it drops out of one
// poll and JD lists it again, the solvers still take it once nobody watches.
func TestAHeldCaptchaThatComesBackIsStillSolved(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}
	c := pending(a, imageChallenge("c1"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(paid(s), c)
	}()
	waitFor(t, "the waiting report", func() bool {
		got, _ := a.captchaStateFor().store.Get("c1")
		return got.Solver != nil && got.Solver.State == captcha.SolverWaiting
	})
	a.captchaStateFor().store.Sync(nil)
	<-done

	a.Hub.SetVisible(viewer, false)
	a.solveCaptchaWith(paid(s), pending(a, c))

	if s.calls.Load() != 1 {
		t.Errorf("solver called %d times for the captcha JD listed again, want 1", s.calls.Load())
	}
}

// A poll that lists a held captcha again just as its wait ends starts a solve
// that finds the claim still taken and gives up, so the wait that ended takes
// the captcha up again.
func TestACaptchaListedAgainAsItsWaitEndsIsStillSolved(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}
	c := pending(a, imageChallenge("c1"))
	ledger := &a.captchaStateFor().paid

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(paid(s), c)
	}()
	waitFor(t, "the waiting report", func() bool {
		got, _ := a.captchaStateFor().store.Get("c1")
		return got.Solver != nil && got.Solver.State == captcha.SolverWaiting
	})
	// The solve the second listing starts, turned away by the held claim.
	a.solveCaptchaWith(paid(s), c)

	// Holding the ledger stops the wait between seeing the captcha gone and
	// giving up its claim, which is where JD lists it again.
	ledger.mu.Lock()
	a.captchaStateFor().store.Sync(nil)
	waitForGoroutineIn(t, "(*paidLedger).release")
	pending(a, c)
	ledger.mu.Unlock()

	a.Hub.SetVisible(viewer, false)
	<-done
	if s.calls.Load() != 1 {
		t.Errorf("solver called %d times for the captcha JD listed again, want 1", s.calls.Load())
	}
}

// waitForGoroutineIn waits until a goroutine is inside fn, spelled the way a
// stack trace names it.
func waitForGoroutineIn(t *testing.T, fn string) {
	t.Helper()
	buf := make([]byte, 1<<20)
	waitFor(t, "a goroutine in "+fn, func() bool {
		return bytes.Contains(buf[:runtime.Stack(buf, true)], []byte(fn))
	})
}

// Challenges with nothing a solver could work from never reach one.
func TestUnsolvableChallengesNeverReachASolver(t *testing.T) {
	a := newCaptchaTestApp(t)
	cases := []captcha.Challenge{
		{ID: "unsupported", Kind: captcha.KindUnsupported, Payload: &captcha.UnsupportedPayload{Vendor: "SomeVendor"}},
		{ID: "empty-image", Kind: captcha.KindImage, Payload: &captcha.ImagePayload{DataURL: ""}},
		{ID: "unreadable-image", Kind: captcha.KindImage, Payload: &captcha.ImagePayload{DataURL: "data:image/png;base64,@@@"}},
		{ID: "no-payload", Kind: captcha.KindImage, Payload: nil},
		{ID: "no-site-key", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{Vendor: captcha.VendorRecaptcha}},
	}
	for _, c := range cases {
		f := &fakeSolver{text: "should never run"}
		a.solveCaptchaWith(paid(f), pending(a, c))
		if f.calls.Load() != 0 {
			t.Errorf("challenge %s: solver was called %d times, want 0", c.ID, f.calls.Load())
		}
	}
}

func TestATokenCaptchaGoesToTheSolvers(t *testing.T) {
	a := newCaptchaTestApp(t)
	f := &fakeSolver{text: "03AGdBq-token"}
	c := captcha.Challenge{ID: "w1", Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorRecaptcha, SiteKey: "6Lc-key", SiteURL: "https://h/dl",
	}}

	a.solveCaptchaWith(paid(f), pending(a, c))

	if f.calls.Load() != 1 {
		t.Errorf("solver called %d times for a reCAPTCHA, want 1", f.calls.Load())
	}
}

// A captcha no configured solver takes is reported straight away and waits
// for nobody, even with the watching switch on and a viewer present.
func TestACaptchaNoSolverTakesIsReportedAtOnce(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	addViewer(t, a)
	refusal := &captcha.Refusal{Code: captcha.RefusalUnsupported}
	one, two := &fakeSolver{refuse: refusal}, &fakeSolver{refuse: refusal}
	c := captcha.Challenge{ID: "h1", Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorHCaptcha, SiteKey: "10000000-ffff-ffff-ffff-000000000001",
	}}

	a.solveCaptchaWith(paid(one, two), pending(a, c))

	if one.calls.Load()+two.calls.Load() != 0 {
		t.Error("a solver that does not take hCaptcha was asked to solve one")
	}
	r := solverReport(t, a, "h1")
	if r == nil || r.State != captcha.SolverStopped || len(r.Refusals) != 2 {
		t.Fatalf("report = %+v, want stopped with both refusals", r)
	}
	for _, line := range r.Refusals {
		if line.Code != captcha.RefusalUnsupported {
			t.Errorf("refusal = %+v, want unsupported", line)
		}
	}
}

// No configured solver is the ordinary case and must not panic.
func TestSolveCaptchaWithNoSolversIsANoop(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.solveCaptchaWith(nil, pending(a, imageChallenge("c1")))
}

// Once a challenge has expired, no further solver is tried.
func TestSolveCaptchaWithStopsOnExpiredChallenge(t *testing.T) {
	a := newCaptchaTestApp(t)
	first := &fakeSolver{waitForDone: true}
	second := &fakeSolver{text: "should never run"}

	c := imageChallenge("c1")
	c.ExpiresAt = time.Now().Add(-time.Hour)

	a.solveCaptchaWith(paid(first, second), pending(a, c))

	if first.calls.Load() != 1 {
		t.Errorf("first solver called %d times, want exactly 1", first.calls.Load())
	}
	if second.calls.Load() != 0 {
		t.Errorf("second solver called %d times, want 0; the challenge had already expired", second.calls.Load())
	}
}

// onlyUnwatched switches the watching rule on with the longest wait there is,
// and shortens how often a held-back solver looks again.
func onlyUnwatched(t *testing.T, a *App) {
	t.Helper()
	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		CaptchaSolverOnlyUnwatched: true, CaptchaSolverWait: settings.MaxCaptchaSolverWait,
	}); err != nil {
		t.Fatal(err)
	}
	prev := captchaWatchInterval
	captchaWatchInterval = 5 * time.Millisecond
	t.Cleanup(func() { captchaWatchInterval = prev })
}

// addViewer connects a viewer whose prompt listens for captchas and is on
// screen, the way the web interface's captcha window does.
func addViewer(t *testing.T, a *App) *activityFakeConn {
	t.Helper()
	fc := &activityFakeConn{}
	a.Hub.Add(fc)
	t.Cleanup(func() { a.Hub.Remove(fc) })
	a.Hub.Subscribe(fc, []string{"captcha", "captchaResolved"})
	a.Hub.SetVisible(fc, true)
	return fc
}

// shortGrace shortens how long a viewer that went away without saying so
// still counts as watching.
func shortGrace(t *testing.T, d time.Duration) {
	t.Helper()
	prev := captchaWatchGrace
	captchaWatchGrace = d
	t.Cleanup(func() { captchaWatchGrace = prev })
}

// A socket that drops may be the prompt reconnecting, behind a proxy that
// closes idle connections, so the solvers wait out the grace period before
// they take over.
func TestADroppedViewerHoldsTheSolversForTheGracePeriod(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	shortGrace(t, 500*time.Millisecond)
	viewer := addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}

	solveInBackground(t, a, paid(s), pending(a, imageChallenge("c1")))
	waitFor(t, "the waiting report", func() bool {
		c, _ := a.captchaStateFor().store.Get("c1")
		return c.Solver != nil && c.Solver.State == captcha.SolverWaiting
	})

	a.Hub.Remove(viewer)
	time.Sleep(100 * time.Millisecond)
	if s.calls.Load() != 0 {
		t.Fatal("the solver started the moment the prompt's socket dropped")
	}
	waitFor(t, "the solver taking over after the grace period", func() bool { return s.calls.Load() == 1 })
}

// An app that polls the list holds no socket, and while it polls, somebody is
// watching.
func TestAPollingAppHoldsTheSolversBack(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	shortGrace(t, 500*time.Millisecond)
	s := &fakeSolver{text: "ABCD"}

	a.Hub.Seen("captcha")
	solveInBackground(t, a, paid(s), pending(a, imageChallenge("c1")))
	for range 3 {
		time.Sleep(100 * time.Millisecond)
		a.Hub.Seen("captcha")
	}
	if s.calls.Load() != 0 {
		t.Fatal("the solver started while the app was polling")
	}
	waitFor(t, "the solver taking over once the app stopped polling", func() bool { return s.calls.Load() == 1 })
}

// solveInBackground runs solveCaptchaWith the way a poll does, and waits for it
// before the test's App is closed.
func solveInBackground(t *testing.T, a *App, solvers []paidSolver, c captcha.Challenge) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(solvers, c)
	}()
	t.Cleanup(func() { <-done })
}

func TestSolversWaitWhileSomebodyWatches(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}

	solveInBackground(t, a, paid(s), pending(a, imageChallenge("c1")))

	waitFor(t, "the waiting report", func() bool {
		c, _ := a.captchaStateFor().store.Get("c1")
		return c.Solver != nil && c.Solver.State == captcha.SolverWaiting
	})
	if r := solverReport(t, a, "c1"); r.Until.IsZero() {
		t.Error("the waiting report says nothing about when the solver takes over")
	}
	time.Sleep(50 * time.Millisecond)
	if s.calls.Load() != 0 {
		t.Fatal("the solver started while somebody was watching")
	}

	// The tab goes to the background: nobody is watching any more.
	a.Hub.SetVisible(viewer, false)
	waitFor(t, "the solver taking over", func() bool { return s.calls.Load() == 1 })
}

// Nobody answering in time hands the captcha to the solver anyway, at the
// latest halfway to its expiry.
func TestASolverTakesOverWhenNobodyAnswersInTime(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}
	c := imageChallenge("c1")
	c.ExpiresAt = time.Now().Add(2 * time.Second)

	solveInBackground(t, a, paid(s), pending(a, c))

	waitFor(t, "the solver taking over", func() bool { return s.calls.Load() == 1 })
	if time.Now().After(c.ExpiresAt) {
		t.Error("the solver took over only after the captcha had expired")
	}
}

// An answer at the prompt while the solvers wait means nobody is paid.
func TestAnAnswerWhileTheSolversWaitCostsNothing(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}
	c := pending(a, imageChallenge("c1"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(paid(s), c)
	}()
	waitFor(t, "the waiting report", func() bool {
		got, _ := a.captchaStateFor().store.Get("c1")
		return got.Solver != nil && got.Solver.State == captcha.SolverWaiting
	})
	a.settleCaptcha(c, "solved")
	<-done

	if s.calls.Load() != 0 {
		t.Errorf("solver called %d times for a captcha somebody answered", s.calls.Load())
	}
}

// solverStates waits until challenge id's report reaches f in state last, and
// returns every state broadcast for it up to then. A viewer's messages arrive
// in order, so nothing broadcast before that one is still on its way.
func solverStates(t *testing.T, f *activityFakeConn, id, last string) []string {
	t.Helper()
	var states []string
	waitFor(t, "the "+last+" report", func() bool {
		states = states[:0]
		for _, raw := range f.snapshot() {
			var m struct {
				Type string `json:"type"`
				Data struct {
					ID     string                `json:"id"`
					Solver *captcha.SolverReport `json:"solver"`
				} `json:"data"`
			}
			if json.Unmarshal(raw, &m) == nil && m.Type == "captcha" && m.Data.ID == id && m.Data.Solver != nil {
				states = append(states, m.Data.Solver.State)
			}
		}
		return len(states) > 0 && states[len(states)-1] == last
	})
	return states
}

// A browser tab cannot run a Cloudflare Turnstile, so a viewer on screen does
// not hold the solvers back for one.
func TestTheSolversDoNotWaitForATurnstile(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	s := &fakeSolver{text: "token"}
	c := captcha.Challenge{ID: "t1", Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorTurnstile, SiteKey: "0x4AAAAAAA",
	}}
	c.ExpiresAt = time.Now().Add(time.Second)

	a.solveCaptchaWith(paid(s), pending(a, c))

	if got := solverStates(t, viewer, "t1", captcha.SolverSolving); len(got) != 1 {
		t.Errorf("reports %v, want the solver at work straight away", got)
	}
}

// The phone app runs a Turnstile under the hoster's address and says so when it
// reads the list, so it holds the solvers back for one until it cannot load
// it. An app that names only the widget kind predates that and does not.
func TestThePhoneHoldsTheSolversForATurnstileItRuns(t *testing.T) {
	a := newCaptchaTestApp(t)
	c := pending(a, captcha.Challenge{ID: "t1", Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorTurnstile, SiteKey: "0x4AAAAAAA",
	}})

	a.CaptchaSeen([]string{"image", "click", "widget"})
	if a.captchaWatched(c) {
		t.Fatal("an app that cannot run a Turnstile holds the solvers back for one")
	}
	a.CaptchaSeen([]string{"image", "click", "widget", "turnstile"})
	if !a.captchaWatched(c) {
		t.Fatal("the phone that runs a Turnstile does not hold the solvers back for one")
	}
	a.ReportCaptchaUnanswerable("t1", CaptchaPhone)
	if a.captchaWatched(c) {
		t.Error("a phone that cannot load the Turnstile still holds the solvers")
	}
}

// An app that names pictures and clicks alone, as the phone did on a phrase
// connection, holds the solvers back for a picture only.
func TestAnAppHoldsTheSolversOnlyForWhatItCanAnswer(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	a.Hub.SetVisible(viewer, false)
	a.CaptchaSeen([]string{"image", "click"})

	widget := captcha.Challenge{ID: "w1", Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorRecaptcha, SiteKey: "6Lc-key",
	}}
	widget.ExpiresAt = time.Now().Add(time.Second)
	a.solveCaptchaWith(paid(&fakeSolver{text: "token"}), pending(a, widget))
	if got := solverStates(t, viewer, "w1", captcha.SolverSolving); len(got) != 1 {
		t.Errorf("reCAPTCHA reports %v, want the solver at work straight away", got)
	}

	picture := imageChallenge("i1")
	picture.ExpiresAt = time.Now().Add(time.Second)
	a.solveCaptchaWith(paid(&fakeSolver{text: "ABCD"}), pending(a, picture))
	if got := solverStates(t, viewer, "i1", captcha.SolverSolving); len(got) != 2 || got[0] != captcha.SolverWaiting {
		t.Errorf("picture reports %v, want the solvers waiting for the app first", got)
	}
}

func recaptchaChallenge(id string) captcha.Challenge {
	return captcha.Challenge{ID: id, Host: "h", Kind: captcha.KindWidget, Payload: &captcha.WidgetPayload{
		Vendor: captcha.VendorRecaptcha, SiteKey: "6Lc-key",
	}}
}

// A reCAPTCHA whose key refuses this instance cannot be answered in the window
// watching it, so once the window says so, the solvers stop waiting for it.
func TestAWindowThatCannotLoadACaptchaStopsHoldingTheSolvers(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	addViewer(t, a)
	s := &fakeSolver{text: "token"}
	c := pending(a, recaptchaChallenge("w1"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(paid(s), c)
	}()
	waitFor(t, "the waiting report", func() bool {
		got, _ := a.captchaStateFor().store.Get("w1")
		return got.Solver != nil && got.Solver.State == captcha.SolverWaiting
	})
	if !a.ReportCaptchaUnanswerable("w1", CaptchaWindow) {
		t.Fatal("a pending captcha was not taken as unanswerable")
	}
	if !pollUntil(t, time.Second, func() bool { return s.calls.Load() == 1 }) {
		t.Fatal("the solver still waits for a window that cannot load the captcha")
	}
	<-done
}

// Only a pending captcha can be marked, and every mark leaves with it, so a
// caller cannot fill the table with ids.
func TestAnUnanswerableMarkLastsAsLongAsItsCaptcha(t *testing.T) {
	a := newCaptchaTestApp(t)
	c := pending(a, imageChallenge("c1"))

	if a.ReportCaptchaUnanswerable("gone", CaptchaWindow) || a.CaptchaUnanswerable("gone", CaptchaWindow) {
		t.Error("a captcha that is not pending was marked")
	}
	a.ReportCaptchaUnanswerable("c1", CaptchaWindow)
	a.ReportCaptchaUnanswerable("c1", CaptchaPhone)
	a.settleCaptcha(c, "solved")
	if a.CaptchaUnanswerable("c1", CaptchaWindow) || a.CaptchaUnanswerable("c1", CaptchaPhone) {
		t.Error("a mark outlived its captcha")
	}
}

// A window that loads the captcha after a refresh can answer it, so it holds
// the solvers back again.
func TestAWindowThatLoadsACaptchaAfterAllHoldsTheSolversAgain(t *testing.T) {
	a := newCaptchaTestApp(t)
	addViewer(t, a)
	c := pending(a, recaptchaChallenge("w1"))

	a.ReportCaptchaUnanswerable("w1", CaptchaWindow)
	if a.captchaWatched(c) {
		t.Fatal("a window that cannot load the captcha still holds the solvers")
	}
	a.WithdrawCaptchaUnanswerable("w1", CaptchaWindow)
	if !a.captchaWatched(c) {
		t.Error("the window loaded the captcha after all, but no longer holds the solvers")
	}
}

// The phone app on a connection saved by address answers a reCAPTCHA in its
// own window. When that will not load, the phone stops holding the solvers
// back, until it loads after all.
func TestThePhoneStopsHoldingTheSolversForACaptchaItCannotLoad(t *testing.T) {
	a := newCaptchaTestApp(t)
	a.CaptchaSeen([]string{"image", "click", "widget"})
	c := pending(a, recaptchaChallenge("w1"))

	if !a.captchaWatched(c) {
		t.Fatal("the phone reading the list does not hold the solvers back for a reCAPTCHA")
	}
	a.ReportCaptchaUnanswerable("w1", CaptchaPhone)
	if a.captchaWatched(c) {
		t.Error("a phone that cannot load the captcha still holds the solvers")
	}
	a.WithdrawCaptchaUnanswerable("w1", CaptchaPhone)
	if !a.captchaWatched(c) {
		t.Error("the phone loaded the captcha after all, but no longer holds the solvers")
	}
}

// A window and the phone load the widget apart, and one of them failing says
// nothing about the other, which may still answer.
func TestAViewerThatCannotLoadACaptchaLeavesTheOtherWatching(t *testing.T) {
	a := newCaptchaTestApp(t)
	c := pending(a, recaptchaChallenge("w1"))
	window := addViewer(t, a)
	a.CaptchaSeen([]string{"image", "click", "widget"})

	a.ReportCaptchaUnanswerable("w1", CaptchaWindow)
	if !a.captchaWatched(c) {
		t.Error("the window's report let the solvers past the phone that is watching")
	}
	a.WithdrawCaptchaUnanswerable("w1", CaptchaWindow)

	a.ReportCaptchaUnanswerable("w1", CaptchaPhone)
	if !a.captchaWatched(c) {
		t.Error("the phone's report let the solvers past the window that is watching")
	}
	a.Hub.SetVisible(window, false)
	if a.captchaWatched(c) {
		t.Error("the phone that cannot load the captcha still holds the solvers once the window is gone")
	}
}

// answerLog is a captcha.Source that takes the first answer to a challenge,
// as JD does, and reports every later one as too late.
type answerLog struct {
	mu       sync.Mutex
	answers  []string
	answered map[string]bool
}

func (l *answerLog) List(context.Context) ([]captcha.Challenge, error) {
	return nil, captcha.ErrJDNotConfigured
}

func (l *answerLog) Answer(_ context.Context, id, text string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.answers = append(l.answers, text)
	first := !l.answered[id]
	l.answered[id] = true
	return first, nil
}

func (l *answerLog) Abort(context.Context, string, captcha.AbortScope) error { return nil }

func (l *answerLog) got() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.answers...)
}

// answeringTo swaps a's source for an answerLog, under the lock the poll reads
// the source under.
func answeringTo(a *App) *answerLog {
	l := &answerLog{answered: map[string]bool{}}
	st := a.captchaStateFor()
	st.pollMu.Lock()
	st.source = l
	st.pollMu.Unlock()
	return l
}

// resolutions lists the reasons every captchaResolved for id reached f with.
func resolutions(f *activityFakeConn, id string) []string {
	var out []string
	for _, raw := range f.snapshot() {
		var m struct {
			Type string            `json:"type"`
			Data CaptchaResolution `json:"data"`
		}
		if json.Unmarshal(raw, &m) == nil && m.Type == "captchaResolved" && m.Data.ID == id {
			out = append(out, m.Data.Reason)
		}
	}
	return out
}

// A solver handed the captcha while the window could not load it keeps the
// job once the window loads it after all: the provider may bill it anyway, and
// its answer still counts when it comes first.
func TestASolverAtWorkCarriesOnWhenTheWindowLoadsTheCaptchaAfterAll(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	viewer := addViewer(t, a)
	jd := answeringTo(a)
	s := &fakeSolver{text: "token", during: func() { a.WithdrawCaptchaUnanswerable("w1", CaptchaWindow) }}
	c := pending(a, recaptchaChallenge("w1"))

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.solveCaptchaWith(paid(s), c)
	}()
	waitFor(t, "the waiting report", func() bool {
		got, _ := a.captchaStateFor().store.Get("w1")
		return got.Solver != nil && got.Solver.State == captcha.SolverWaiting
	})
	a.ReportCaptchaUnanswerable("w1", CaptchaWindow)
	<-done

	if got := jd.got(); len(got) != 1 || got[0] != "token" {
		t.Errorf("JD was sent %q, want the solver's one answer", got)
	}
	if a.captchaPending("w1") {
		t.Error("the solver's answer did not settle the captcha")
	}
	waitFor(t, "the captcha's end", func() bool { return len(resolutions(viewer, "w1")) > 0 })
	if got := resolutions(viewer, "w1"); len(got) != 1 || got[0] != "solved" {
		t.Errorf("the captcha ended %q, want solved once", got)
	}
}

// Somebody who answers in the window while a solver works on the captcha is
// first to JD, and the solver's answer after it settles nothing a second time.
func TestAnAnswerInTheWindowBeatsASolverAtWork(t *testing.T) {
	a := newCaptchaTestApp(t)
	viewer := addViewer(t, a)
	jd := answeringTo(a)
	s := &fakeSolver{text: "token", during: func() {
		if res, err := a.AnswerCaptcha(context.Background(), "w1", "by hand"); !res.StillValid || err != nil {
			t.Errorf("the answer in the window came back %v, %v, want still valid", res.StillValid, err)
		}
	}}

	a.solveCaptchaWith(paid(s), pending(a, recaptchaChallenge("w1")))

	if got := jd.got(); len(got) != 2 || got[0] != "by hand" {
		t.Errorf("JD was sent %q, want the answer in the window first", got)
	}
	waitFor(t, "the captcha's end", func() bool { return len(resolutions(viewer, "w1")) > 0 })
	if got := resolutions(viewer, "w1"); len(got) != 1 || got[0] != "solved" {
		t.Errorf("the captcha ended %q, want solved once", got)
	}
}

func TestSolversStartAtOnceWhenNobodyWatches(t *testing.T) {
	a := newCaptchaTestApp(t)
	onlyUnwatched(t, a)
	hidden := addViewer(t, a)
	a.Hub.SetVisible(hidden, false)
	s := &fakeSolver{text: "ABCD"}

	a.solveCaptchaWith(paid(s), pending(a, imageChallenge("c1")))

	if s.calls.Load() != 1 {
		t.Errorf("solver called %d times with nobody watching, want 1 straight away", s.calls.Load())
	}
}

// With the switch off, the default, a viewer changes nothing: the solvers
// work alongside the prompt.
func TestWithoutTheSwitchSolversStartDespiteAViewer(t *testing.T) {
	a := newCaptchaTestApp(t)
	addViewer(t, a)
	s := &fakeSolver{text: "ABCD"}

	a.solveCaptchaWith(paid(s), pending(a, imageChallenge("c1")))

	if s.calls.Load() != 1 {
		t.Errorf("solver called %d times, want 1 straight away", s.calls.Load())
	}
}

func TestSolverTakeoverIsNeverPastHalfTheCaptchasTime(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		expires time.Time
		want    time.Time
	}{
		{"no deadline", time.Time{}, now.Add(time.Minute)},
		{"a long deadline", now.Add(10 * time.Minute), now.Add(time.Minute)},
		{"a short deadline", now.Add(time.Minute), now.Add(30 * time.Second)},
	}
	for _, c := range cases {
		if got := solverTakeoverAt(now, time.Minute, c.expires); !got.Equal(c.want) {
			t.Errorf("%s: takeover at %v, want %v", c.name, got, c.want)
		}
	}
}

// Solvers without a stored credential are skipped and the configured order is
// kept.
func TestCaptchaSolversReadsOrderAndCredentials(t *testing.T) {
	a := newCaptchaTestApp(t)

	if got := a.captchaSolvers(); len(got) != 0 {
		t.Fatalf("captchaSolvers with no configured order = %d solvers, want 0", len(got))
	}

	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		CaptchaSolverOrder: []string{"anticaptcha", "2captcha"},
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.captchaSolvers(); len(got) != 0 {
		t.Fatalf("captchaSolvers with an order but no stored keys = %d solvers, want 0", len(got))
	}

	if err := a.Accounts.SetCredential("2captcha", "", accounts.Credential{APIKey: "fake-2captcha-key"}); err != nil {
		t.Fatal(err)
	}
	got := a.captchaSolvers()
	if len(got) != 1 {
		t.Fatalf("captchaSolvers with only 2captcha configured = %d solvers, want 1", len(got))
	}
	if _, ok := got[0].Solver.(*captcha.TwoCaptchaSolver); !ok || got[0].label != "2Captcha" {
		t.Fatalf("captchaSolvers()[0] = %s %T, want 2Captcha's solver", got[0].label, got[0].Solver)
	}

	if err := a.Accounts.SetCredential("anticaptcha", "", accounts.Credential{APIKey: "fake-anticaptcha-key"}); err != nil {
		t.Fatal(err)
	}
	got = a.captchaSolvers()
	if len(got) != 2 {
		t.Fatalf("captchaSolvers with both configured = %d solvers, want 2", len(got))
	}
	// CaptchaSolverOrder's order, not the catalogue's.
	if _, ok := got[0].Solver.(*captcha.AntiCaptchaSolver); !ok {
		t.Fatalf("captchaSolvers()[0] = %T, want *captcha.AntiCaptchaSolver (the configured order's first entry)", got[0].Solver)
	}
	if _, ok := got[1].Solver.(*captcha.TwoCaptchaSolver); !ok {
		t.Fatalf("captchaSolvers()[1] = %T, want *captcha.TwoCaptchaSolver", got[1].Solver)
	}
}

// A solver with a key is tried whether or not the order names it: the order
// only says who goes first, and the ones it leaves out follow in catalogue
// order.
func TestCaptchaSolversTryAKeyTheOrderLeavesOut(t *testing.T) {
	a := newCaptchaTestApp(t)
	for _, id := range []string{"2captcha", "anticaptcha"} {
		if err := a.Accounts.SetCredential(id, "", accounts.Credential{APIKey: "fake-" + id + "-key"}); err != nil {
			t.Fatal(err)
		}
	}

	got := a.captchaSolvers()
	if len(got) != 2 || got[0].label != "2Captcha" || got[1].label != "Anti-Captcha" {
		t.Fatalf("captchaSolvers with no order = %v, want 2Captcha then Anti-Captcha in catalogue order", labels(got))
	}

	if _, err := a.ApplySettings(settings.Settings{
		MaxConcurrent: 4, MaxPerHost: 4, DownloadDir: t.TempDir(),
		CaptchaSolverOrder: []string{"anticaptcha"},
	}); err != nil {
		t.Fatal(err)
	}
	got = a.captchaSolvers()
	if len(got) != 2 || got[0].label != "Anti-Captcha" || got[1].label != "2Captcha" {
		t.Fatalf("captchaSolvers with Anti-Captcha ordered first = %v, want Anti-Captcha then 2Captcha", labels(got))
	}
}

func labels(solvers []paidSolver) []string {
	out := make([]string, len(solvers))
	for i, s := range solvers {
		out[i] = s.label
	}
	return out
}
