// Package xfs downloads from file hosters built on XFileSharing, the script
// behind most small hosters: on the user's premium login when the site's
// sign-in fits, and for free otherwise, with the captchas the site shows going
// to the app's captcha prompts and solvers and its waits showing on the task. A
// debrid service that carries the hoster stays ahead of a free download, and a
// premium login ranks at its login's row.
//
// Each hoster is a Site: its domains, its names and the patterns its pages
// write differently from the script's own. The page patterns, the two
// download forms, the captchas, the sign-in and the account page follow
// JDownloader's XFileSharingProBasic and pyLoad's XFSDownloader and
// XFSAccount (all GPLv3).
package xfs

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
)

// Site is one hoster that runs XFileSharing.
type Site struct {
	// ID is the routing id of the hoster's resolver and backend.
	ID string
	// Name is what notes and errors call the hoster.
	Name string
	// Host is the domain links are written out with and a login is filed
	// under. Its alias domains come from hostalias.
	Host string
	// Origin is where the site's pages are read from, "https://" + Host when
	// empty, for a site that answers only on plain HTTP or under www.
	Origin string
	// Cookies are set on every visit beside the one that asks for English
	// pages, for a site that wants more to keep to that.
	Cookies map[string]string
	// LoginPath is the page with the sign-in form, "/login.html" when empty.
	LoginPath string
	// OwnLogin is set when KnightLoader signs in with the user's login itself.
	// Without it the client downloads for free only.
	OwnLogin bool
	// PremiumCaptcha is set when a premium download's form asks for a
	// captcha too, so a captcha alone does not mark the free page.
	PremiumCaptcha bool
	// FreeConns and PremiumConns are the connections a download may use.
	FreeConns, PremiumConns int
	// FreeOnce is set for a site whose free link answers a single request,
	// one that JDownloader's plugin downloads without resume. The file is
	// then read whole from the first response (see engine.Job.Once).
	FreeOnce bool
	// DailyTraffic is what a premium plan gets per day, in bytes, when the
	// account page does not say. 0 is not known.
	DailyTraffic int64
	// StartCountdown is a query, such as "?start_countdown=1", that a site
	// wants read from the free page before its countdown counts. The JSON
	// answer carries new values for fields of the form, such as the token the
	// site checks the wait against.
	StartCountdown string
	// CaptchaPost is where the page's own script posts the captcha's answer
	// the moment it is solved, such as "/ddl", with the fields the script
	// names. The countdown runs from then on, and only then does the form
	// go in.
	CaptchaPost string
	// Challenge passes the check a site's script puts in front of a page now
	// and then. Given the page and the session's cookies, it returns the
	// cookies that pass the check and how long the script waits before it
	// reads the page again, ok false for a page that is no such check.
	Challenge func(page string, cookies map[string]string) (pass map[string]string, wait time.Duration, ok bool)
	// Media is what the site hosts, Files for a file hoster.
	Media Media
	// Player is the path of a video site's player page, with %s for the
	// file's code, such as "/e/%s", for a site whose file page does not play
	// the video itself.
	Player string
	// NoCaptcha is set for a site that puts no captcha in front of a
	// download or a sign-in, which the hoster list then says.
	NoCaptcha bool
	// Original is set for a video site whose player plays only an advert or
	// a preview, so the video comes through the script's own video download,
	// which hands out the uploaded file.
	Original bool
	// CodeOffPage is set for a video site whose player page does not carry
	// the file's code, so such a page still counts as the video's.
	CodeOffPage bool
	// Play reads the player of a site that hides what it plays, such as one
	// that asks the site for the address or keeps it encoded. It returns
	// ErrNoPlayer for a page it cannot read.
	Play func(ctx context.Context, body, pageURL string, fetch Fetch) (Stream, error)
	// Patterns are the site's own patterns. A field left nil is the
	// script's, from Classic, or the video templates' for a video site.
	Patterns Patterns
	// ReadAccount reads the account page. Nil is ReadAccount.
	ReadAccount func(body string, now time.Time) Account
	// Adjust changes a form of the site's before it goes in. page is the page
	// the form is on.
	Adjust func(f *Form, page string)
	// Rewrite turns every page and answer the site sends into what the
	// client reads, for a site whose own script builds a form or reads an
	// answer the script's templates would write as plain HTML.
	Rewrite func(page string) string
	// Browser is set for a site behind a browser check, whose pages
	// KnightLoader's own Chromium reads once the check stops a plain request
	// (see browsercheck).
	Browser bool
}

