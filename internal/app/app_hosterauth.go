package app

// Hoster logins, kept by internal/hosterauth and signed in with by
// KnightLoader's own hoster clients. Each App's Logins lives in a
// package-level map; entries are never removed, which is harmless because
// production runs a single App.

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hosterauth"
)

var (
	hostAuthMu  sync.Mutex
	hostAuthReg = map[*App]*hosterauth.Logins{}
)

// ErrNoClient refuses a login for a hoster KnightLoader has no client for.
var ErrNoClient = errors.New("KnightLoader has no client for this hoster, so a login there would not be used; a debrid service that carries it fetches its links")

// hosterAuth returns this App's Logins, building them on first use.
func (a *App) hosterAuth() *hosterauth.Logins {
	hostAuthMu.Lock()
	defer hostAuthMu.Unlock()
	if r, ok := hostAuthReg[a]; ok {
		return r
	}
	r := hosterauth.NewLogins(hosterauth.NewStore(a.Accounts))
	// hosterauth files credentials under the "hosterauth" service with the host
	// as account, the same key accountEnabled uses, so this is the same switch
	// as every other account's.
	r.Enabled = func(host string) bool { return a.accountEnabled(hosterauth.Service, host) }
	r.Own = a.ownLoginState
	hostAuthReg[a] = r
	return r
}

// HosterHosts lists the hosts the "add a login" picker offers: every hoster
// KnightLoader signs in to with a client of its own, by that client's name,
// but the offline ones (app_offlinehosters.go).
func (a *App) HosterHosts() []hosterauth.Host {
	names := a.hosterNames()
	var out []hosterauth.Host
	for _, h := range ownLoginHosts() {
		if a.hiddenOffline(h) {
			continue
		}
		out = append(out, hosterauth.Host{ID: h, Label: cmp.Or(names[h], h), Key: keyLogins[h]})
	}
	slices.SortFunc(out, func(x, y hosterauth.Host) int {
		return strings.Compare(strings.ToLower(x.Label), strings.ToLower(y.Label))
	})
	return out
}

// HosterLogins lists every stored hoster login with its state, never the
// password.
func (a *App) HosterLogins() []hosterauth.LoginState {
	names := a.hosterNames()
	rows := a.hosterAuth().States()
	for i := range rows {
		rows[i].Label = cmp.Or(names[rows[i].Host], rows[i].Host)
	}
	return rows
}

// SetHosterLogin stores one host's login and hands it to the client that
// signs in with it.
func (a *App) SetHosterLogin(host, username, password string) error {
	if !ownLogin(host) {
		return ErrNoClient
	}
	if err := a.hosterAuth().SetLogin(host, username, password); err != nil {
		return err
	}
	a.ownLoginChanged(host)
	return nil
}

// SaveHosterLogin stores one host's login as SetHosterLogin does and returns
// its row. A hoster KnightLoader signs in to itself is signed in at once, with
// code for a second factor, so the window that saved it hears whether the
// hoster wants one. The code is stored nowhere.
func (a *App) SaveHosterLogin(ctx context.Context, host, username, password, code string) (hosterauth.LoginState, error) {
	own := a.ownHosterAt(host)
	if b := a.xfsCodeTaker(host); b != nil && code != "" {
		return a.saveXFSLoginWithCode(ctx, b, host, username, password, code)
	}
	if own == nil {
		if err := a.SetHosterLogin(host, username, password); err != nil {
			return hosterauth.LoginState{}, err
		}
		return a.hosterLoginRow(host), nil
	}
	if err := a.hosterAuth().SetLogin(host, username, password); err != nil {
		return hosterauth.LoginState{}, err
	}
	a.syncOwnLogins(own.site)
	if code != "" {
		own.be.SignIn(ctx, code)
	} else {
		own.be.Check(ctx)
	}
	a.refreshPremiumHolds()
	return a.hosterLoginRow(host), nil
}

// hosterLoginRow is host's row on the accounts page.
func (a *App) hosterLoginRow(host string) hosterauth.LoginState {
	site := hostalias.Canonical(host)
	for _, st := range a.HosterLogins() {
		if hostalias.Canonical(st.Host) == site {
			return st
		}
	}
	return hosterauth.LoginState{Host: host, Label: host}
}

// SetHosterLoginEnabled switches one host's login on or off. Off keeps the
// credential, so switching it back on needs no password.
func (a *App) SetHosterLoginEnabled(host string, enabled bool) error {
	if host = strings.ToLower(strings.TrimSpace(host)); host == "" {
		return errors.New("hosterauth: host is required")
	}
	host = strings.TrimPrefix(host, "www.")
	a.SetAccountEnabled(hosterauth.Service, host, enabled)
	a.ownLoginChanged(host)
	return nil
}

// RemoveHosterLogin deletes one host's login.
func (a *App) RemoveHosterLogin(host string) error {
	if site := xfsSiteFor(host); site != nil && site.OwnLogin {
		if err := a.forgetInSignInBrowser(site.ID); err != nil {
			return err
		}
	}
	if err := a.hosterAuth().RemoveLogin(host); err != nil {
		return err
	}
	if ownSite(host) {
		a.forgetOwnSession(hostalias.Canonical(host))
	}
	a.ownLoginChanged(host)
	return nil
}
