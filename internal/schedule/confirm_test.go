package schedule

import (
	"slices"
	"testing"
	"time"
)

func confirmAt(clock string, days ...time.Weekday) Entry {
	return Entry{Days: days, Start: clock, Action: ActionConfirm}
}

func TestConfirmRowIsAMomentWithoutAnEnd(t *testing.T) {
	if err := confirmAt("02:00", time.Monday).Validate(); err != nil {
		t.Errorf("Validate() = %v, want a confirm row with only a start accepted", err)
	}
	withEnd := confirmAt("02:00", time.Monday)
	withEnd.End = "02:00"
	if err := withEnd.Validate(); err != nil {
		t.Errorf("Validate() = %v, want an end on a confirm row ignored", err)
	}
	if err := confirmAt("", time.Monday).Validate(); err == nil {
		t.Error("Validate() accepted a confirm row without a time")
	}
	if err := confirmAt("02:00").Validate(); err == nil {
		t.Error("Validate() accepted a confirm row without a weekday")
	}
}

func TestConfirmRowLeavesTheQueueStateAlone(t *testing.T) {
	s := Compile([]Entry{confirmAt("02:00", everyDay()...)})
	base := State{Limit: 5000}
	for _, at := range []time.Time{ts(2, 1, 59), ts(2, 2, 0), ts(2, 2, 1)} {
		if got := s.At(at, base); got != base {
			t.Errorf("At(%s) = %+v, want the base", at.Format("15:04"), got)
		}
	}
	if next, ok := s.Next(ts(2, 1, 0), base); ok {
		t.Errorf("Next = %s, want no state change from a confirm row", next)
	}
}

func TestConfirmsBetweenListsEachMomentOnce(t *testing.T) {
	s := Compile([]Entry{
		confirmAt("02:00", everyDay()...),
		{Days: everyDay(), Start: "01:00", End: "03:00", Action: ActionPause},
	})
	got := s.ConfirmsBetween(ts(2, 2, 0), ts(4, 2, 0))
	want := []time.Time{ts(3, 2, 0), ts(4, 2, 0)}
	if !slices.Equal(got, want) {
		t.Errorf("ConfirmsBetween = %v, want %v: the start is excluded and the end included", got, want)
	}
}

func TestConfirmsBetweenKeepsToTheTickedDays(t *testing.T) {
	s := Compile([]Entry{confirmAt("02:00", time.Wednesday)})
	got := s.ConfirmsBetween(ts(2, 0, 0), ts(8, 23, 0))
	if want := []time.Time{ts(4, 2, 0)}; !slices.Equal(got, want) {
		t.Errorf("ConfirmsBetween = %v, want only Wednesday %v", got, want)
	}
}

func TestNextConfirm(t *testing.T) {
	s := Compile([]Entry{confirmAt("02:00", time.Monday)})
	if got, ok := s.NextConfirm(ts(2, 2, 0)); !ok || !got.Equal(ts(9, 2, 0)) {
		t.Errorf("NextConfirm = %s, %v, want a week later", got, ok)
	}
	if _, ok := Compile(nil).NextConfirm(ts(2, 2, 0)); ok {
		t.Error("NextConfirm found a moment in an empty timetable")
	}
}

func TestConfirmInTheSkippedHourDoesNotRunThatDay(t *testing.T) {
	berlin := mustLoad(t, "Europe/Berlin")
	s := Compile([]Entry{confirmAt("02:30", everyDay()...)})
	from := time.Date(2026, time.March, 28, 12, 0, 0, 0, berlin)
	got := s.ConfirmsBetween(from, from.Add(48*time.Hour))
	want := []time.Time{time.Date(2026, time.March, 30, 2, 30, 0, 0, berlin)}
	if !slices.Equal(got, want) {
		t.Errorf("ConfirmsBetween = %v, want only Monday's %v", got, want)
	}
}

func TestConfirmInTheRepeatedHourRunsOnce(t *testing.T) {
	berlin := mustLoad(t, "Europe/Berlin")
	s := Compile([]Entry{confirmAt("02:30", time.Sunday)})
	from := time.Date(2026, time.October, 25, 0, 0, 0, 0, berlin)
	if got := s.ConfirmsBetween(from, from.Add(6*time.Hour)); len(got) != 1 {
		t.Errorf("ConfirmsBetween = %v, want one moment on the day the clocks go back", got)
	}
}

func newConfirmRunner(t *testing.T, clock *fakeClock, sp Suspension) (*Runner, chan struct{}) {
	t.Helper()
	confirmed := make(chan struct{}, 8)
	r, err := NewRunner(Options{
		Entries:    []Entry{confirmAt("02:00", everyDay()...)},
		Apply:      func(State) {},
		Confirm:    func() { confirmed <- struct{}{} },
		Suspension: sp,
		Clock:      clock,
	})
	if err != nil {
		t.Fatalf("NewRunner: %v", err)
	}
	r.Start()
	t.Cleanup(func() { r.Close() })
	return r, confirmed
}

func TestRunnerConfirmsAtTheSetTime(t *testing.T) {
	clock := newFakeClock(ts(2, 1, 59).Add(30 * time.Second))
	r, confirmed := newConfirmRunner(t, clock, Suspension{})

	if got := clock.waited(t); got != 30*time.Second {
		t.Errorf("waited %s, want 30s until the confirm at 02:00", got)
	}
	clock.advance(ts(2, 2, 0))
	clock.waited(t)
	r.Close()
	if n := len(confirmed); n != 1 {
		t.Errorf("confirmed %d times, want once", n)
	}
}

func TestRunnerLeavesAMomentBeforeItStarted(t *testing.T) {
	clock := newFakeClock(ts(2, 2, 10))
	r, confirmed := newConfirmRunner(t, clock, Suspension{})
	clock.waited(t)
	clock.advance(ts(2, 2, 11))
	clock.waited(t)
	r.Close()
	if n := len(confirmed); n != 0 {
		t.Errorf("confirmed %d times, want none for a time that passed before the start", n)
	}
}

func TestRunnerConfirmsLateAfterSleepingThroughTheMoment(t *testing.T) {
	clock := newFakeClock(ts(2, 1, 59))
	r, confirmed := newConfirmRunner(t, clock, Suspension{})
	clock.waited(t)
	clock.advance(ts(2, 2, 40))
	clock.waited(t)
	r.Close()
	if n := len(confirmed); n != 1 {
		t.Errorf("confirmed %d times, want once on waking past 02:00", n)
	}
}

func TestRunnerSkipsAConfirmWhileSuspended(t *testing.T) {
	clock := newFakeClock(ts(2, 1, 59))
	r, confirmed := newConfirmRunner(t, clock, Suspension{On: true, Until: ts(2, 3, 0)})
	clock.waited(t)
	clock.advance(ts(2, 2, 0))
	clock.waited(t)
	r.Close()
	if n := len(confirmed); n != 0 {
		t.Errorf("confirmed %d times, want none while the timetable is set aside", n)
	}
}

func TestActionsOffersEveryActionARowCanCarry(t *testing.T) {
	for _, a := range Actions() {
		e := Entry{Days: everyDay(), Start: "22:00", End: "06:00", Action: a}
		if err := e.Validate(); err != nil {
			t.Errorf("Actions() offers %q, which Validate refuses: %v", a, err)
		}
	}
	for _, a := range []Action{ActionPause, ActionResume, ActionLimit, ActionQuiet, ActionConfirm} {
		if !slices.Contains(Actions(), a) {
			t.Errorf("Actions() leaves out %q, so no menu can offer it", a)
		}
	}
}
