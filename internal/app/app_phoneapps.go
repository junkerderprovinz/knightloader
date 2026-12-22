package app

// What the paired phone apps say about themselves on every call: the version
// they run, the Android under it and whether they can show a Cloudflare
// Turnstile. An app from before 3.0.0 says none of it, which is how it is told
// apart.

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

// MinPhoneApp is the oldest phone app this server works with in full: the
// first that names its version, and one that shows every captcha the
// server's own hoster clients ask for.
const MinPhoneApp = "3.0.0"

// AppSeenCall is what a paired app said about itself on its last call.
type AppSeenCall struct {
	// Version is "" from an app too old to say.
	Version string
	// System is the phone's Android, such as "Android 16", "" from an app
	// that does not say.
	System    string
	Turnstile bool
	At        time.Time
}

var (
	appCallMu  sync.Mutex
	appCallReg = map[*App]map[string]AppSeenCall{}
)

// AppUpdate is the version an app on version has to update to, "" for one
// that needs no update.
func AppUpdate(version string) string {
	if version != "" && !olderVersion(version, MinPhoneApp) {
		return ""
	}
	return MinPhoneApp
}

// olderVersion reports whether dotted version a comes before b. A part that is
// no number counts as 0.
func olderVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// NoteAppCall keeps what app id said about itself on a call. An app that
// once showed it runs a Turnstile keeps doing so: one from before 3.0.0 says
// it only when it reads the captcha list.
func (a *App) NoteAppCall(id, version, system string, turnstile bool) {
	appCallMu.Lock()
	defer appCallMu.Unlock()
	if appCallReg[a] == nil {
		appCallReg[a] = map[string]AppSeenCall{}
	}
	turnstile = turnstile || appCallReg[a][id].Turnstile
	appCallReg[a][id] = AppSeenCall{Version: version, System: system, Turnstile: turnstile, At: time.Now()}
}

// AppSeen is what app id said on its last call since this server started.
func (a *App) AppSeen(id string) (AppSeenCall, bool) {
	appCallMu.Lock()
	defer appCallMu.Unlock()
	c, ok := appCallReg[a][id]
	return c, ok
}

// TurnstileAppSeen reports whether an app that shows a Turnstile called within
// d.
func (a *App) TurnstileAppSeen(d time.Duration) bool {
	appCallMu.Lock()
	defer appCallMu.Unlock()
	for _, c := range appCallReg[a] {
		if c.Turnstile && time.Since(c.At) < d {
			return true
		}
	}
	return false
}
