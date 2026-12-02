package app

// The captcha accounts handed to JDownloader's own solver plugins, so JD
// answers the captchas it meets itself: those it would otherwise show nobody.

import (
	"log"
	"sync"

	"github.com/junkerderprovinz/knightloader/internal/captcha"
)

var (
	jdSolverMu  sync.Mutex
	jdSolverReg = map[*App]*captcha.JDSolvers{}
)

func (a *App) jdSolvers() *captcha.JDSolvers {
	jdSolverMu.Lock()
	defer jdSolverMu.Unlock()
	s, ok := jdSolverReg[a]
	if !ok {
		s = &captcha.JDSolvers{Base: jdBaseEnv}
		jdSolverReg[a] = s
	}
	return s
}

// syncJDSolvers hands JD the first switched-on account of every captcha
// service it has a solver for, and switches off the ones without.
func (a *App) syncJDSolvers() {
	logins := map[string]captcha.JDSolverLogin{}
	for _, id := range captcha.JDSolverServices() {
		for _, acct := range a.routedAccounts(id) {
			login := captcha.JDSolverLogin{Key: acct.cred.APIKey}
			if id == "deathbycaptcha" {
				login = captcha.JDSolverLogin{User: acct.cred.Username, Key: acct.cred.Password}
			}
			if login.Key != "" {
				logins[id] = login
				break
			}
		}
	}
	if err := a.jdSolvers().Sync(a.ctx, logins); err != nil && a.ctx.Err() == nil {
		log.Printf("captcha: handing the captcha accounts to JD failed (will retry): %v", err)
	}
}
