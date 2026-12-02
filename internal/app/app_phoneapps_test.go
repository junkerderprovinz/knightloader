package app

import (
	"testing"
	"time"
)

func TestAnAppOlderThanTheMinimumIsToldToUpdate(t *testing.T) {
	for _, tc := range []struct {
		version, want string
	}{
		{"", MinPhoneApp},
		{"2.3.3", MinPhoneApp},
		{"2.9.10", MinPhoneApp},
		{MinPhoneApp, ""},
		{"3.0.1", ""},
		{"3.10.0", ""},
		{"10.0.0", ""},
	} {
		if got := AppUpdate(tc.version); got != tc.want {
			t.Errorf("AppUpdate(%q) = %q, want %q", tc.version, got, tc.want)
		}
	}
}

func TestEveryCallKeepsWhatTheAppLastSaid(t *testing.T) {
	a := newQueueApp(t)

	a.NoteAppCall("phone-1", "2.9.10", false)
	a.NoteAppCall("phone-1", "3.0.0", true)
	got, ok := a.AppSeen("phone-1")
	if !ok || got.Version != "3.0.0" || !got.Turnstile || time.Since(got.At) > time.Minute {
		t.Errorf("AppSeen = %+v, %v; want the last call's version and its Turnstile", got, ok)
	}
	if _, ok := a.AppSeen("phone-2"); ok {
		t.Error("an app that never called is seen")
	}
}

func TestOnlyARecentAppThatRunsTurnstileCounts(t *testing.T) {
	a := newQueueApp(t)
	if a.TurnstileAppSeen(15 * time.Minute) {
		t.Fatal("a Turnstile app is seen before any app called")
	}

	a.NoteAppCall("old-phone", "", false)
	if a.TurnstileAppSeen(15 * time.Minute) {
		t.Error("an app that cannot run a Turnstile counts")
	}

	a.NoteAppCall("phone", "3.0.0", true)
	if !a.TurnstileAppSeen(15 * time.Minute) {
		t.Error("an app that runs Turnstile and just called does not count")
	}
	if a.TurnstileAppSeen(0) {
		t.Error("a call from before the window counts")
	}
}
