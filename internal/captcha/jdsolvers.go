package captcha

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"sync"
)

// JDSolverLogin is what a captcha account hands JDownloader's solver plugin
// for its service: the API key, or DeathByCaptcha's user and password.
type JDSolverLogin struct {
	User string
	Key  string
}

// jdSolverPlugins names JD's solver plugin for every captcha account service
// that has one: the host JD files the account under and the suffix of the
// plugin's config interface. CapSolver and Solvecha have none.
var jdSolverPlugins = map[string]struct{ host, config string }{
	"2captcha":       {"2captcha.com", "TwoCaptcha"},
	"anticaptcha":    {"anti-captcha.com", "AntiCaptchaCom"},
	"capmonster":     {"capmonster.cloud", "Capmonster"},
	"deathbycaptcha": {"deathbycaptcha.com", "Deathbycaptcha"},
	"9kw":            {"9kw.eu", "Ninekw"},
}

// JDSolverServices lists the captcha account services JDownloader has a
// solver plugin for, sorted.
func JDSolverServices() []string {
	out := make([]string, 0, len(jdSolverPlugins))
	for id := range jdSolverPlugins {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// JDSolvers hands the captcha accounts to JDownloader's own solver plugins, so
// JD answers the captchas it meets itself. Its account API never lists a
// solver account, so a key once handed over stays in JD's account store, and
// a service whose key is gone is switched off in JD instead. Safe for
// concurrent use.
type JDSolvers struct {
	// Base is JD's API address, "" while there is none.
	Base func() string

	mu sync.Mutex
	// given holds a hash of the login last handed to JD per service, so a key
	// goes over once, and never the key itself.
	given map[string][32]byte
}

// Sync brings JD's solver plugins in line with logins, keyed by service. A
// service missing from logins is switched off in JD.
func (s *JDSolvers) Sync(ctx context.Context, logins map[string]JDSolverLogin) error {
	base := s.Base()
	if base == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.given == nil {
		s.given = map[string][32]byte{}
	}
	jd := newJDClient(base)
	var errs []error
	for _, id := range JDSolverServices() {
		plugin := jdSolverPlugins[id]
		login, ok := logins[id]
		if !ok || login.Key == "" {
			delete(s.given, id)
			if err := jd.setSolverEnabled(ctx, plugin.config, plugin.host, false); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", id, err))
			}
			continue
		}
		sum := sha256.Sum256([]byte(login.User + "\x00" + login.Key))
		if s.given[id] != sum {
			if err := jd.addSolverAccount(ctx, plugin.host, login); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", id, err))
				continue
			}
			s.given[id] = sum
		}
		if err := jd.setSolverEnabled(ctx, plugin.config, plugin.host, true); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// addSolverAccount files login under host in JD's account store. JD keeps
// one account for a host, user and key handed over twice.
func (c *jdClient) addSolverAccount(ctx context.Context, host string, login JDSolverLogin) error {
	_, err := c.call(ctx, "/accounts/addAccount", host, login.User, login.Key)
	return err
}

// setSolverEnabled switches JD's solver plugin for host on or off.
func (c *jdClient) setSolverEnabled(ctx context.Context, config, host string, on bool) error {
	_, err := c.call(ctx, "/plugins/set", "org.jdownloader.plugins.components.config.CaptchaSolverPluginConfig"+config, host, "Enabled", on)
	return err
}