// Patterns are what the pages of a site are read with. Each list is tried in
// order, and the first that matches counts.
type Patterns struct {
	// Name finds the file name in group 1.
	Name []*regexp.Regexp
	// Size finds the size, the figure in group 1 and the unit in group 2.
	Size []*regexp.Regexp
	// Gone matches a file that was deleted or never existed.
	Gone *regexp.Regexp
	// PremiumOnly matches a file its owner keeps for premium accounts.
	PremiumOnly *regexp.Regexp
	// WaitSeconds finds the wait before the next free download in seconds,
	// WaitText the same written out in words, such as "1 hours, 5 minutes".
	WaitSeconds *regexp.Regexp
	WaitText    *regexp.Regexp
	// Limit matches a page that says the address has used up its free
	// downloads without saying for how long, which is sat out for LimitWait.
	Limit *regexp.Regexp
	// DailyLimit matches the error of a page that says the address has used
	// up its free traffic for the day, which is sat out for DayWait.
	DailyLimit *regexp.Regexp
	// Traffic matches a premium login whose traffic is used up.
	Traffic *regexp.Regexp
	// Countdown finds the seconds a form wants before it goes in.
	Countdown []*regexp.Regexp
	// Link finds the download link in group 1.
	Link []*regexp.Regexp
	// Handout finds the download link in group 1 of a page that hands the
	// file out and still holds a download form.
	Handout []*regexp.Regexp
	// The answers a form can come back with.
	WrongCaptcha  *regexp.Regexp
	WrongPassword *regexp.Regexp
	RefusedLogin  *regexp.Regexp
	BlockedLogin  *regexp.Regexp
	// SignedIn matches a page shown to a session that is signed in.
	SignedIn *regexp.Regexp
}

// Classic is how XFileSharing's own templates write their pages.
var Classic = Patterns{
	Name: []*regexp.Regexp{
		regexp.MustCompile(`name="fname"[^>]*value="([^"]+)"`),
		regexp.MustCompile(`class="dfilename"[^>]*>\s*([^<>"]+?)\s*<`),
		regexp.MustCompile(`<h2>\s*Download File\s*(?:<(?:span|b)[^>]*>)?\s*([^<>]+?)\s*</`),
	},
	Size: []*regexp.Regexp{
		regexp.MustCompile(`(?i)Size\s*:\s*</b>(?:\s*</td>\s*<td>)?\s*([\d.,]+)(?:\s|&nbsp;)*([KMGT]?B)\b`),
		regexp.MustCompile(`</font>\s*\(\s*([\d.,]+)(?:\s|&nbsp;)*([KMGT]?B)\s*\)`),
		regexp.MustCompile(`class="size"[^>]*>\s*([\d.,]+)(?:\s|&nbsp;)*([KMGT]?B)\s*<`),
	},
	Gone:        regexp.MustCompile(`(?i)>\s*(?:[*-]\s*)?(?:File Not Found\.?|File Deleted|No such file|File has been removed[^<]*)\s*<|>\s*(?:[*-]\s*)?The file (?:was (?:removed|deleted) by|expired)|>[^<>]*Reason for deletion`),
	PremiumOnly: regexp.MustCompile(`>\s*(?:This file is available for Premium Users only|Available Only for Premium Members|File is available only for Premium users|Only Premium user can download this file|Please Buy Premium To download|This file is not available for free download|(?:The file you requested|This file) reached max downloads)|>\s*(?:Sorry\s*,\s*)?This file (?:can|only can|can only) be downloaded by|>\s*You can download files up to \d+`),
	WaitText:    regexp.MustCompile(`(?i)You have to wait ((?:\d+\s+[a-z]+,?\s*)+)`),
	Traffic:     regexp.MustCompile(`(?i)You have reached the download[- ]limit|traffic limit (?:is )?(?:exceeded|reached)|not enough traffic`),
	Countdown: []*regexp.Regexp{
		regexp.MustCompile(`id=["']countdown_str["'][^>]*>[^<>]*<span id=[^>]*>\s*(\d+)\s*</span>`),
		regexp.MustCompile(`class="seconds"[^>]*>\s*(\d+)\s*<`),
		regexp.MustCompile(`id="seconds"[^>]*>\s*(\d+)\s*<`),
	},
	// The download servers name the file after a path of their own. An
	// address that does not look like one, such as an advert labelled as the
	// download, is passed over.
	Link: []*regexp.Regexp{
		regexp.MustCompile(`"(https?://[\w.-]+(?::\d+)?/(?:files|d|dl|cgi-bin/dl\.cgi)/(?:\d+/)?[A-Za-z0-9]+/[^<>"/]+)"`),
		regexp.MustCompile(`'(https?://[\w.-]+(?::\d+)?/(?:files|d|dl|cgi-bin/dl\.cgi)/(?:\d+/)?[A-Za-z0-9]+/[^<>"'/]+)'`),
	},
	WrongCaptcha:  regexp.MustCompile(`(?i)>[^<]*Wrong captcha`),
	WrongPassword: regexp.MustCompile(`(?i)>\s*Wrong password`),
	RefusedLogin:  regexp.MustCompile(`>\s*Incorrect (?:Login|Username) or Password\s*<`),
	BlockedLogin:  regexp.MustCompile(`>\s*(?:You can't login from this IP|Your IP (?:is|was) banned)`),
	// A signed-in page links to the sign-out.
	SignedIn: regexp.MustCompile(`<a\b[^<>]*href="[^"]*(?:[?&]op=logout|/logout(?:\.html)?/?)"`),
}

