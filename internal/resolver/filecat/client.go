package filecat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

const (
	// DefaultSite is FileCat's site, whose script calls the API.
	DefaultSite = "https://" + Site
	// DefaultAPI is FileCat's JSON API.
	DefaultAPI = "https://api." + Site
)

const maxAnswer = 1 << 20

// The answers that settle a download, whoever tries again.
var (
	ErrGone       = errors.New("filecat: the file has been deleted or never existed")
	ErrNoLogin    = errors.New("filecat: no FileCat login is stored")
	ErrNotPremium = errors.New("filecat: the login has no premium, so the download goes out for free")
	// ErrPremiumOnly is a file FileCat hands out to premium users only.
	ErrPremiumOnly = errors.New("filecat: FileCat hands this file out to premium users only")
)

// LoginError is FileCat turning the login down.
type LoginError = ownlogin.LoginError

var errRefused = &LoginError{Msg: "filecat: FileCat turned the login down, so check the email address and password"}

// errSignedOut is a session FileCat has ended.
var errSignedOut = errors.New("filecat: FileCat has ended the session")

// sessionCookie is the cookie FileCat signs a user in with.
const sessionCookie = "SESS"

// Account is what FileCat says about a login.
type Account = ownlogin.Account

// File is what the API says about a file.
type File struct {
	Name string
	Size int64
	// PremiumOnly is a file only a premium user may download.
	PremiumOnly bool
}

// Client talks to FileCat's API.
type Client struct {
	hc   *http.Client
	site string
	api  string
}

// NewClient asks api, DefaultAPI outside tests, through hc, as a page of
// site would.
func NewClient(site, api string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), api: strings.TrimSuffix(api, "/")}
}

// apiError is the body of an answer the API turned down.
type apiError struct {
	Code    string `json:"code"`
	Err     string `json:"err"`
	Message string `json:"message"`
}

func (e apiError) text() string {
	if e.Err != "" {
		return e.Err
	}
	return e.Message
}

// call sends body, if any, as JSON to path through hc and reads the answer
// into out. cookie is the Cookie header for a client without a jar. page is
// the page the request is made from, which the site's script names in X-URL.
func (c *Client) call(ctx context.Context, hc *http.Client, method, path, cookie, page string, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Origin", c.site)
	req.Header.Set("Referer", c.site+"/")
	if body != nil {
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	}
	if page != "" {
		req.Header.Set("X-URL", page)
	}
	if hc.Jar == nil && cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("filecat: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("filecat: %w", httpx.StripURL(err))
	}
	if resp.StatusCode/100 != 2 {
		var e apiError
		_ = json.Unmarshal(raw, &e)
		if e.Code == "file-not-found" {
			return resp.StatusCode, ErrGone
		}
		if t := e.text(); t != "" {
			return resp.StatusCode, fmt.Errorf("filecat: %s answered %d: %s", path, resp.StatusCode, t)
		}
		return resp.StatusCode, fmt.Errorf("filecat: %s answered %d", path, resp.StatusCode)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, fmt.Errorf("filecat: %s did not answer in JSON", path)
	}
	return resp.StatusCode, nil
}

// File asks for the name and size of the file uid, which needs no login.
func (c *Client) File(ctx context.Context, uid string) (File, error) {
	var f struct {
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		PremOnly bool   `json:"premonly"`
	}
	status, err := c.call(ctx, c.hc, http.MethodGet, "/file/"+url.PathEscape(uid), "", "", nil, &f)
	switch {
	case status == http.StatusBadRequest || status == http.StatusNotFound:
		return File{}, ErrGone
	case err != nil:
		return File{}, err
	case f.Name == "":
		return File{}, errors.New("filecat: the API names no file")
	}
	return File{Name: f.Name, Size: f.Size, PremiumOnly: f.PremOnly}, nil
}

// session opens a session in a fresh jar. /app sets the cookie that a
// download request needs.
func (c *Client) session(ctx context.Context) (*http.Client, error) {
	jar, _ := cookiejar.New(nil)
	hc := *c.hc
	hc.Jar = jar
	if _, err := c.call(ctx, &hc, http.MethodGet, "/app", "", "", nil, nil); err != nil {
		return nil, err
	}
	return &hc, nil
}

// account is the user /user/get describes.
type account struct {
	Email     string `json:"email"`
	Premium   bool   `json:"premium"`
	PremiumBy string `json:"premiumby"`
}

func (a account) read() (Account, error) {
	if !a.Premium {
		return Account{}, nil
	}
	if a.PremiumBy == "" {
		return Account{Premium: true}, nil
	}
	until, err := time.Parse(time.DateOnly, a.PremiumBy)
	if err != nil {
		return Account{}, fmt.Errorf("filecat: the premium's end %q does not read", a.PremiumBy)
	}
	return Account{Premium: true, Expiry: until}, nil
}

