package yetishare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// maxPage caps how much of a page is read.
const maxPage = 4 << 20

// LimitWait is how long a free download waits once the site says the address
// has used up its free downloads without saying for how long.
const LimitWait = time.Hour

// busyWait is how long a free download waits once the site says the address
// has too many downloads running.
const busyWait = 5 * time.Minute

var (
	// ErrNoLogin is a premium download without a stored login.
	ErrNoLogin = errors.New("there is no login to sign in with")
	// errSignedOut is a session the site has ended, which a new sign-in
	// mends.
	errSignedOut = errors.New("the session has ended")
)

// Client reads a site's pages and sends their forms.
type Client struct {
	site *Site
	hc   *http.Client
	base *url.URL
	// old is set once the site turns out to run the script's older version,
	// whose pages end in .html.
	old atomic.Bool
}

// NewClient reads site's pages from base, site.Origin() outside tests,
// through hc.
func NewClient(site *Site, base string, hc *http.Client) *Client {
	u, err := url.Parse(strings.TrimSuffix(base, "/"))
	if err != nil {
		panic(err)
	}
	c := *hc
	// A redirect is read rather than followed: the one that leaves the site
	// is the download link.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{site: site, hc: &c, base: u}
}

// Site is the hoster the client reads.
func (c *Client) Site() *Site { return c.site }

// gone is the error of a file that is no longer there.
func (c *Client) gone() error { return hoster.Gone(c.site.Name) }

// refusal is the site turning the download down for reason.
func (c *Client) refusal(reason core.Reason, msg string) error {
	return &hoster.Refusal{Reason: reason, Msg: c.site.Name + ": " + msg}
}

// Session is one visit with its cookies: anonymous for a free download and a
// link check, signed in for a premium login.
type Session struct {
	c   *Client
	hc  *http.Client
	jar *cookiejar.Jar
	// member is a session a login signed in.
	member bool
}

// NewSession starts an anonymous visit.
func (c *Client) NewSession() *Session {
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	return &Session{c: c, hc: &hc, jar: jar}
}

// Resume picks up a signed-in session from what Cookies wrote.
func (c *Client) Resume(cookies string) *Session {
	s := c.NewSession()
	s.member = true
	if list, err := http.ParseCookie(cookies); err == nil {
		for _, ck := range list {
			ck.Path = "/"
		}
		s.jar.SetCookies(c.base, list)
	}
	return s
}

// Cookies writes the session's cookies for Resume.
func (s *Session) Cookies() string {
	var parts []string
	for _, ck := range s.jar.Cookies(s.c.base) {
		parts = append(parts, ck.Name+"="+ck.Value)
	}
	return strings.Join(parts, "; ")
}

// reply is one answer: a page, or where the site sent the request on to.
type reply struct {
	status   int
	body     string
	location *url.URL
	// at is the address the answer came from.
	at string
	// file is an answer that is the file itself rather than a page.
	file bool
}

