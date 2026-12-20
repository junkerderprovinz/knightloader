package app

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/browsercheck"
	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/resolver/buzzheavier"
	"github.com/junkerderprovinz/knightloader/internal/resolver/fuckingfast"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/moddb"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
	"github.com/junkerderprovinz/knightloader/internal/signinbrowser"
)

// browserCheckDomains are the domains of the hosters behind a browser check,
// which the hosters' window may show.
func browserCheckDomains() []string {
	out := hostalias.Names(moddb.Host)
	for _, s := range xfsSites {
		if s.Browser {
			out = append(out, hostalias.Names(s.Host)...)
		}
	}
	for _, s := range yetishare.Sites {
		if s.Browser {
			out = append(out, hostalias.Names(s.Host)...)
		}
	}
	for _, s := range kvs.Sites {
		if s.Browser {
			out = append(out, s.Domains...)
		}
	}
	out = append(out, hostalias.Names(buzzheavier.Site)...)
	out = append(out, fuckingfast.Site)
	slices.Sort(out)
	return slices.Compact(out)
}

// browserCheck is the transport every hoster client shares, which reads the
// pages of a hoster behind a browser check in a Chromium window of its own,
// beside the sign-in window, so a download never takes the window from a
// person signing in.
func (a *App) browserCheck() *browsercheck.Transport {
	a.browserCheckOnce.Do(func() {
		base := httpx.New(httpx.Options{Class: httpx.ClassHosters, RefuseBrowserChecks: true}).Transport
		var w browsercheck.Window
		if b, ok := signInBrowserBinary(); ok {
			w = signinbrowser.NewManager(a.ctx, signinbrowser.Config{
				Binary:    b.Path,
				Profile:   filepath.Join(a.signInBrowserDir(), "hosters-"+strings.ReplaceAll(strings.ToLower(b.Name), " ", "-")),
				NoSandbox: buildinfo.InContainer(),
			})
		}
		a.browserChecks = browsercheck.New(base, w, browserCheckDomains())
	})
	return a.browserChecks
}

// hosterHTTP is the client a hoster client reads pages with.
func (a *App) hosterHTTP() *http.Client {
	hc := httpx.New(httpx.Options{Class: httpx.ClassHosters, RefuseBrowserChecks: true})
	hc.Transport = a.browserCheck()
	return hc
}
