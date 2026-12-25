package app

// Captchas: a hoster or a login asking a human something before a download can
// continue. This wires internal/captcha's Source and Store into the App: a poll
// loop, the hub events a browser needs to show a prompt, and the check
// dispatchLocked uses to hold a waiting task.
//
// Which challenge a task waits on lives in captcha.Store (indexed by task id),
// not on core.Task. The only task field touched is Reason, set to
// core.ReasonCaptcha while a challenge is pending.
//
// The state lives in a package-level map keyed by *App.

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// captchaPollInterval is how often pending challenges are listed: often enough
// that an expired challenge clears within seconds.
const captchaPollInterval = 2 * time.Second

// captchaState is one App's captcha wiring.
type captchaState struct {
	tests *captcha.TestSource
	// asks holds the captchas KnightLoader's own hoster clients wait on, and
	// desk puts those clients' captchas to the solvers and the prompts.
	asks  *captcha.AskSource
	desk  *captcha.Desk
	store *captcha.Store
	// solvers returns the paid solvers in the user's order, captchaSolvers
	// outside the tests.
	solvers func() []captcha.NamedSolver

	startOnce sync.Once
	// pollMu serialises poll passes, so a manual refresh and a tick do not
	// publish the same arrival twice.
	pollMu sync.Mutex

	paid paidLedger

	// unanswerable holds the pending challenges a window or the phone app could
	// not load, and which of the two said so, see ReportCaptchaUnanswerable.
	// settleCaptcha drops a challenge from it under unanswerableMu once it has
	// left the store.
	unanswerableMu sync.Mutex
	unanswerable   map[string]map[CaptchaViewer]bool
}

var (
	captchaMu  sync.Mutex
	captchaReg = map[*App]*captchaState{}
)

// captchaStateFor returns this App's captcha wiring, building it on first use.
func (a *App) captchaStateFor() *captchaState {
	captchaMu.Lock()
	defer captchaMu.Unlock()
	st, ok := captchaReg[a]
	if !ok {
		st = &captchaState{store: captcha.NewStore(), tests: captcha.NewTestSource()}
		st.asks = captcha.NewAskSource()
		// A client waiting on a captcha should not wait for the next tick
		// as well.
		st.asks.Changed = func() { a.spawn(func() { a.pollCaptchasOnce(st) }) }
		st.solvers = a.captchaSolvers
		st.desk = &captcha.Desk{
			Asks:     st.asks,
			Solvers:  func() []captcha.NamedSolver { return st.solvers() },
			Watched:  a.captchaWatched,
			Patience: a.solverPatience,
			Solved:   func(c captcha.Challenge) { a.settleCaptcha(c, "solved") },
		}
		st.paid.path = filepath.Join(a.DataDir, paidLedgerFile)
		captchaReg[a] = st
	}
	return st
}

// ensureCaptchaPoller starts the poll loop once per App. It is called from
// dispatchLocked, which runs at start-up and on nearly every task change, and
// is cheap after the first call.
func (a *App) ensureCaptchaPoller() {
	st := a.captchaStateFor()
	st.startOnce.Do(func() { a.spawn(a.captchaPollLoop) })
}

// captchaPollLoop runs until a.ctx is done.
func (a *App) captchaPollLoop() {
	st := a.captchaStateFor()
	tick := time.NewTicker(captchaPollInterval)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
			a.pollCaptchasOnce(st)
		}
	}
}