func (s *Session) do(ctx context.Context, method, target string, fields url.Values, referer string, ajax bool) (reply, error) {
	var body io.Reader
	if fields != nil {
		body = strings.NewReader(fields.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return reply{}, err
	}
	if fields != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if ajax {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	r := reply{status: resp.StatusCode, at: target}
	if loc, err := resp.Location(); err == nil && resp.StatusCode/100 == 3 {
		r.location = loc
		return r, nil
	}
	if kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); resp.StatusCode == http.StatusOK && kind != "" &&
		!strings.HasPrefix(kind, "text/") && !strings.Contains(kind, "json") && !strings.Contains(kind, "javascript") {
		r.file = true
		return r, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return reply{}, err
	}
	r.body = string(b)
	return r, nil
}

// onSite reports whether u is one of the site's pages. The site's other
// domains count as its own, since these hosters move between them and send
// the old address on to the new one.
func (s *Session) onSite(u *url.URL) bool {
	return strings.EqualFold(u.Host, s.c.base.Host) || hostalias.Canonical(u.Hostname()) == s.c.site.Host
}

// get reads target, following the redirects that stay on the site. One that
// leaves it, or that points at the file store, comes back as it is.
func (s *Session) get(ctx context.Context, target, referer string) (reply, error) {
	for range 5 {
		r, err := s.do(ctx, http.MethodGet, target, nil, referer, false)
		if err != nil || r.location == nil || !s.onSite(r.location) || isDownload(r.location.String()) {
			return r, err
		}
		referer, target = target, r.location.String()
	}
	return reply{}, errors.New(s.c.site.Name + ": the site sent the request round in circles")
}

// signInWall reports whether at is the sign-in page, where a site sends a
// request that needs a session.
func signInWall(at string) bool {
	u, err := url.Parse(at)
	return err == nil && (u.Path == "/account/login" || u.Path == "/login.html" || u.Path == "/login")
}

// errorMessage is the message of the script's error page, which takes it in
// its e parameter, "" for any other page.
func errorMessage(at string) string {
	u, err := url.Parse(at)
	if err != nil || !strings.HasPrefix(u.Path, "/error") && !strings.HasPrefix(u.Path, "/index") {
		return ""
	}
	if msg := strings.TrimSpace(u.Query().Get("e")); msg != "" {
		return msg
	}
	return "the file page sent the download to the start page"
}

var (
	betweenText = regexp.MustCompile(`(?i)>\s*You must wait \d+ minutes?(?:\s+\d+ (?:seconds|segundos))?[^<]*between downloads`)
	privateText = regexp.MustCompile(`>\s*File is not publicly available`)
	deletedText = regexp.MustCompile(`>\s*Status\s*:?\s*</[^>]*>\s*<[^>]*>\s*(?:Deleted|Usuni.to|Usuni.ty|Silindi)\s*</`)
)

// trouble is why the script's error message msg holds the download back. first
// is set for the file page, where a message the client does not know means the
// file is gone.
func (c *Client) trouble(msg string, first bool) error {
	switch {
	case msg == "":
		return nil
	case downText.MatchString(msg):
		return c.refusal(core.ReasonUnavailable, "the site is down for maintenance")
	case busyText.MatchString(msg):
		return &ownlogin.PauseError{Wait: busyWait, Msg: c.site.Name + ": " + msg}
	case waitText.MatchString(msg):
		wait := parseWait(msg)
		if wait <= 0 {
			wait = LimitWait
		}
		return &ownlogin.PauseError{Wait: wait, Msg: c.site.Name + ": " + msg}
	case limitText.MatchString(msg):
		return &ownlogin.PauseError{Wait: LimitWait, Msg: c.site.Name + ": " + msg}
	case premiumText.MatchString(msg):
		return c.refusal(core.ReasonAuth, msg)
	case goneText.MatchString(msg), first:
		return c.gone()
	}
	return errors.New(c.site.Name + ": " + msg)
}

// pageTrouble is why a page itself holds the download back, nil when it
// does not.
func (c *Client) pageTrouble(body string) error {
	text := visible(body)
	switch {
	case downText.MatchString(text):
		return c.refusal(core.ReasonUnavailable, "the site is down for maintenance")
	case deletedText.MatchString(text):
		return c.gone()
	case privateText.MatchString(text):
		return c.refusal(core.ReasonAuth, "the owner keeps this file to themselves")
	}
	if m := betweenText.FindString(text); m != "" {
		return &ownlogin.PauseError{Wait: parseWait(m), Msg: c.site.Name + ": " + strings.TrimSpace(strings.TrimPrefix(m, ">"))}
	}
	return nil
}

// Page is one step of a download: a page with the link or the form that
// takes it on, or the download link the site handed out.
type Page struct {
	Name string
	Size int64
	// Countdown is how long the page wants before it goes on.
	Countdown time.Duration
	// Captcha is the check the page's form asks for, nil for none.
	Captcha *hoster.Captcha
	// Direct is the download link, set once the site has handed it out.
	Direct string
	// URL is the page's address.
	URL string

	s    *Session
	next string
	form *form
}

// Open reads the page of a file link in s.
func (c *Client) Open(ctx context.Context, s *Session, link string) (*Page, error) {
	norm, ok := c.site.Normalize(link)
	if !ok {
		return nil, fmt.Errorf("%s: %s is not a link to a file", c.site.Name, link)
	}
	referer := ""
	if c.site.OwnReferer {
		referer = c.base.String() + "/"
	}
	r, err := s.get(ctx, c.base.String()+strings.TrimPrefix(norm, c.site.Origin()), referer)
	if err != nil {
		return nil, err
	}
	return c.read(ctx, s, r, true)
}

// read makes the next step of a download of an answer in s. first is set for
// the file page.
func (c *Client) read(ctx context.Context, s *Session, r reply, first bool) (*Page, error) {
	switch {
	case r.location != nil:
		return &Page{Direct: r.location.String(), URL: r.at, s: s}, nil
	case r.file:
		return &Page{Direct: r.at, URL: r.at, s: s}, nil
	case signInWall(r.at) && s.member:
		return nil, errSignedOut
	case signInWall(r.at):
		return nil, c.refusal(core.ReasonAuth, "the owner keeps this file for members of the site")
	case r.status == http.StatusNotFound || r.status == http.StatusGone:
		return nil, c.gone()
	}
	if err := c.trouble(errorMessage(r.at), first); err != nil {
		return nil, err
	}
	if r.status != http.StatusOK {
		return nil, fmt.Errorf("%s: the page answered %d", c.site.Name, r.status)
	}
	body := r.body
	if err := c.pageTrouble(body); err != nil {
		return nil, err
	}
	p := &Page{URL: r.at, s: s}
	p.Name, p.Size = nameAndSize(body)
	if m := fileID.FindStringSubmatch(body); m != nil && continueLink(body) == "" && continueForm(body) == nil {
		details, err := s.details(ctx, r.at, m[1])
		if err != nil {
			return nil, err
		}
		if err := c.pageTrouble(details); err != nil {
			return nil, err
		}
		body = details
		if p.Name == "" {
			p.Name, p.Size = nameAndSize(body)
		}
	}
	return p, c.way(p, body)
}

// way finds how page p, whose page is body, goes on.
func (c *Client) way(p *Page, body string) error {
	link := ""
	if c.site.Link != nil {
		link = c.site.Link(body)
	}
	if link == "" {
		if f := continueForm(body); f != nil {
			p.form = f
			p.Countdown = countdown(body)
			p.Captcha = captchaOf(body, p.URL)
			if p.Captcha == nil && solveMedia.MatchString(f.inner) {
				return c.refusal(core.ReasonCaptcha, "the site asks for a SolveMedia captcha, which no longer works")
			}
			return nil
		}
		link = continueLink(body)
	}
	if link == "" {
		link = downloadLink(body)
	}
	if link == "" {
		if m := trigger.FindStringSubmatch(body); m != nil {
			link = c.base.String() + "/account/direct_download/" + m[1]
		}
	}
	if link == "" {
		if passwordBox.MatchString(body) {
			return c.refusal(core.ReasonAuth, "the file is protected by a password, which KnightLoader cannot enter here")
		}
		return errors.New(c.site.Name + ": the page holds no way on to the download")
	}
	u, err := url.Parse(p.URL)
	if err == nil {
		u, err = u.Parse(link)
	}
	if err != nil {
		return fmt.Errorf("%s: the page's link goes nowhere: %w", c.site.Name, err)
	}
	p.Countdown = countdown(body)
	if isDownload(u.String()) || !p.s.onSite(u) {
		p.Direct = u.String()
	} else {
		p.next = u.String()
	}
	return nil
}

// details loads what version 5 shows of the file id once the page has
// loaded, whose HTML comes back as JSON.
func (s *Session) details(ctx context.Context, pageURL, id string) (string, error) {
	fields := url.Values{"u": {id}, "p": {"true"}}
	paths := []string{"/account/ajax/file_details", "/ajax/_account_file_details.ajax.php"}
	if s.c.old.Load() {
		paths = paths[1:]
	}
	for _, path := range paths {
		r, err := s.do(ctx, http.MethodPost, s.c.base.String()+path, fields, pageURL, true)
		if err != nil {
			return "", err
		}
		if r.status == http.StatusNotFound {
			continue
		}
		var answer struct {
			HTML string `json:"html"`
		}
		if r.status != http.StatusOK || json.Unmarshal([]byte(r.body), &answer) != nil {
			return "", fmt.Errorf("%s: the file details answered %d", s.c.site.Name, r.status)
		}
		return answer.HTML, nil
	}
	return "", errors.New(s.c.site.Name + ": the file page loads its details from nowhere")
}

// Next goes on from p, with answer for its captcha, and returns the next
// step.
func (p *Page) Next(ctx context.Context, captchaAnswer string) (*Page, error) {
	s, c := p.s, p.s.c
	if p.form == nil {
		r, err := s.get(ctx, p.next, p.URL)
		if err != nil {
			return nil, err
		}
		return c.read(ctx, s, r, false)
	}
	fields := maps.Clone(p.form.fields)
	if p.Captcha != nil {
		answer(fields, p.Captcha.Kind, captchaAnswer)
	}
	for _, name := range []string{"submitted", "d"} {
		if !fields.Has(name) {
			fields.Set(name, "1")
		}
	}
	action, err := url.Parse(p.URL)
	if err == nil {
		action, err = action.Parse(p.form.action)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: the download form goes nowhere: %w", c.site.Name, err)
	}
	r, err := s.do(ctx, http.MethodPost, action.String(), fields, p.URL, false)
	if err == nil && r.location != nil && s.onSite(r.location) && !isDownload(r.location.String()) {
		r, err = s.get(ctx, r.location.String(), action.String())
	}
	switch {
	case err != nil:
		return nil, err
	case r.file:
		return nil, errors.New(c.site.Name + ": the site answered the download form with the file itself, which KnightLoader cannot hand on")
	}
	return c.read(ctx, s, r, false)
}

var (
	loggedIn    = regexp.MustCompile(`href="[^"]*(?:/account/logout|/logout\.html)"`)
	refusedText = regexp.MustCompile(`(?i)Your username and password are invalid|Invalid username or password|username or password (?:is|are) (?:invalid|incorrect|wrong)`)
)

// SignIn signs in with user and password and reads the account. solve
// answers the captcha of the sign-in form.
func (c *Client) SignIn(ctx context.Context, user, password string, solve func(hoster.Captcha) (string, error)) (*Session, ownlogin.Account, error) {
	s := c.NewSession()
	r, f, err := c.signInPage(ctx, s)
	if err != nil {
		return nil, ownlogin.Account{}, err
	}
	fields := maps.Clone(f.fields)
	fields.Set(userField(fields), user)
	fields.Set(f.password, password)
	if !fields.Has("submitme") {
		fields.Set("submitme", "1")
	}
	if ch := captchaOf(f.inner, r.at); ch != nil {
		token, err := solve(*ch)
		if err != nil {
			return nil, ownlogin.Account{}, err
		}
		answer(fields, ch.Kind, token)
	}
	action, err := url.Parse(r.at)
	if err == nil {
		action, err = action.Parse(f.action)
	}
	if err != nil {
		return nil, ownlogin.Account{}, fmt.Errorf("%s: the sign-in form goes nowhere: %w", c.site.Name, err)
	}
	r, err = s.do(ctx, http.MethodPost, action.String(), fields, r.at, false)
	if err == nil && r.location != nil && s.onSite(r.location) {
		r, err = s.get(ctx, r.location.String(), action.String())
	}
	switch {
	case err != nil:
		return nil, ownlogin.Account{}, err
	case refusedText.MatchString(r.body):
		return nil, ownlogin.Account{}, &ownlogin.LoginError{Msg: c.site.Name + " turned the login down, so check the username and password"}
	case signInWall(r.at) || !loggedIn.MatchString(r.body):
		return nil, ownlogin.Account{}, errors.New(c.site.Name + ": the site did not sign the login in")
	}
	s.member = true
	acct, err := c.Account(ctx, s)
	if err != nil {
		return nil, ownlogin.Account{}, err
	}
	return s, acct, nil
}

// signInPage reads the page with the sign-in form and the form, under
// /account in version 5 and as login.html before.
func (c *Client) signInPage(ctx context.Context, s *Session) (reply, *form, error) {
	paths := []string{"/account/login", "/login.html"}
	if c.old.Load() {
		paths = paths[1:]
	}
	for _, path := range paths {
		r, err := s.get(ctx, c.base.String()+path, "")
		if err != nil {
			return reply{}, nil, err
		}
		if f := passwordForm(r.body); f != nil {
			c.old.Store(path == "/login.html")
			return r, f, nil
		}
	}
	return reply{}, nil, errors.New(c.site.Name + ": the site shows no sign-in form")
}

// passwordForm is the page's form with a password field.
func passwordForm(body string) *form {
	for _, f := range forms(body) {
		if f.password != "" {
			return f
		}
	}
	return nil
}

// userField is the field of the sign-in form the username goes in.
func userField(fields url.Values) string {
	for _, name := range []string{"username", "loginUsername", "email"} {
		if fields.Has(name) {
			return name
		}
	}
	return "username"
}

// Account reads the account page of a signed-in session.
func (c *Client) Account(ctx context.Context, s *Session) (ownlogin.Account, error) {
	paths := []string{"/account/edit", "/account_edit.html"}
	if c.old.Load() {
		paths = paths[1:]
	}
	for _, path := range paths {
		r, err := s.get(ctx, c.base.String()+path, "")
		switch {
		case err != nil:
			return ownlogin.Account{}, err
		case signInWall(r.at):
			return ownlogin.Account{}, errSignedOut
		case r.status == http.StatusOK && strings.HasSuffix(r.at, path):
			if !loggedIn.MatchString(r.body) {
				return ownlogin.Account{}, errSignedOut
			}
			c.old.Store(path == "/account_edit.html")
			return ReadAccount(r.body, time.Now()), nil
		}
	}
	return ownlogin.Account{}, errors.New(c.site.Name + ": the site shows no account page")
}

var (
	planPatterns = []*regexp.Regexp{
		regexp.MustCompile(`>\s*Account\s*Type\s*:?\s*</[^>]*>\s*<[^>]*>\s*([^<]{3,}?)\s*<`),
		regexp.MustCompile(`class="fm-plan-name">\s*([^<]+?)\s*<`),
	}
	expiryPattern = regexp.MustCompile(`Reverts\s*To\s*Free\s*Account\s*:\s*(?:</td>\s*<td>|</span>\s*<input[^>]*value\s*=\s*")?\s*(\d{2})/(\d{2})/(\d{4}) (\d{2}:\d{2}:\d{2})`)
)

// ReadAccount reads the account page: a premium plan is named so or as a
// paid one, and says when it reverts to a free account.
func ReadAccount(body string, now time.Time) ownlogin.Account {
	var a ownlogin.Account
	paid := false
	if m := first(planPatterns, body); m != nil {
		plan := strings.ToLower(m[1])
		paid = strings.Contains(plan, "premium") || strings.Contains(plan, "paid")
	}
	if m := expiryPattern.FindStringSubmatch(body); m != nil {
		a.Expiry = parseExpiry(m[1], m[2], m[3], m[4])
	}
	a.Premium = paid && (a.Expiry.IsZero() || a.Expiry.After(now))
	return a
}

// parseExpiry reads a date the script writes day first, unless its second
// figure cannot be a month.
func parseExpiry(a, b, year, clock string) time.Time {
	if n, _ := strconv.Atoi(b); n > 12 {
		a, b = b, a
	}
	t, err := time.Parse("02/01/2006 15:04:05", a+"/"+b+"/"+year+" "+clock)
	if err != nil {
		return time.Time{}
	}
	return t
}