// Login signs email and password in and returns the session's cookies as
// the token the other calls go with.
func (c *Client) Login(ctx context.Context, email, password string) (string, Account, error) {
	hc, err := c.session(ctx)
	if err != nil {
		return "", Account{}, err
	}
	status, err := c.call(ctx, hc, http.MethodPost, "/user/signin", "", "", map[string]string{"email": email, "password": password}, nil)
	if status/100 == 4 && status != http.StatusTooManyRequests {
		return "", Account{}, errRefused
	}
	if err != nil {
		return "", Account{}, err
	}
	api, err := url.Parse(c.api)
	if err != nil {
		return "", Account{}, err
	}
	if !hasCookie(hc.Jar, api, sessionCookie) {
		return "", Account{}, errRefused
	}
	var cookies []string
	for _, ck := range hc.Jar.Cookies(api) {
		cookies = append(cookies, ck.Name+"="+ck.Value)
	}
	token := strings.Join(cookies, "; ")
	var a account
	if _, err := c.call(ctx, hc, http.MethodGet, "/user/get", "", "", nil, &a); err != nil {
		return "", Account{}, err
	}
	if !strings.EqualFold(a.Email, email) {
		return "", Account{}, errRefused
	}
	acct, err := a.read()
	return token, acct, err
}

func hasCookie(jar http.CookieJar, u *url.URL, name string) bool {
	for _, ck := range jar.Cookies(u) {
		if ck.Name == name && ck.Value != "" && ck.Value != "deleted" {
			return true
		}
	}
	return false
}

// Account reads the account behind the session token, which also proves the
// session still holds.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	var a account
	status, err := c.call(ctx, c.hc, http.MethodGet, "/user/get", token, "", nil, &a)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Account{}, errSignedOut
	case err != nil:
		return Account{}, err
	case a.Email == "":
		return Account{}, errSignedOut
	}
	return a.read()
}

// request is the state of a download request as /dwnldreq answers it.
type request struct {
	ID             int64  `json:"id"`
	State          string `json:"state"`
	WaitSec        int    `json:"wait_sec"`
	CaptchaNeeded  bool   `json:"captcha_needed"`
	CaptchaSiteKey string `json:"captcha_sitekey"`
	CaptchaSuccess *bool  `json:"captcha_success"`
	// Link is the file's address without its scheme.
	Link         string `json:"link"`
	RejectReason string `json:"reject_reason"`
	RejectMsg    string `json:"reject_msg"`
}

// download asks /dwnldreq about the file uid. id is the request to carry on,
// 0 for a new one, and token the answer to its captcha, "" for none.
func (c *Client) download(ctx context.Context, hc *http.Client, cookie, uid string, id int64, token string) (request, int, error) {
	body := struct {
		ID      *int64  `json:"id"`
		FileUID string  `json:"file_uid"`
		Captcha *string `json:"captcha_token"`
	}{FileUID: uid}
	if id != 0 {
		body.ID = &id
	}
	if token != "" {
		body.Captcha = &token
	}
	var r request
	status, err := c.call(ctx, hc, http.MethodPost, "/dwnldreq", cookie, pageURL(uid), body, &r)
	return r, status, err
}

// PremiumLink asks for the download link of the file uid on the session
// token, which a premium session gets without a countdown or a captcha.
func (c *Client) PremiumLink(ctx context.Context, uid, token string) (string, error) {
	r, status, err := c.download(ctx, c.hc, token, uid, 0, "")
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "", errSignedOut
	case err != nil:
		return "", err
	}
	if err := r.rejected(); err != nil {
		return "", err
	}
	if l := r.link(); l != "" {
		return l, nil
	}
	// A countdown or a captcha is what FileCat asks of a user it does not
	// count as premium.
	return "", errSignedOut
}

// link is the request's download address, "" while it has none.
func (r request) link() string {
	switch {
	case r.Link == "":
		return ""
	case strings.HasPrefix(r.Link, "http://"), strings.HasPrefix(r.Link, "https://"):
		return r.Link
	}
	return "https://" + r.Link
}

// Rejected is FileCat turning a download request down, with its words.
type Rejected struct {
	Reason string
	Msg    string
}

func (e *Rejected) Error() string {
	if e.Msg != "" {
		return "filecat: " + e.Msg
	}
	return "filecat: FileCat turned the download down (" + e.Reason + ")"
}

// limit reports whether FileCat turned the request down over a daily limit.
func (e *Rejected) limit() bool {
	return e.Reason == "ip_daily_downloads_limit" || e.Reason == "daily_downloads_traffic_limit"
}

func (r request) rejected() error {
	if r.RejectReason == "" && r.State != "rejected" {
		return nil
	}
	return &Rejected{Reason: r.RejectReason, Msg: r.RejectMsg}
}