// with fills the fields p leaves nil from base.
func (p Patterns) with(base Patterns) Patterns {
	pick := func(own, def *regexp.Regexp) *regexp.Regexp {
		if own != nil {
			return own
		}
		return def
	}
	list := func(own, def []*regexp.Regexp) []*regexp.Regexp {
		if own != nil {
			return own
		}
		return def
	}
	return Patterns{
		Name:          list(p.Name, base.Name),
		Size:          list(p.Size, base.Size),
		Gone:          pick(p.Gone, base.Gone),
		PremiumOnly:   pick(p.PremiumOnly, base.PremiumOnly),
		WaitSeconds:   pick(p.WaitSeconds, base.WaitSeconds),
		WaitText:      pick(p.WaitText, base.WaitText),
		Limit:         pick(p.Limit, base.Limit),
		DailyLimit:    pick(p.DailyLimit, base.DailyLimit),
		Traffic:       pick(p.Traffic, base.Traffic),
		Countdown:     list(p.Countdown, base.Countdown),
		Link:          list(p.Link, base.Link),
		Handout:       list(p.Handout, base.Handout),
		WrongCaptcha:  pick(p.WrongCaptcha, base.WrongCaptcha),
		WrongPassword: pick(p.WrongPassword, base.WrongPassword),
		RefusedLogin:  pick(p.RefusedLogin, base.RefusedLogin),
		BlockedLogin:  pick(p.BlockedLogin, base.BlockedLogin),
		SignedIn:      pick(p.SignedIn, base.SignedIn),
	}
}

// filePath is a file's code, twelve letters and digits, with or without the
// file name after it.
var filePath = regexp.MustCompile(`^/([A-Za-z0-9]{12})(?:\.html)?(?:/[^/]*)?$`)

// Normalize writes a file link of any of the site's domains, with or without
// the file name after the code, as https://Host/CODE. On a video or picture
// site the player and download pages are links to the file too. It reports
// false for anything else.
func (s *Site) Normalize(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	if hostalias.Canonical(u.Hostname()) != s.Host {
		return "", false
	}
	m := filePath.FindStringSubmatch(u.Path)
	if m == nil && s.Media != Files {
		m = mediaPath.FindStringSubmatch(u.Path)
	}
	if m == nil {
		return "", false
	}
	return "https://" + s.Host + "/" + strings.ToLower(m[1]), true
}

// Home is where the site's pages are read from.
func (s *Site) Home() string {
	if s.Origin == "" {
		return "https://" + s.Host
	}
	return s.Origin
}

// SignInPage is the site's own page with the sign-in form.
func (s *Site) SignInPage() string { return s.Home() + s.loginPath() }

func (s *Site) loginPath() string {
	if s.LoginPath == "" {
		return "/login.html"
	}
	return s.LoginPath
}

func (s *Site) readAccount(body string, now time.Time) Account {
	if s.ReadAccount != nil {
		return s.ReadAccount(body, now)
	}
	return ReadAccount(body, now)
}
