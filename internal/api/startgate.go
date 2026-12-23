package api

import (
	_ "embed"
	"errors"
	"html/template"
	"log"
	"mime"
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

//go:embed startgate.html
var startHTML string

var startPage = template.Must(template.New("start").Parse(startHTML))

// StartGate answers for an app whose key waits for a password or a recovery
// code, and hands every request to the app from Through on.
type StartGate struct {
	unlock func(secret string) error
	// page answers for everything outside the API.
	page http.HandlerFunc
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
	g := &StartGate{unlock: unlock, opened: make(chan struct{})}
	g.page = g.servePage
	g.waiting = withBasePath(sameOrigin(http.HandlerFunc(g.wait)))
	return g
}

// LockedHandler serves a desktop start that waits for the password: the
// interface, so it can ask for it, and the way to send it. opened runs once
// the key is open.
func LockedHandler(unlock func(secret string) error, opened func(secret string)) http.Handler {
	g := NewStartGate(func(secret string) error {
		err := unlock(secret)
		if err == nil {
			opened(secret)
		}
		return err
	})
	g.page, g.desktop = spaHandler().ServeHTTP, true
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
		g.page(w, r)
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

// startView is what the page shows.
type startView struct {
	// Open is set while the app starts behind a key that is open.
	Open  bool
	Error string
}

// servePage asks for the password without a script, since a page this small
// gets by with a form. The form comes back to the address the page was opened
// under, which is then the one of the app.
func (g *StartGate) servePage(w http.ResponseWriter, r *http.Request) {
	view, status := startView{Open: g.isOpen()}, http.StatusOK
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Method == http.MethodPost && kind == "application/x-www-form-urlencoded" {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		fits, err := g.try(r.PostFormValue("secret"))
		switch {
		case fits:
			view.Open = true
		case errors.Is(err, errGuessesFull):
			view.Error, status = "Too many passwords are being tried right now. Please wait a moment.", http.StatusTooManyRequests
		case err != nil:
			view.Error, status = err.Error(), http.StatusInternalServerError
		default:
			view.Error, status = "That is neither the password nor a recovery code.", http.StatusForbidden
		}
	} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("Referrer-Policy", "same-origin")
	w.WriteHeader(status)
	if err := startPage.Execute(w, view); err != nil {
		log.Printf("start: write the unlock page: %v", err)
	}
}
