package ownlogin

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
)

// codeHoster signs a login in only with code and keeps its tokens until
// ended is set.
type codeHoster struct {
	code   string
	logins int
	ended  bool
}

var errTokenGone = errors.New("token gone")

func (h *codeHoster) signer(age time.Duration) Signer {
	return Signer{
		Login: func(_ context.Context, _, _, code string) (string, Account, error) {
			h.logins++
			switch {
			case code == "":
				return "", Account{}, &LoginError{Msg: "code needed", Err: ErrNeedsCode}
			case code != h.code:
				return "", Account{}, &LoginError{Msg: "code wrong", Err: ErrWrongCode}
			}
			return "token", Account{Premium: true}, nil
		},
		Account: func(context.Context, string) (Account, error) {
			if h.ended {
				return Account{}, errTokenGone
			}
			return Account{Premium: true}, nil
		},
		Reason:  func(error) core.Reason { return core.ReasonAuth },
		Expired: func(err error) bool { return errors.Is(err, errTokenGone) },
		Age:     age,
		None:    errors.New("no login"),
	}
}

func TestASessionOpenedWithACodeIsKeptPastTheAgeOfAPasswordSession(t *testing.T) {
	h := &codeHoster{code: "111222"}
	l := NewLogin(h.signer(time.Nanosecond))
	l.SetLogin("user", "pass")
	if st := l.SignIn(context.Background(), "111222"); st.Refused {
		t.Fatalf("signing in with the code reads as %+v", st)
	}

	time.Sleep(time.Millisecond)
	s, err := l.Session(context.Background(), true)

	if err != nil || s.Token != "token" {
		t.Errorf("Session = %+v, %v; want the token the code opened", s, err)
	}
	if h.logins != 1 {
		t.Errorf("signed in %d times, want once: a session opened with a code cannot be opened again without one", h.logins)
	}
}

func TestAnEndedCodeSessionWaitsForANewCode(t *testing.T) {
	h := &codeHoster{code: "111222"}
	l := NewLogin(h.signer(0))
	l.SetLogin("user", "pass")
	l.SignIn(context.Background(), "111222")

	h.ended = true
	_, err := l.Session(context.Background(), false)
	_, again := l.Session(context.Background(), false)

	if !errors.Is(err, ErrNewCode) || !errors.Is(again, ErrNewCode) {
		t.Errorf("Session after the end = %v, then %v; want both asking for a new code", err, again)
	}
	if st := l.Status(); st.Code != CodeEnded || l.Ready() {
		t.Errorf("the login reads as %+v, ready %v; want it waiting for a new code", st, l.Ready())
	}
	if h.logins != 1 {
		t.Errorf("signed in %d times, want once", h.logins)
	}

	h.ended = false
	if st := l.SignIn(context.Background(), "111222"); st.Code != "" || !l.Ready() {
		t.Errorf("a new code leaves the login as %+v", st)
	}
}

func TestAChangedLoginForgetsTheCodeItWaitedFor(t *testing.T) {
	h := &codeHoster{code: "111222"}
	l := NewLogin(h.signer(0))
	l.SetLogin("user", "pass")
	l.Check(context.Background())

	l.SetLogin("user", "other")

	if st := l.Status(); st.Code != "" || st.Checked {
		t.Errorf("a changed login kept %+v", st)
	}
}

func TestASessionOpenedWithACodeIsHandedOnToBeKept(t *testing.T) {
	h := &codeHoster{code: "111222"}
	l := NewLogin(h.signer(0))
	var kept []string
	l.Saved = func(user, pass, token string) { kept = append(kept, user+"/"+pass+"/"+token) }
	l.SetLogin("user", "pass")

	l.SignIn(context.Background(), "111222")
	h.ended = true
	l.Check(context.Background())

	if want := []string{"user/pass/token", "user/pass/"}; !slices.Equal(kept, want) {
		t.Errorf("Saved heard %q, want the token once opened and nothing once the hoster ended it", kept)
	}
}

func TestAResumedSessionIsUsedWithoutSigningIn(t *testing.T) {
	h := &codeHoster{code: "111222"}
	l := NewLogin(h.signer(time.Nanosecond))
	l.SetLogin("user", "pass")

	l.RestoreSession("token")
	st := l.Check(context.Background())

	if !st.Checked || st.Refused || !st.Premium || !l.Ready() {
		t.Errorf("a resumed session reads as %+v, want the premium login", st)
	}
	if h.logins != 0 {
		t.Errorf("signed in %d times, want none: the kept session still works", h.logins)
	}
}