// pollCaptchasOnce lists, syncs and publishes the pending challenges once and
// returns the resulting snapshot.
func (a *App) pollCaptchasOnce(st *captchaState) []captcha.Challenge {
	st.pollMu.Lock()
	defer st.pollMu.Unlock()

	added, changed, removed := st.store.Sync(slices.Concat(st.tests.List(), st.asks.List()))
	for _, c := range added {
		a.Hub.Broadcast("captcha", c)
		// Fired on arrival only, or a script would be notified every two
		// seconds while the challenge waits.
		a.fireCaptchaPending(c)
		// The desk that asked for an own client's captcha has put it to the
		// solvers already.
		if !captcha.IsAsked(c.ID) && (!captcha.IsTest(c.ID) || st.tests.ForSolvers(c.ID)) {
			a.spawn(func() { a.trySolveCaptchaAutomatically(c) })
		}
	}
	for _, c := range changed {
		a.Hub.Broadcast("captcha", c)
	}
	if len(added) > 0 {
		a.markCaptchaTasks(added)
	}
	for _, c := range removed {
		reason := "resolved"
		if !c.ExpiresAt.IsZero() && time.Now().After(c.ExpiresAt) {
			reason = "timedOut"
		}
		a.settleCaptcha(c, reason)
	}
	current := st.store.List()
	// Only a change is published, or every tick would rebroadcast the count.
	if len(added) > 0 || len(removed) > 0 {
		a.setActivityGauge(ActivityCaptcha, len(current))
	}
	return current
}

// markCaptchaTasks sets core.ReasonCaptcha on every task a new challenge names
// and publishes only the tasks that changed. A challenge without a TaskID has
// nothing to mark.
func (a *App) markCaptchaTasks(added []captcha.Challenge) {
	a.mu.Lock()
	var copies []taskCopy
	for _, c := range added {
		if c.TaskID == "" {
			continue
		}
		t := a.tasks[c.TaskID]
		if t == nil || t.Reason == core.ReasonCaptcha {
			continue
		}
		t.Reason = core.ReasonCaptcha
		copies = append(copies, a.copyLocked(t))
	}
	a.mu.Unlock()
	if len(copies) > 0 {
		a.publishTasks(copies)
	}
}

// settleCaptcha ends one challenge for reason, see endCaptcha.
func (a *App) settleCaptcha(c captcha.Challenge, reason string) {
	a.endCaptcha(c, CaptchaResolution{Reason: reason})
}

// endCaptcha ends one challenge: it removes it from the store (idempotent),
// clears the task's Reason if it is still core.ReasonCaptcha, gives the queue a
// pass when the task was held there for the challenge, and broadcasts end with
// c's id, task and host filled in. It is called both right after an answer or
// abort and when the poll finds the challenge gone.
func (a *App) endCaptcha(c captcha.Challenge, end CaptchaResolution) {
	st := a.captchaStateFor()
	st.store.Remove(c.ID)
	st.unanswerableMu.Lock()
	delete(st.unanswerable, c.ID)
	st.unanswerableMu.Unlock()

	a.mu.Lock()
	var pub *taskCopy
	if c.TaskID != "" {
		// Any other reason set meanwhile is the newer fact and is kept, and so
		// is a failure on this very captcha, which can land just before it.
		if t := a.tasks[c.TaskID]; t != nil && t.Reason == core.ReasonCaptcha && t.Status != core.StatusError {
			t.Reason = core.ReasonUnknown
			cp := a.copyLocked(t)
			pub = &cp
		}
		if t := a.tasks[c.TaskID]; t != nil && t.Status == core.StatusQueued && t.Waiting == core.WaitingCaptcha {
			a.dispatchLocked()
		}
	}
	a.mu.Unlock()
	if pub != nil {
		a.publish(pub)
	}
	end.ID, end.TaskID, end.Host, end.TestCaptcha = c.ID, c.TaskID, c.Host, c.Test
	a.Hub.Broadcast("captchaResolved", end)
}

// CaptchaResolution is broadcast as "captchaResolved" when a challenge ends.
type CaptchaResolution struct {
	ID     string `json:"id"`
	TaskID string `json:"taskId,omitempty"`
	Host   string `json:"host"`
	// Reason is "solved" (answered in time), "expired" (answered too late),
	// "aborted", "timedOut" (gone after its ExpiresAt) or "resolved" (gone for
	// a reason this session cannot tell).
	Reason string `json:"reason"`
	// Test is how a test captcha's answer compared, set when one was solved.
	Test *TestCaptchaResult `json:"test,omitempty"`
	// TestCaptcha marks the end of a test captcha however it ended, so a
	// timeout does not read as a download left stuck.
	TestCaptcha bool `json:"testCaptcha,omitempty"`
}

