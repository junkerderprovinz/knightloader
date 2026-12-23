package accounts

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// HealthState is where one account currently stands. Only HealthOK routes
// normally; any other state makes dispatch pass the account over while it
// stays registered, so tasks that can only go there are held rather than
// failed.
type HealthState string

const (
	// HealthOK is the default, and what the zero Record reads as, so an
	// account that has never failed needs no stored entry.
	HealthOK HealthState = "ok"
	// HealthInvalid is a credential the service rejected outright. Only a new
	// credential fixes it, so it is never set on a guess.
	HealthInvalid HealthState = "invalid"
	// HealthExpired is a credential that authenticates but whose premium
	// access has lapsed. The fix is renewing, not a new key.
	HealthExpired HealthState = "expired"
	// HealthTempDisabled covers failures that may clear on their own: a rate
	// limit, a 5xx, a network error, or an auth rejection with nothing more
	// specific. It is the only state with a BenchedUntil and a scheduled
	// probe, and the default whenever a failure could be a global outage.
	HealthTempDisabled HealthState = "temp_disabled"
	// HealthError is a specific condition that neither a new key nor waiting
	// fixes, such as an IP block or an account locked pending support.
	HealthError HealthState = "error"
)

// Usable reports whether an account in this state should still be routed to.
func (s HealthState) Usable() bool {
	return s == HealthOK || s == ""
}

// ClassifyReason turns a task's core.Reason into the generic health verdict
// it implies, before any service-specific refinement. It never returns
// HealthInvalid or HealthExpired, since core.Reason is shared by every
// backend. applicable is false for a failure about the link or this machine,
// which says nothing about the account.
func ClassifyReason(reason core.Reason) (state HealthState, applicable bool) {
	switch reason {
	case core.ReasonGone, core.ReasonUnsupported, core.ReasonCaptcha,
		core.ReasonDiskFull, core.ReasonCancelled:
		return "", false
	case core.ReasonAuth, core.ReasonLimit, core.ReasonUnavailable,
		core.ReasonNetwork, core.ReasonUnknown:
		// These cannot be told apart from an outage here. A wrong
		// TempDisabled costs one extra probe; a wrong Invalid needs a person
		// to re-enter a key that was fine.
		return HealthTempDisabled, true
	default:
		// A new core.Reason has to be classified on purpose before it can
		// bench accounts.
		return "", false
	}
}

// Record is what is known about one account's health.
type Record struct {
	State HealthState `json:"state"`
	// Detail is the last failure's (or probe's) message.
	Detail string `json:"detail,omitempty"`
	// BenchedUntil is when the scheduled probe fires. It is set only while
	// State is HealthTempDisabled.
	BenchedUntil time.Time `json:"benchedUntil,omitempty"`
	CheckedAt    time.Time `json:"checkedAt,omitempty"`
	// BenchCount counts consecutive HealthTempDisabled episodes without a
	// success in between; the bench duration grows with it.
	BenchCount int `json:"benchCount,omitempty"`
	// Volume marks a bench for a used-up download volume. It ends when the
	// volume is back, not when the key passes a check, which a spent
	// account still does.
	Volume bool `json:"volume,omitempty"`
}

// key mirrors accountKey without stripping NULs, which callers of this
// package have already been through.
func key(service, account string) string {
	if account == "" {
		return service
	}
	return service + "\x00" + account
}

// Tracker persists a Record per (service, account) in its own JSON file
// beside accounts.json.
type Tracker struct {
	path string

	mu   sync.Mutex
	data map[string]Record
}

// OpenTracker loads (or initialises) the health store rooted at dir. A
// missing or unreadable file reads as empty, so a broken health file cannot
// stop the app from starting.
func OpenTracker(dir string) *Tracker {
	t := &Tracker{path: filepath.Join(dir, "account_health.json"), data: map[string]Record{}}
	if b, err := sealed.ReadFile(t.path); err == nil {
		_ = json.Unmarshal(b, &t.data)
	}
	return t
}

// Get returns what is known about one account, or a Record with State
// HealthOK if nothing has been reported.
func (t *Tracker) Get(service, account string) Record {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.data[key(service, account)]
	if r.State == "" {
		r.State = HealthOK
	}
	return r
}

// Usable reports whether one account should still be routed to.
func (t *Tracker) Usable(service, account string) bool {
	return t.Get(service, account).State.Usable()
}

// ReportSuccess clears an account back to HealthOK. A download that went
// through outranks any probe, whatever the bench clock says.
func (t *Tracker) ReportSuccess(service, account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := key(service, account)
	if r, ok := t.data[k]; !ok || r.State == HealthOK {
		return
	}
	t.data[k] = Record{State: HealthOK, CheckedAt: time.Now()}
	t.flushLocked()
}

// ReportFailure records one failure. benchFor is the bench duration to use
// when this call starts a HealthTempDisabled episode; started reports whether
// it did. A failure while a bench is still running neither extends it nor
// starts a new episode, so under concurrent failures exactly one caller sees
// started and schedules the probe. Once the bench has ended, as when its own
// probe fails, the failure starts the next, longer episode.
func (t *Tracker) ReportFailure(service, account string, state HealthState, detail string, benchFor time.Duration) (rec Record, started bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := key(service, account)
	prev := t.data[k]
	now := time.Now()
	next := Record{State: state, Detail: detail, CheckedAt: now}
	if state == HealthTempDisabled {
		started = prev.State != HealthTempDisabled || !now.Before(prev.BenchedUntil)
		if started {
			next.BenchedUntil = now.Add(benchFor)
			next.BenchCount = prev.BenchCount + 1
		} else {
			next.BenchedUntil = prev.BenchedUntil
			next.BenchCount = prev.BenchCount
			next.Volume = prev.Volume
		}
	}
	t.data[k] = next
	t.flushLocked()
	return next, started
}

// ReportVolumeSpent benches an account whose download volume is used up
// until until: when the service gives it back, or when a new reading is due.
// It does not add to BenchCount, since a spent volume says nothing about an
// outage. started reports whether this call set a new end, which the caller
// schedules the one check for; a later end replaces an earlier one.
func (t *Tracker) ReportVolumeSpent(service, account, detail string, until time.Time) (rec Record, started bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := key(service, account)
	prev := t.data[k]
	if prev.State == HealthTempDisabled && prev.Volume && !until.After(prev.BenchedUntil) {
		return prev, false
	}
	next := Record{State: HealthTempDisabled, Detail: detail, CheckedAt: time.Now(),
		BenchedUntil: until, BenchCount: prev.BenchCount, Volume: true}
	t.data[k] = next
	t.flushLocked()
	return next, true
}

// Bench is one benched account and when its bench ends.
type Bench struct {
	Service, Account string
	Until            time.Time
}

// Benched lists every HealthTempDisabled account, so a restart can schedule
// the probes that ended their benches before it.
func (t *Tracker) Benched() []Bench {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Bench
	for k, r := range t.data {
		if r.State != HealthTempDisabled {
			continue
		}
		service, account, _ := strings.Cut(k, "\x00")
		out = append(out, Bench{Service: service, Account: account, Until: r.BenchedUntil})
	}
	return out
}

// Reset drops whatever was recorded for an account. It is called whenever a
// credential is saved, so a new key starts without the old one's history.
func (t *Tracker) Reset(service, account string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := key(service, account)
	if _, ok := t.data[k]; !ok {
		return
	}
	delete(t.data, k)
	t.flushLocked()
}

func (t *Tracker) flushLocked() {
	b, err := json.MarshalIndent(t.data, "", "  ")
	if err != nil {
		return
	}
	_ = sealed.Replace(t.path, b, 0o600)
}
