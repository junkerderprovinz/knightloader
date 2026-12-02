package keep2share

import (
	"testing"
	"time"
)

const gb = 1_000_000_000

var refill = time.Date(2026, 12, 1, 5, 59, 59, 0, time.UTC)

func reading(left int64, reset time.Time) Account {
	return Account{Premium: true, TrafficKnown: true, TrafficLeft: left, QuotaReset: reset}
}

// fresh is when a reading counting down to reset is taken a minute after the
// refill before it.
func fresh(reset time.Time) time.Time { return reset.Add(-24*time.Hour + time.Minute) }

// noon is when a reading counting down to reset is taken half a day before it.
func noon(reset time.Time) time.Time { return reset.Add(-12 * time.Hour) }

// A first reading in the middle of a day says what is left, not how much the
// day had, so no bar is drawn from it.
func TestAMidDayFirstReadingLearnsNoTotal(t *testing.T) {
	al := Allowance{}.learn(reading(12*gb, refill), noon(refill))
	if al.Total() != 0 {
		t.Errorf("learned %d from a mid-day reading, want nothing", al.Total())
	}
	if got := al.withTotal(reading(12*gb, refill)); got.TrafficMax != 0 {
		t.Errorf("the account got a total of %d with nothing learned", got.TrafficMax)
	}
}

// The first reading after a refill is the day's allowance; later readings of
// the same day only go down and are drawn against it.
func TestTheReadingAfterARefillIsTheDaysAllowance(t *testing.T) {
	al := Allowance{}.learn(reading(1*gb, refill), fresh(refill))
	next := refill.Add(24 * time.Hour)
	al = al.learn(reading(50*gb, next), fresh(next))
	al = al.learn(reading(30*gb, next.Add(-3*time.Second)), noon(next))
	if al.Total() != 50*gb {
		t.Fatalf("total = %d, want 50 GB", al.Total())
	}
	got := al.withTotal(reading(30*gb, next))
	if got.TrafficMax != 50*gb || got.TrafficLeft != 30*gb {
		t.Errorf("account = %d of %d, want 30 GB of 50 GB", got.TrafficLeft, got.TrafficMax)
	}
}

// A refill read from quota_reset_in moves by a few seconds between readings;
// that is the same day, not a new one.
func TestAFewSecondsOfJitterIsTheSameDay(t *testing.T) {
	al := Allowance{}.learn(reading(1*gb, refill), fresh(refill))
	al = al.learn(reading(20*gb, refill.Add(4*time.Second)), fresh(refill.Add(4*time.Second)))
	if al.Total() != 0 {
		t.Errorf("a refill a few seconds later started a new day and learned %d", al.Total())
	}
}

// Downloads held back by a spent allowance start the moment it refills, so
// the day's first reading can come late. The day before still holds the
// total, and a smaller plan shows after two days.
func TestALateFirstReadingDoesNotShrinkTheTotal(t *testing.T) {
	day1 := refill.Add(24 * time.Hour)
	day2 := day1.Add(24 * time.Hour)
	day3 := day2.Add(24 * time.Hour)
	al := Allowance{}.learn(reading(1*gb, refill), fresh(refill))
	al = al.learn(reading(50*gb, day1), fresh(day1))
	al = al.learn(reading(42*gb, day2), fresh(day2)) // eight GB already spent when read
	if al.Total() != 50*gb {
		t.Fatalf("total after a late reading = %d, want 50 GB", al.Total())
	}
	al = al.learn(reading(20*gb, day3), fresh(day3)) // the plan is now 20 GB
	if al.Total() != 42*gb {
		t.Fatalf("total on the second smaller day = %d, want 42 GB", al.Total())
	}
	al = al.learn(reading(20*gb, day3.Add(24*time.Hour)), fresh(day3.Add(24*time.Hour)))
	if al.Total() != 20*gb {
		t.Errorf("total after two 20 GB days = %d, want 20 GB", al.Total())
	}
}

