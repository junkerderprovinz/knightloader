// Package yetishare downloads from file hosters built on YetiShare, the file
// hosting script by MFScripts: on the user's own premium login, and for free
// otherwise, with the countdown sat out and the captcha the site shows going to
// the app's captcha prompts and solvers.
//
// Each hoster is a Site: its domains, its name and the few places its pages
// part from the script's own. The script's older pages (version 4, whose
// pages end in .html) and its newer ones (version 5, under /account) are told
// apart as they are read. The file page, the countdown, the continue link and
// its captcha form, the file details version 5 loads by script, the error
// messages, the sign-in and the account page follow JDownloader's
// YetiShareCore and its site plugins (GPLv3).
package yetishare

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

// Site is one hoster that runs YetiShare.
type Site struct {
	// ID is the routing id of the premium resolver and its backend. The free
	// ones go by FreeID.
	ID string
	// Name is what notes and errors call the hoster.
	Name string
	// Host is the domain links are written out with and a login is stored
	// under. Its alias domains come from hostalias.
	Host string
	// WWW is set for a site whose pages answer under www.Host.
	WWW bool
	// PlainHTTP is set for a site whose https does not work.
	PlainHTTP bool
	// OwnReferer is set for a site that shows a file page only to a visit
	// coming from a domain the file's owner approved, its own among them.
	OwnReferer bool
	// PremiumConns caps the connections of a premium download, 0 for none.
	// A free download gets one.
	PremiumConns int
	// Link finds the download link on a page that writes it in a way of the
	// site's own, "" for none. The link may be relative to the page.
	Link func(page string) string
	// Browser is set for a site behind a browser check, whose pages
	// KnightLoader's own Chromium reads once the check stops a plain request
	// (see browsercheck).
	Browser bool
}

// FreeID is the routing id of the free resolver and its backend.
func (s *Site) FreeID() string { return s.ID + "-free" }

// Origin is where the site's pages are.
func (s *Site) Origin() string {
	scheme := "https://"
	if s.PlainHTTP {
		scheme = "http://"
	}
	if s.WWW {
		return scheme + "www." + s.Host
	}
	return scheme + s.Host
}

// filePath is a file's short code, with the file name after it or "~i" for
// its information page. The code keeps its case: the script tells "Cdq" from
// "cdq".
var filePath = regexp.MustCompile(`^/([A-Za-z0-9]+)(?:~i)?(?:/[^/]+)?/?$`)

// pages are the script's own pages, whose paths look like a file's code.
var pages = map[string]bool{
	"about": true, "account": true, "api": true, "blog": true, "contact": true, "copyright": true,
	"dmca": true, "error": true, "explore": true, "faq": true, "features": true, "folder": true,
	"index": true, "jdownloader": true, "login": true, "logout": true, "news": true, "plugins": true,
	"premium": true, "privacy": true, "refund": true, "refunds": true, "register": true,
	"reseller": true, "resellers": true, "rewards": true, "search": true, "shared": true,
	"terms": true, "upgrade": true, "upload": true, "webdav": true, "websites": true,
}

// Normalize writes a file link of any of the site's domains as
// Origin()/CODE, with or without the file name after the code. It reports
// false for anything else.
func (s *Site) Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != s.Host {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil || pages[strings.ToLower(m[1])] {
		return "", false
	}
	return s.Origin() + "/" + m[1], true
}
