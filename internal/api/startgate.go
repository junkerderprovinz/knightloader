package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// startFor names what the start waits for, in the answer to the sign-in's
// options and in what is sent to open it.
const startFor = "key"

// StartGate answers for an app whose key waits for a password or a recovery
// code, and hands every request to the app from Through on.
type StartGate struct {
	unlock func(secret string) error
	// page is the interface, which asks for the secret.
	page http.Handler
	// desktop is set for the window, whose clients know another code.
	desktop bool
	tries   guesses

	waiting http.Handler
	app     atomic.Pointer[http.Handler]
	once    sync.Once
	opened  chan struct{}
}

// NewStartGate is the gate of a server. unlock opens the key with a secret,
// and answers sealedkey.ErrWrong for one that does not fit.
func NewStartGate(unlock func(secret string) error) *StartGate {
	g := &StartGate{unlock: unlock, page: spaHandler(), opened: make(chan struct{})}
	g.waiting = withBasePath(sameOrigin(http.HandlerFunc(g.wait)))
	return g
}

// LockedHandler serves a desktop start that waits for the password. opened
// runs once the key is open.
func LockedHandler(unlock func(secret string) error, opened func(secret string)) http.Handler {
	g := NewStartGate(func(secret string) error {
		err := unlock(secret)
		if err == nil {
			opened(secret)
		}
		return err
	})
	g.desktop = true
	return g
}

// Unlocked is closed once the key is open.
func (g *StartGate) Unlocked() <-chan struct{} { return g.opened }

// Through hands every request to the app from here on.
func (g *StartGate) Through(app http.Handler) { g.app.Store(&app) }

func (g *StartGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if app := g.app.Load(); app != nil {
		(*app).ServeHTTP(w, r)
		return
	}
	g.waiting.ServeHTTP(w, r)
}

func (g *StartGate) isOpen() bool {
	select {
	case <-g.opened:
		return true
	default:
		return false
	}
}

// try opens the key with secret, once.
func (g *StartGate) try(secret string) (bool, error) {
	return g.tries.try(func() (bool, error) {
		if g.isOpen() {
			return true, nil
		}
		err := g.unlock(secret)
		if errors.Is(err, sealedkey.ErrWrong) {
			return false, nil
		}
		if err != nil {
			log.Printf("start: the key does not open: %v", err)
			return false, err
		}
		g.once.Do(func() { close(g.opened) })
		return true, nil
	})
}

func (g *StartGate) wait(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case path == "/api/health" && get:
		// The container is healthy, so its supervisor lets it wait.
		writeJSON(w, map[string]string{"status": "locked", "version": buildinfo.Version, "commit": buildinfo.Revision()})
	case path == "/api/signin/v1/options" && get:
		writeJSON(w, map[string]any{
			"open": true, "owner": true, "signedIn": false, "passkeys": false, "services": []any{}, "waitsFor": startFor,
		})
	case path == "/api/start-secret" && r.Method == http.MethodPost:
		g.take(w, r)
	case g.desktop && path == masterPath && get:
		writeJSON(w, masterStatus{Available: true, Set: true, Locked: true})
	case g.desktop && path == masterPath+"/unlock" && r.Method == http.MethodPost:
		g.takeMaster(w, r)
	case strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/signin/") || path == "/mcp":
		if g.desktop {
			refuseDesktopLocked(w)
			return
		}
		writeRefusal(w, http.StatusLocked, "startLocked", "KnightLoader waits for its password before it starts", nil)
	default:
		g.page.ServeHTTP(w, r)
	}
}

// take opens the key with what the body sends. It names what the secret is
// for, so a page that asked for something else cannot use one up here.
func (g *StartGate) take(w http.ResponseWriter, r *http.Request) {
	var body struct {
		For    string `json:"for"`
		Secret string `json:"secret"`
	}
	if !decodeJSONUpTo(w, r, &body, 4<<10) {
		return
	}
	if body.For != startFor {
		writeRefusal(w, http.StatusConflict, "notWaitingFor", "the start does not wait for that", nil)
		return
	}
	fits, err := g.try(body.Secret)
	switch {
	case refuseGuess(w, err):
	case err != nil:
		writeRefusal(w, http.StatusInternalServerError, "startFailed", err.Error(), nil)
	case !fits:
		writeRefusal(w, http.StatusForbidden, "startSecret", "that is neither the password nor a recovery code", nil)
	default:
		writeJSON(w, struct{}{})
	}
}

func (g *StartGate) takeMaster(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !decodeJSONUpTo(w, r, &body, 4<<10) {
		return
	}
	fits, err := g.try(body.Password)
	if answerMaster(w, fits, err) {
		w.WriteHeader(http.StatusNoContent)
	}
}