func TestAResumedSessionTheHosterRejectedAsksForANewCode(t *testing.T) {
	h := &codeHoster{code: "111222", ended: true}
	l := NewLogin(h.signer(0))
	var kept []string
	l.Saved = func(_, _, token string) { kept = append(kept, token) }
	l.SetLogin("user", "pass")

	l.RestoreSession("token")
	st := l.Check(context.Background())

	if st.Code != CodeEnded || h.logins != 0 {
		t.Errorf("a rejected kept session reads as %+v after %d sign-ins, want a new code asked for and no sign-in", st, h.logins)
	}
	if !slices.Equal(kept, []string{""}) {
		t.Errorf("Saved heard %q, want the rejected token dropped", kept)
	}
}

func TestARefusalWaitingForAMailedLinkKeepsWhichOneInTheStatus(t *testing.T) {
	for _, refusal := range []*LoginError{{Msg: "activate first", Activate: true, CodeMayHelp: true}, {Msg: "confirm the address", NewAddress: true}} {
		s := (&codeHoster{}).signer(0)
		s.Login = func(context.Context, string, string, string) (string, Account, error) { return "", Account{}, refusal }
		l := NewLogin(s)
		l.SetLogin("user", "pass")

		st := l.Check(context.Background())

		if !st.Refused || st.Activate != refusal.Activate || st.NewAddress != refusal.NewAddress || st.CodeMayHelp != refusal.CodeMayHelp {
			t.Errorf("refused with %+v, the login reads as %+v", refusal, st)
		}
	}
}

// A download refused for the daily limit spent what the last reading listed.
// The row says none is left until the next reading names a figure of its own.
func TestANotedResetShowsNoneLeftUntilTheNextReading(t *testing.T) {
	left := int64(50 << 30)
	l := NewLogin(Signer{
		Login: func(context.Context, string, string, string) (string, Account, error) {
			return "token", Account{Premium: true, TrafficLeft: left, TrafficKnown: true}, nil
		},
		Account: func(context.Context, string) (Account, error) {
			return Account{Premium: true, TrafficLeft: left, TrafficKnown: true}, nil
		},
		Reason:  func(error) core.Reason { return core.ReasonAuth },
		Expired: func(error) bool { return false },
		None:    errors.New("no login"),
	})
	l.SetLogin("user", "pass")
	if st := l.Check(context.Background()); st.TrafficLeft != left {
		t.Fatalf("the reading left %d bytes, want %d", st.TrafficLeft, left)
	}

	reset := time.Now().Add(8 * time.Hour)
	l.NoteReset(reset)

	st := l.Status()
	if !st.QuotaReset.Equal(reset) || !st.TrafficKnown || st.TrafficLeft != 0 {
		t.Errorf("after the refusal the status reads %d bytes left, known %v, reset %s; want none left until %s",
			st.TrafficLeft, st.TrafficKnown, st.QuotaReset, reset)
	}

	left = 80 << 20
	st = l.Check(context.Background())
	if st.TrafficLeft != left || !st.QuotaReset.Equal(reset) {
		t.Errorf("the next reading shows %d bytes until %s, want its own %d bytes until %s", st.TrafficLeft, st.QuotaReset, left, reset)
	}
}

func TestALookReadsAPlanBoughtMeanwhileWithTheSessionAtHand(t *testing.T) {
	logins, premium := 0, false
	l := NewLogin(Signer{
		Login: func(context.Context, string, string, string) (string, Account, error) {
			logins++
			return "token", Account{}, nil
		},
		Account: func(context.Context, string) (Account, error) { return Account{Premium: premium}, nil },
		Expired: func(error) bool { return false },
	})
	l.SetLogin("user", "pass")
	l.Look(context.Background())
	if logins != 0 {
		t.Fatal("a look signed in")
	}
	l.Check(context.Background())
	told := 0
	l.Checked = func() { told++ }

	l.Look(context.Background())
	premium = true
	l.Look(context.Background())

	if !l.Ready() || told != 1 {
		t.Errorf("ready %v, told %d times; want a login with premium, told once", l.Ready(), told)
	}
	if logins != 1 {
		t.Errorf("signed in %d times, want only the check to", logins)
	}
}
