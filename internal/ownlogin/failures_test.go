package ownlogin

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

var (
	errUnreadable = errors.New("hoster: the answer does not read")
	errOutage     = errors.New("hoster: the API is having trouble")
	errGone       = errors.New("hoster: the file is gone")
	errNone       = errors.New("hoster: no login is stored")
)

// reasonOf is a hoster's reading of the errors above.
func reasonOf(err error) core.Reason {
	var refused *LoginError
	switch {
	case errors.Is(err, errOutage):
		return core.ReasonUnavailable
	case errors.Is(err, errGone):
		return core.ReasonGone
	case errors.As(err, &refused), errors.Is(err, errNone):
		return core.ReasonAuth
	}
	return core.ReasonUnknown
}

// signer signs in with whatever answer() returns at the time.
type signer struct {
	mu  sync.Mutex
	err error
}

func (s *signer) set(err error) {
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
}

func (s *signer) login(context.Context, string, string, string) (string, Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return "", Account{}, s.err
	}
	return "", Account{Premium: true}, nil
}

func newTestLogin(s *signer) *Login {
	l := NewLogin(Signer{Login: s.login, Reason: reasonOf, None: errNone})
	l.SetLogin("john@example.com", "hunter2")
	return l
}

func TestAWrongPasswordIsARefusal(t *testing.T) {
	l := newTestLogin(&signer{err: &LoginError{Msg: "hoster: check the email address and password"}})
	if st := l.Check(context.Background()); !st.Refused || l.Ready() {
		t.Errorf("status = %+v, ready = %v, want a refusal out of routing", st, l.Ready())
	}
}

func TestAHosterOutOfReachKeepsTheLoginReady(t *testing.T) {
	down := &url.Error{Op: "Post", URL: "https://hoster.example/api", Err: errors.New("connection refused")}
	l := newTestLogin(&signer{err: down})
	if st := l.Check(context.Background()); st.Refused || !l.Ready() {
		t.Errorf("status = %+v, want the login kept for when the hoster is back", st)
	}
}

func TestTheEndOfABenchIsTold(t *testing.T) {
	l := newTestLogin(&signer{})
	ready := make(chan bool, 4)
	l.Checked = func() { ready <- l.Ready() }

	l.Bench(20 * time.Millisecond)

	for _, want := range []bool{false, true} {
		select {
		case got := <-ready:
			if got != want {
				t.Fatalf("told that ready is %v, want %v", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("never told that ready is %v", want)
		}
	}
}

func TestABenchOfALoginChangedSinceIsNotTold(t *testing.T) {
	l := newTestLogin(&signer{})
	var told atomic.Int32
	l.Checked = func() { told.Add(1) }

	l.Bench(20 * time.Millisecond)
	l.SetLogin("jane@example.com", "hunter3")
	time.Sleep(100 * time.Millisecond)

	if n := told.Load(); n != 1 {
		t.Errorf("told %d times, want once for the start of the bench", n)
	}
}

func TestALoginThatWorksOnACheckIsPremium(t *testing.T) {
	s := &signer{err: errUnreadable}
	l := newTestLogin(s)
	l.Check(context.Background())
	s.set(nil)
	if st := l.Check(context.Background()); !st.Premium || !l.Ready() {
		t.Errorf("status = %+v, want the premium login ready", st)
	}
}

// recorder keeps the updates of a run.
type recorder struct {
	mu  sync.Mutex
	ups []core.Update
	end chan core.Update
}

func newRecorder() *recorder { return &recorder{end: make(chan core.Update, 8)} }

func (r *recorder) add(_ string, u core.Update) {
	r.mu.Lock()
	r.ups = append(r.ups, u)
	r.mu.Unlock()
	if u.Status == core.StatusError {
		r.end <- u
	}
}

func (r *recorder) failure(t *testing.T) core.Update {
	t.Helper()
	select {
	case u := <-r.end:
		return u
	case <-time.After(5 * time.Second):
		t.Fatal("the download never ended")
		return core.Update{}
	}
}

// handEngine hears every link handed to it.
type handEngine struct {
	idleEngine
	got chan string
}

func (e handEngine) Handover(taskID, _ string, _ int, _ func(context.Context) (string, error)) {
	e.got <- taskID
}

// failingTasks runs downloads on l whose unlock fails with whatever next
// returns, counting the unlocks.
func failingTasks(l *Login, rec *recorder, eng Downloader, next func() error) (*Tasks, *atomic.Int32) {
	unlocks := new(atomic.Int32)
	tasks := NewTasks(l, eng, rec.add, Config{
		Name: "Hoster",
		Unlock: func(context.Context, string, string, func(time.Duration) error) (string, int64, error) {
			unlocks.Add(1)
			if err := next(); err != nil {
				return "", 0, err
			}
			return "https://dl.hoster.example/file", 1 << 30, nil
		},
	})
	return tasks, unlocks
}

func TestADownloadTheClientCannotReadFailsWithoutAHandover(t *testing.T) {
	l := newTestLogin(&signer{})
	rec := newRecorder()
	tasks, _ := failingTasks(l, rec, idleEngine{}, func() error { return errors.New("hoster: the download was answered without a link") })
	t.Cleanup(func() { tasks.Remove("t1", false) })

	tasks.Download("t1", "https://hoster.example/file/1", nil, 4)
	if u := rec.failure(t); u.Unsupported || u.Reason != core.ReasonUnknown {
		t.Errorf("update = %+v, want a plain failure", u)
	}
}

func TestRepeatedOutagesEachFailTheirDownload(t *testing.T) {
	l := newTestLogin(&signer{})
	rec := newRecorder()
	tasks, _ := failingTasks(l, rec, idleEngine{}, func() error { return errOutage })
	t.Cleanup(func() { tasks.Remove("t1", false) })

	for range 4 {
		tasks.Download("t1", "https://hoster.example/file/1", nil, 4)
		if u := rec.failure(t); u.Unsupported || u.Reason != core.ReasonUnavailable {
			t.Fatalf("update = %+v, want the outage reported", u)
		}
	}
	if !l.Ready() {
		t.Error("outages took the login out of routing")
	}
}

func TestAFileGoneSaysNothingAgainstTheLogin(t *testing.T) {
	l := newTestLogin(&signer{})
	rec := newRecorder()
	tasks, _ := failingTasks(l, rec, idleEngine{}, func() error { return errGone })
	t.Cleanup(func() { tasks.Remove("t1", false) })

	for range 4 {
		tasks.Download("t1", "https://hoster.example/file/1", nil, 4)
		if u := rec.failure(t); u.Unsupported || u.Reason != core.ReasonGone {
			t.Fatalf("update = %+v, want the file reported gone", u)
		}
	}
	if !l.Ready() {
		t.Error("a file that is gone took the login out of routing")
	}
}
