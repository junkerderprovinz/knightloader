package api

// Hoster logins: the hosts KnightLoader signs in to with a client of its own,
// per-host username and password, and what the client found
// (internal/hosterauth). Never returns a credential, only whether one is set
// and how it stands; hosterauth.LoginState has no password field, the same
// state-never-secrets rule registerAccounts follows.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/app"
)

func registerHosterAuth(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/hosterauth/hosts", "hosts the 'add a login' picker offers: every hoster KnightLoader has a client for, without offline hosters",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.HosterHosts())
		})

	reg.Add(http.MethodGet, "/api/hosterauth/logins", "every stored hoster login and how it stands, never the password",
		func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, a.HosterLogins())
		})

	// The answer is the login's row, which for a login asking for a
	// two-factor code says so, and the dialogue sends the code with a second
	// save.
	reg.Add(http.MethodPost, "/api/hosterauth/logins", "store or update one host's login and have its client sign in",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Host     string `json:"host"`
				Username string `json:"username"`
				Password string `json:"password"`
				// Code is the one-time code of a second factor, used for one
				// sign-in and never stored.
				Code string `json:"code"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Host == "" {
				http.Error(w, "which host is this login for?", http.StatusBadRequest)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			defer cancel()
			row, err := a.SaveHosterLogin(ctx, body.Host, body.Username, body.Password, body.Code)
			if errors.Is(err, app.ErrNoClient) {
				writeRefusal(w, http.StatusUnprocessableEntity, "noClient", err.Error(), nil)
				return
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, row)
		})

	// Its own route rather than a field on the save above, so flipping the
	// switch does not make the page re-send the credential.
	reg.Add(http.MethodPost, "/api/hosterauth/logins/enabled", "switch one host's stored login on or off without deleting it",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Host    string `json:"host"`
				Enabled bool   `json:"enabled"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Host == "" {
				http.Error(w, "which host?", http.StatusBadRequest)
				return
			}
			if err := a.SetHosterLoginEnabled(body.Host, body.Enabled); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

	reg.Add(http.MethodPost, "/api/hosterauth/logins/remove", "remove one host's stored login",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Host string `json:"host"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Host == "" {
				http.Error(w, "which host?", http.StatusBadRequest)
				return
			}
			if err := a.RemoveHosterLogin(body.Host); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
}
