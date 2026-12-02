package keep2share

import "time"

// newDayGap is how far a refill must move to count as the next day. A refill
// read from quota_reset_in is "now plus so many seconds", so two readings of
// one day can name times a few seconds apart.
const newDayGap = time.Hour

// day is how far apart two refills are.
const day = 24 * time.Hour

// Allowance is what this login has learned about the size of its daily
// traffic. Keep2Share's accountInfo names only what is left and when it
// refills, and plans are sold at 20, 50 and 100 GB, so no fixed figure fits
// every account. Right after a refill, though, what is left is the whole day's
// allowance, and the accounts bar is drawn against that.
//
// Only a day this login was watched from its refill on counts: its refill came
// about one day after the previous one, and it was read with close to a full
// day left before the next. A first reading in the middle of a day, after a
// restart or after days switched off, says how much is left, not how much
// there was, so it keeps the total learned before. The first reading of a
// watched day can still come after some bytes were spent, since the downloads
// a spent allowance held back start the moment it refills, so the total is the
// larger of this day's and the last watched day's largest reading. One late
// reading does not shrink it, and a smaller plan shows after two watched days.
type Allowance struct {
	// Period is the refill the readings of the current day count down to.
	Period time.Time `json:"period"`
	// DayMax is the largest reading of the current day, 0 when the day was
	// not watched from its refill.
	DayMax int64 `json:"dayMax"`
	// PrevMax is the largest reading of the last watched day before this
	// one, 0 while there was none.
	PrevMax int64 `json:"prevMax"`
}

// Total is the learned daily allowance, 0 while none is known.
func (al Allowance) Total() int64 {
	return max(al.DayMax, al.PrevMax)
}

// learn folds one account reading, taken at now, into what is known. A
// reading that names no refill teaches nothing: there is no day to tell apart.
func (al Allowance) learn(acct Account, now time.Time) Allowance {
	if !acct.TrafficKnown || acct.QuotaReset.IsZero() {
		return al
	}
	left := max(acct.TrafficLeft, 0)
	switch {
	case al.Period.IsZero():
		// The first reading ever: somewhere in a day, so nothing to learn yet.
		al.Period = acct.QuotaReset
	case acct.QuotaReset.Sub(al.Period) >= newDayGap:
		if !watchedFromRefill(al.Period, acct.QuotaReset, now) {
			// Days were skipped, or this one is read part way through:
			// keep the total learned so far without counting this day.
			al = Allowance{Period: acct.QuotaReset, PrevMax: al.Total()}
			break
		}
		prev := al.DayMax
		if prev == 0 {
			prev = al.PrevMax
		}
		al = Allowance{Period: acct.QuotaReset, DayMax: left, PrevMax: prev}
	case al.Period.Sub(acct.QuotaReset) >= newDayGap:
		// A refill earlier than the day being counted: the clock or the site
		// moved back. Start over rather than mix two days.
		al = Allowance{Period: acct.QuotaReset}
	case al.DayMax > 0 && left > al.DayMax:
		al.DayMax = left
	}
	return al
}

// watchedFromRefill tells whether a reading taken at now, counting down to
// reset, is the first of the day right after the one counting down to period:
// the refill moved by about one day, and close to a full day is still left.
func watchedFromRefill(period, reset, now time.Time) bool {
	moved := reset.Sub(period)
	return moved > day-newDayGap && moved < day+newDayGap && reset.Sub(now) > day-newDayGap
}

// withTotal sets the account's total from the learned allowance. A total the
// site named itself is kept, and a remainder above the learned total widens
// it rather than drawing more than a full bar.
func (al Allowance) withTotal(acct Account) Account {
	total := al.Total()
	if acct.TrafficMax > 0 || !acct.TrafficKnown || total <= 0 {
		return acct
	}
	acct.TrafficMax = max(total, acct.TrafficLeft)
	return acct
}