// Days switched off are not a watched day: a reading at noon after three days
// away, and the next one at noon, keep the total of the last watched day.
func TestDaysAwayAndMidDayReadingsKeepTheTotal(t *testing.T) {
	day1 := refill.Add(24 * time.Hour)
	day4 := day1.Add(3 * 24 * time.Hour)
	day5 := day4.Add(24 * time.Hour)
	al := Allowance{}.learn(reading(1*gb, refill), noon(refill))
	al = al.learn(reading(50*gb, day1), fresh(day1))
	al = al.learn(reading(10*gb, day4), noon(day4)) // 40 GB went elsewhere
	if al.Total() != 50*gb {
		t.Fatalf("total after three days away = %d, want 50 GB", al.Total())
	}
	al = al.learn(reading(10*gb, day5), noon(day5))
	if al.Total() != 50*gb {
		t.Fatalf("total after another noon reading = %d, want 50 GB", al.Total())
	}
	if got := al.withTotal(reading(10*gb, day5)); got.TrafficMax != 50*gb {
		t.Errorf("account total = %d, want 10 GB of 50 GB", got.TrafficMax)
	}
	// The next day read from its refill counts again, against the kept total.
	day6 := day5.Add(24 * time.Hour)
	al = al.learn(reading(45*gb, day6), fresh(day6))
	if al.Total() != 50*gb {
		t.Errorf("total on the next watched day = %d, want 50 GB", al.Total())
	}
}

// A refill one day on, read part way through the day after a restart, is not
// watched from its refill either.
func TestARestartMidDayKeepsThePreviousTotal(t *testing.T) {
	day1 := refill.Add(24 * time.Hour)
	day2 := day1.Add(24 * time.Hour)
	al := Allowance{}.learn(reading(1*gb, refill), noon(refill))
	al = al.learn(reading(50*gb, day1), fresh(day1))
	al = al.learn(reading(5*gb, day2), day2.Add(-3*time.Hour))
	if al.Total() != 50*gb {
		t.Errorf("total after a mid-day restart = %d, want 50 GB", al.Total())
	}
}

// A remainder above the learned total widens the bar instead of overflowing.
func TestARemainderAboveTheTotalWidensTheBar(t *testing.T) {
	al := Allowance{Period: refill, DayMax: 20 * gb}
	got := al.withTotal(reading(25*gb, refill))
	if got.TrafficMax != 25*gb {
		t.Errorf("total = %d, want the 25 GB remainder", got.TrafficMax)
	}
}

// A total the site names itself is kept, and a reading with no refill time
// teaches nothing.
func TestASiteTotalAndAReadingWithoutRefillAreLeftAlone(t *testing.T) {
	al := Allowance{Period: refill, DayMax: 50 * gb}
	acct := reading(10*gb, refill)
	acct.TrafficMax = 100 * gb
	if got := al.withTotal(acct); got.TrafficMax != 100*gb {
		t.Errorf("the site's own total became %d", got.TrafficMax)
	}
	if got := al.learn(reading(80*gb, time.Time{}), fresh(time.Time{})); got != al {
		t.Errorf("a reading without a refill changed the allowance to %+v", got)
	}
}

// The backend hands each reading's total to the account and reports what it
// learned, so the app can keep it across a restart.
func TestTheBackendLearnsAndReportsTheAllowance(t *testing.T) {
	// The backend reads the wall clock, so the refills sit around now.
	next := time.Now().Add(24*time.Hour - time.Minute)
	b := &Backend{}
	b.SetAllowance(Allowance{Period: next.Add(-24 * time.Hour)})
	var saved []Allowance
	b.OnAllowance = func(al Allowance) { saved = append(saved, al) }

	got := b.withAllowance(reading(50*gb, next))
	if got.TrafficMax != 50*gb {
		t.Errorf("account total = %d, want 50 GB", got.TrafficMax)
	}
	b.withAllowance(reading(49*gb, next))
	if len(saved) != 1 || saved[0].DayMax != 50*gb {
		t.Errorf("reported %+v, want one report of the new day", saved)
	}
}