// TestCaptchaResult is how an answer to a test captcha compares with the text
// drawn in it.
type TestCaptchaResult struct {
	Correct bool `json:"correct"`
	// Want is the text drawn in the picture.
	Want string `json:"want"`
	// Given is the answer as it arrived, without the spaces around it.
	Given string `json:"given"`
	// Solver is the captcha account that answered, by its catalogue label,
	// and empty when a person did.
	Solver string `json:"solver,omitempty"`
	// Widget marks a widget on its vendor's test key, which any token
	// answers. Want is the vendor's name then.
	Widget bool `json:"widget,omitempty"`
}

// ErrNoCaptchaAccount refuses a test for the captcha accounts while none of
// them could take it: none is enabled with a key, or the account is switched
// off.
var ErrNoCaptchaAccount = errors.New("no captcha account is enabled with a key")

// CreateTestCaptcha puts up a test captcha of kind (see captcha.TestSource.New)
// and publishes it at once, the way the poll publishes one a client asked: to the
// windows, the phone app and the event targets. solvers lets the paid solvers
// take it too, which they bill.
func (a *App) CreateTestCaptcha(kind string, solvers bool) (captcha.Challenge, error) {
	if solvers && len(a.captchaSolvers()) == 0 {
		return captcha.Challenge{}, ErrNoCaptchaAccount
	}
	st := a.captchaStateFor()
	c, err := st.tests.New(kind, solvers)
	if err != nil {
		return captcha.Challenge{}, err
	}
	a.ensureCaptchaPoller()
	a.pollCaptchasOnce(st)
	return c, nil
}

// CaptchaChallenges lists the challenges this session knows about. It reads
// the cache only, so a page load never waits on a source.
func (a *App) CaptchaChallenges() []captcha.Challenge {
	a.ensureCaptchaPoller()
	return a.captchaStateFor().store.List()
}

// CaptchaSeen records a reader of the captcha list that holds no socket, such
// as the phone app, as watching for the kinds it can answer, so the paid
// solvers wait only for those; nil stands for every kind. A name that is no
// kind a person answers is dropped, so a reader cannot grow the hub's table.
// A reader that runs a Turnstile names captchaWatchTurnstile as well.
func (a *App) CaptchaSeen(kinds []string) {
	if kinds == nil {
		a.Hub.Seen("captcha")
		return
	}
	for _, k := range kinds {
		switch kind := captcha.Kind(k); kind {
		case captcha.KindImage, captcha.KindClick, captcha.KindWidget, captchaWatchTurnstile:
			a.Hub.Seen(captchaWatchKey(kind))
		}
	}
}

// captchaWatchTurnstile is what a reader lists besides the widget kind when it
// runs a Cloudflare Turnstile too. Every Turnstile key runs only on the
// hostnames its owner lists, which the phone app's page can claim and a
// browser tab on this instance cannot, and an app that lists only the widget
// kind cannot run one either.
const captchaWatchTurnstile captcha.Kind = "turnstile"

// captchaWatchKey is the hub kind a reader that answers only some kinds of
// challenge is seen under.
func captchaWatchKey(k captcha.Kind) string { return "captcha:" + string(k) }

// CaptchaViewer is a way of watching the captcha prompt. A report that a
// challenge will not load takes one of them out of the count for it.
type CaptchaViewer string

const (
	// CaptchaWindow is a web interface tab or the desktop app's window,
	// watching over a socket.
	CaptchaWindow CaptchaViewer = "window"
	// CaptchaPhone is the phone app, watching by reading the list for the
	// kinds it answers (CaptchaSeen).
	CaptchaPhone CaptchaViewer = "phone"
)

// ReportCaptchaUnanswerable records that a viewer of the kind by could not load
// challenge id, such as a widget whose site key refuses this instance's
// address, so those viewers stop holding the paid solvers back for it. It
// reports false for a challenge that is no longer pending.
//
// The report names no single viewer: the desktop app's window watches through
// the shell's own hub connection, not the page's socket, and the phone app is
// only seen by its reads. So one window that cannot load it releases the
// solvers for every window, and a second one that could still races them to
// the answer.
func (a *App) ReportCaptchaUnanswerable(id string, by CaptchaViewer) bool {
	st := a.captchaStateFor()
	st.unanswerableMu.Lock()
	defer st.unanswerableMu.Unlock()
	// Checked under the lock settleCaptcha deletes under, so a challenge
	// that settles meanwhile does not leave its id behind.
	if !a.captchaPending(id) {
		return false
	}
	if st.unanswerable == nil {
		st.unanswerable = map[string]map[CaptchaViewer]bool{}
	}
	if st.unanswerable[id] == nil {
		st.unanswerable[id] = map[CaptchaViewer]bool{}
	}
	st.unanswerable[id][by] = true
	return true
}

