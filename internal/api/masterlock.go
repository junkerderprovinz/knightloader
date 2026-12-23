package api

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/masterkey"
	"github.com/junkerderprovinz/parleyport/kit/group"
)

const masterPath = "/api/masterpassword"

// masterStatus is what the desktop window shows of its lock.
type masterStatus struct {
	Available bool `json:"available"`
	Set       bool `json:"set"`
	Locked    bool `json:"locked"`
	LockAfter int  `json:"lockAfterMinutes"`
}

// masterGate puts the window's lock in front of next. While the window is
// locked it serves only the interface's files and the unlock; a phone, an
// extension or another instance of the group is told the desktop app is
// locked and never reaches the routes of the lock at all.
func masterGate(a *app.App, tries *guesses, next http.Handler) http.Handler {
	spa := spaHandler()
	master := sameOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { serveMaster(a.MasterLock, tries, w, r) }))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == masterPath || strings.HasPrefix(path, masterPath+"/") {
			if fromGroup(r) {
				refuseGroup(w)
				return
			}
			master.ServeHTTP(w, r)
			return
		}
		// kit/group checks who calls on its direct route, as over the relay,
		// and a member's call comes back through here refused as locked. What
		// the group itself settles, such as an approval made on another
		// instance, still has to land.
		if !a.MasterLock.Locked() || path == group.DirectPath {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && !strings.HasPrefix(path, "/api/") && !fromGroup(r) {
			spa.ServeHTTP(w, r)
			return
		}
		refuseDesktopLocked(w)
	})
}

func refuseDesktopLocked(w http.ResponseWriter) {
	writeRefusal(w, http.StatusLocked, "desktopLocked", "the desktop app is locked. Unlock it at the computer with its password", nil)
}

func serveMaster(g *masterkey.Guard, tries *guesses, w http.ResponseWriter, r *http.Request) {
	status := func() {
		writeJSON(w, masterStatus{
			Available: true, Set: g.PasswordSet(), Locked: g.Locked(),
			LockAfter: int(g.LockAfter() / time.Minute),
		})
	}
	sub := strings.TrimPrefix(r.URL.Path, masterPath)
	switch {
	case sub == "" && r.Method == http.MethodGet:
		status()
	case sub == "/unlock" && r.Method == http.MethodPost:
		var body struct {
			Password string `json:"password"`
		}
		if !decodeJSONUpTo(w, r, &body, 4<<10) {
			return
		}
		fits, err := tries.try(func() (bool, error) { return g.Unlock(body.Password) == nil, nil })
		if !answerMaster(w, fits, err) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case g.Locked():
		refuseDesktopLocked(w)
	case sub == "/lock" && r.Method == http.MethodPost:
		g.Lock()
		w.WriteHeader(http.StatusNoContent)
	case sub == "/activity" && r.Method == http.MethodPost:
		g.Touch()
		w.WriteHeader(http.StatusNoContent)
	case sub == "/lockafter" && r.Method == http.MethodPut:
		var body struct {
			Minutes int `json:"minutes"`
		}
		if !decodeJSONUpTo(w, r, &body, 1<<10) {
			return
		}
		if err := g.SetLockAfter(time.Duration(body.Minutes) * time.Minute); err != nil {
			writeRefusal(w, http.StatusBadRequest, "lockAfterRange", err.Error(), nil)
			return
		}
		status()
	default:
		http.NotFound(w, r)
	}
}

// answerMaster refuses a password that did not fit or could not be tried, and
// reports whether it did.
func answerMaster(w http.ResponseWriter, fits bool, err error) bool {
	switch {
	case refuseGuess(w, err):
	case err != nil:
		log.Printf("desktop password: %v", err)
		writeRefusal(w, http.StatusInternalServerError, "masterFailed", err.Error(), nil)
	case !fits:
		writeRefusal(w, http.StatusForbidden, "masterWrong", "the password is not right", nil)
	}
	return fits
}
