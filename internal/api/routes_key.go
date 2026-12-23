package api

import (
	"errors"
	"net/http"

	"github.com/junkerderprovinz/knightloader/internal/app"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// ownPassword reports whether the app's password is set here rather than in
// the sign-in, which the desktop window has none of.
func ownPassword() bool { return buildinfo.Deployment == "desktop" }

// keyState is what the settings show about the key.
type keyState struct {
	// Sealed is set while a password encrypts what lies in the data folder
	// and the backups.
	Sealed bool `json:"sealed"`
	// Readable is set while the key lies in its file in the clear, as it does
	// without a password and where the machine has nothing to seal it to.
	Readable bool `json:"readable"`
	// Codes is how many recovery codes are left.
	Codes int `json:"codes"`
	// OwnPassword is set where PUT /api/key/password changes the password.
	OwnPassword bool `json:"ownPassword"`
	// Password is set while there is a password. One of a sign-in that is
	// older than the key encrypts from the next sign-in with it on.
	Password bool `json:"password"`
}

func keyStateOf(a *app.App) keyState {
	st := a.Box.State()
	out := keyState{Sealed: st.Recoverable, Readable: st.Readable, Codes: st.Codes, OwnPassword: ownPassword()}
	if out.OwnPassword {
		out.Password = a.Box.HasPassword(lockbox.AppAccount)
	} else if has, err := a.Store.SignInHasPassword(); err == nil {
		out.Password = has
	}
	return out
}

func registerKey(reg *Registry, a *app.App) {
	reg.Add(http.MethodGet, "/api/key",
		"how the data folder is protected: whether a password encrypts it, whether the key lies readable, and how many recovery codes are left",
		func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, keyStateOf(a))
		})

	reg.Add(http.MethodPut, "/api/key/password",
		"set, change or, with an empty password, remove the password of the desktop app; needs the current one; refused on a server, whose password is the one of the sign-in",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Current  string `json:"current"`
				Password string `json:"password"`
			}
			if !decodeJSONUpTo(w, r, &body, 4<<10) {
				return
			}
			if !ownPassword() {
				writeRefusal(w, http.StatusConflict, "signInPassword", "this server uses the password of the sign-in, so change it there", nil)
				return
			}
			fits, err := changeAppPassword(a, reg.tries, body.Current, body.Password)
			switch {
			case refuseGuess(w, err):
			case err != nil:
				http.Error(w, err.Error(), http.StatusInternalServerError)
			case !fits:
				refuseWrongPassword(w)
			default:
				writeJSON(w, keyStateOf(a))
			}
		})

	reg.Add(http.MethodPost, "/api/key/codes",
		"make new recovery codes in place of the ones before, each of which opens the data folder once on another machine; needs a recent sign-in or the password, and on the desktop its open window",
		func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Password string `json:"password"`
			}
			if !decodeJSONUpTo(w, r, &body, 4<<10) {
				return
			}
			if !a.Box.State().Recoverable {
				refuseNoPassword(w)
				return
			}
			// Whoever sits at the open window already reaches everything the
			// codes open, and masterGate keeps a locked one away from here.
			if !ownPassword() && !freshSignIn(a, w, r, body.Password) {
				return
			}
			var codes []string
			err := admitted(a, r, func() (err error) {
				codes, err = a.Box.NewCodes()
				return err
			})
			switch {
			case errors.Is(err, sealedkey.ErrNoPassword):
				refuseNoPassword(w)
			case errors.Is(err, errStale):
				http.Error(w, err.Error(), http.StatusUnauthorized)
			case err != nil:
				http.Error(w, err.Error(), http.StatusInternalServerError)
			default:
				w.Header().Set("Cache-Control", "no-store")
				writeJSON(w, map[string]any{"codes": codes})
			}
		})
}

// changeAppPassword reports whether current was the password in force, in
// which case next took its place.
func changeAppPassword(a *app.App, tries *guesses, current, next string) (bool, error) {
	return tries.try(func() (bool, error) {
		err := a.Box.ChangeAppPassword(current, next)
		if errors.Is(err, lockbox.ErrWrongPassword) {
			return false, nil
		}
		return err == nil, err
	})
}

func refuseWrongPassword(w http.ResponseWriter) {
	writeRefusal(w, http.StatusForbidden, "wrongPassword", lockbox.ErrWrongPassword.Error(), nil)
}

func refuseNoPassword(w http.ResponseWriter) {
	writeRefusal(w, http.StatusConflict, "noPassword", "recovery codes need a password, so set one first", nil)
}