// WithdrawCaptchaUnanswerable takes back ReportCaptchaUnanswerable once the
// viewer has loaded the challenge after all, so those viewers hold the solvers
// back again. A solver already at work on it carries on: the provider may bill
// the task whatever happens, and the client takes whichever answer reaches it
// first.
func (a *App) WithdrawCaptchaUnanswerable(id string, by CaptchaViewer) {
	st := a.captchaStateFor()
	st.unanswerableMu.Lock()
	defer st.unanswerableMu.Unlock()
	delete(st.unanswerable[id], by)
	if len(st.unanswerable[id]) == 0 {
		delete(st.unanswerable, id)
	}
}

// CaptchaUnanswerable reports whether a viewer of the kind by said it cannot
// load id and has not taken that back.
func (a *App) CaptchaUnanswerable(id string, by CaptchaViewer) bool {
	st := a.captchaStateFor()
	st.unanswerableMu.Lock()
	defer st.unanswerableMu.Unlock()
	return st.unanswerable[id][by]
}

// RefreshCaptchas polls right away instead of waiting for the next tick.
func (a *App) RefreshCaptchas(_ context.Context) []captcha.Challenge {
	a.ensureCaptchaPoller()
	return a.pollCaptchasOnce(a.captchaStateFor())
}

// CaptchaAnswer is what became of an answer.
type CaptchaAnswer struct {
	// StillValid is whether the challenge was still live, which callers trust
	// over any client-side countdown.
	StillValid bool `json:"stillValid"`
	// Test is set for a test captcha answered in time.
	Test *TestCaptchaResult `json:"test,omitempty"`
}

// AnswerCaptcha submits text as a person's solution to id.
func (a *App) AnswerCaptcha(id, text string) CaptchaAnswer {
	return a.answerCaptcha(id, text, "")
}

// answerCaptcha submits text as the solution to id. solver is the captcha
// account it came from, empty for a person, and is only reported for a test
// captcha.
func (a *App) answerCaptcha(id, text, solver string) CaptchaAnswer {
	st := a.captchaStateFor()
	ch, known := st.store.Get(id)

	if captcha.IsTest(id) {
		want, correct, live := st.tests.Check(id, text)
		if !live {
			if known {
				a.settleCaptcha(ch, "expired")
			}
			return CaptchaAnswer{}
		}
		res := &TestCaptchaResult{Correct: correct, Want: want, Given: strings.TrimSpace(text), Solver: solver,
			Widget: known && ch.Kind == captcha.KindWidget}
		if known {
			a.endCaptcha(ch, CaptchaResolution{Reason: "solved", Test: res})
		}
		return CaptchaAnswer{StillValid: true, Test: res}
	}
	live := st.asks.Answer(id, text)
	if known {
		reason := "expired"
		if live {
			reason = "solved"
		}
		a.settleCaptcha(ch, reason)
	}
	return CaptchaAnswer{StillValid: live}
}

// AbortCaptcha tells the client waiting on id that the user declined to
// answer it.
func (a *App) AbortCaptcha(id string) {
	st := a.captchaStateFor()
	ch, known := st.store.Get(id)
	if captcha.IsTest(id) {
		st.tests.Abort(id)
	} else {
		st.asks.Abort(id)
	}
	if known {
		a.settleCaptcha(ch, "aborted")
	}
}

// captchaWaitingLocked reports whether taskID is blocked on a known captcha.
// Caller holds a.mu; the store has its own lock, so this cannot deadlock.
func (a *App) captchaWaitingLocked(taskID string) bool {
	_, ok := a.captchaStateFor().store.ByTask(taskID)
	return ok
}
