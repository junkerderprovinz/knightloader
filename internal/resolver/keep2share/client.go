package keep2share

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// maxBody caps how much of an answer is read. An answer about a hundred
// files is some 50 kilobytes.
const maxBody = 1 << 20

// maxBatch is as many files as getFilesInfo is asked about at once, as
// JDownloader's plugin asks.
const maxBatch = 100

// The answers that settle a download, whoever tries again. They leave out
// the site, which the backend names in front of them.
var (
	ErrGone       = errors.New("the file has been deleted or never existed")
	ErrBlocked    = errors.New("the file has been blocked")
	ErrNoLogin    = errors.New("no login is stored")
	ErrNotPremium = errors.New("the login has no premium, and KnightLoader downloads from here only on premium, leaving free downloads to JDownloader")
	// ErrRestricted is a file only some accounts may download, such as a
	// private one.
	ErrRestricted = errors.New("this account may not download the file")
	ErrTraffic    = errors.New("the account has no traffic left for today")
	ErrQuota      = errors.New("the account has reached its download limit for today")
	ErrDenied     = errors.New("downloads from this network are refused")
	// ErrBusy is the site asking for a pause after too many sign-ins.
	ErrBusy = errors.New("too many sign-ins, the site asks for a pause")
)

// errSession is a token the site has stopped taking. Signing in again cures it,
// so it ends a download only when a fresh token is turned away too.
var errSession = errors.New("the session ended again right after signing in")

// LoginError is the site turning the login down.
type LoginError = ownlogin.LoginError

// APIError is an answer of the API nothing else here explains, in the site's
// own words.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s (status %d, error %s)", e.Message, e.Status, e.Code)
}

// Client speaks to the API v2 of one site of the family.
type Client struct {
	hc  *http.Client
	api string
}

// NewClient asks the API at api, a Host's API outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{hc: hc, api: strings.TrimSuffix(api, "/")}
}

// Account is what the site says about a login. It names no traffic total.
type Account = ownlogin.Account

// File is what getFilesInfo says about one file.
type File struct {
	Name      string
	Size      int64
	Available bool
	Folder    bool
}

// expiry is the end of premium, which the API writes as Unix seconds, as an
// ISO time or as false for an account that never had premium.
type expiry time.Time

func (e *expiry) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case float64:
		if v > 0 {
			*e = expiry(time.Unix(int64(v), 0).UTC())
		}
	case string:
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return fmt.Errorf("the end of premium %q does not read: %w", v, err)
		}
		*e = expiry(t.UTC())
	}
	return nil
}

// Login signs in and reads the account the token belongs to. A captcha the
// sign-in asks for goes to ask, once, as JDownloader's plugin answers it, and
// turns the login down where ask is nil.
func (c *Client) Login(ctx context.Context, user, password string, ask func(hoster.Captcha) (string, error)) (string, Account, error) {
	var out struct {
		Token string `json:"auth_token"`
	}
	in := map[string]any{"username": user, "password": password}
	refusal, err := c.do(ctx, "login", in, &out)
	if code := captchaCode(refusal); code != 0 && ask != nil {
		if err := c.answerSignIn(ctx, code, in, ask); err != nil {
			return "", Account{}, err
		}
		refusal, err = c.do(ctx, "login", in, &out)
		if captchaCode(refusal) != 0 {
			return "", Account{}, errCaptchaRefused
		}
	}
	if refusal != nil {
		return "", Account{}, refusal.classify("login")
	}
	if err != nil {
		return "", Account{}, err
	}
	if out.Token == "" {
		return "", Account{}, errors.New("the sign-in was answered without a token")
	}
	acct, err := c.Account(ctx, out.Token)
	return out.Token, acct, err
}

// Account reads the account behind token, which also proves the token still
// works. The daily remainder is available_traffic. When the allowance comes
// back is quota_reset_at, quota_reset_at_ts or quota_reset_in, the same
// fields JDownloader's plugin reads.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	var raw map[string]json.RawMessage
	if err := c.call(ctx, "accountInfo", map[string]any{"auth_token": token}, &raw); err != nil {
		return Account{}, err
	}
	return accountFrom(raw, time.Now()), nil
}

// accountFrom reads one accountInfo answer. now decides whether premium is
// still running.
func accountFrom(raw map[string]json.RawMessage, now time.Time) Account {
	var end expiry
	if b, ok := raw["account_expires"]; ok {
		_ = end.UnmarshalJSON(b)
	}
	left, known := jsonInt(raw["available_traffic"])
	acct := Account{
		Premium:      time.Time(end).After(now),
		Expiry:       time.Time(end),
		TrafficLeft:  left,
		TrafficMax:   quotaMax(raw, left),
		TrafficKnown: known,
		QuotaReset:   quotaReset(raw, now),
	}
	return acct
}

// quotaMax is the daily allowance when the answer names one, in bytes.
func quotaMax(raw map[string]json.RawMessage, left int64) int64 {
	for _, key := range []string{"traffic_limit", "traffic_max", "max_traffic", "daily_traffic"} {
		n, ok := jsonInt(raw[key])
		if ok && n > left {
			return n
		}
	}
	return 0
}

// quotaReset is when the daily allowance comes back, or zero when the answer
// does not say. A count of seconds is measured from now.
func quotaReset(raw map[string]json.RawMessage, now time.Time) time.Time {
	for _, key := range []string{"quota_reset_at_ts", "quota_reset_at", "account_quota_reset_at_ts"} {
		if t, ok := jsonTime(raw[key]); ok {
			return t
		}
	}
	if n, ok := jsonInt(raw["quota_reset_in"]); ok && n > 0 {
		return now.Add(time.Duration(n) * time.Second).UTC()
	}
	if b, ok := raw["quota_reset_in"]; ok {
		var s string
		if json.Unmarshal(b, &s) == nil {
			if secs, err := strconv.ParseFloat(s, 64); err == nil && secs > 0 {
				return now.Add(time.Duration(secs * float64(time.Second))).UTC()
			}
			if t, ok := jsonTime(b); ok {
				return t
			}
		}
	}
	return time.Time{}
}

// jsonInt reads a JSON number or a numeric string. ok is false when the
// field is missing.
func jsonInt(b json.RawMessage) (int64, bool) {
	if len(b) == 0 || string(b) == "null" {
		return 0, false
	}
	var n int64
	if json.Unmarshal(b, &n) == nil {
		return n, true
	}
	var f float64
	if json.Unmarshal(b, &f) == nil {
		return int64(f), true
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i, true
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(f), true
		}
	}
	return 0, false
}

// jsonTime reads a Unix timestamp, in seconds or milliseconds, or a date.
func jsonTime(b json.RawMessage) (time.Time, bool) {
	n, ok := jsonInt(b)
	if ok {
		if n > 1e12 {
			return time.UnixMilli(n).UTC(), true
		}
		if n > 1e9 {
			return time.Unix(n, 0).UTC(), true
		}
		return time.Time{}, false
	}
	var s string
	if json.Unmarshal(b, &s) != nil || s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// Files reads what the API knows about up to maxBatch ids, which needs no
// login. An id the API does not know at all is missing from the map.
func (c *Client) Files(ctx context.Context, ids []string) (map[string]File, error) {
	var out struct {
		Files []struct {
			ID          string  `json:"id"`
			RequestedID string  `json:"requested_id"`
			Name        *string `json:"name"`
			Size        *int64  `json:"size"`
			Available   *bool   `json:"is_available"`
			Folder      *bool   `json:"is_folder"`
		} `json:"files"`
	}
	err := c.call(ctx, "getFilesInfo", map[string]any{"ids": ids}, &out)
	if errors.Is(err, ErrGone) {
		// The API refuses a question without a single valid id.
		return map[string]File{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := map[string]File{}
	for _, f := range out.Files {
		file := File{Available: f.Available != nil && *f.Available, Folder: f.Folder != nil && *f.Folder}
		if f.Name != nil {
			file.Name = *f.Name
		}
		if f.Size != nil {
			file.Size = *f.Size
		}
		files[f.ID] = file
		// A tracking id comes back under the file's own id.
		if f.RequestedID != "" {
			files[f.RequestedID] = file
		}
	}
	return files, nil
}

// Link asks for the download link of the file id.
func (c *Client) Link(ctx context.Context, token, id string) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	if err := c.call(ctx, "getUrl", map[string]any{"auth_token": token, "file_id": id}, &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", errors.New("the download was answered without a link")
	}
	return out.URL, nil
}

// answerSignIn has ask answer the captcha a sign-in was refused with, the
// image captcha or for code 33 a reCAPTCHA, and puts the answer into in.
func (c *Client) answerSignIn(ctx context.Context, code int, in map[string]any, ask func(hoster.Captcha) (string, error)) error {
	if code != 33 {
		challenge, image, err := c.captcha(ctx)
		if err != nil {
			return err
		}
		answer, err := ask(hoster.Captcha{Kind: hoster.Image, Image: image, PageURL: c.api})
		if err != nil {
			return err
		}
		in["captcha_challenge"], in["captcha_response"] = challenge, answer
		return nil
	}
	challenge, page, key, err := c.recaptcha(ctx)
	if err != nil {
		return err
	}
	token, err := ask(hoster.Captcha{Kind: hoster.Recaptcha, SiteKey: key, PageURL: page})
	if err != nil {
		return err
	}
	in["re_captcha_challenge"], in["re_captcha_response"] = challenge, token
	return nil
}

// siteKey finds the key of the reCAPTCHA on its page.
var siteKey = regexp.MustCompile(`(?:data-sitekey\s*=|sitekey["']?\s*:)\s*["']([\w-]{20,})["']`)

// recaptcha asks for a reCAPTCHA and reads the page it sits on for its key.
// The API names the page over http on the site's main domain, so the page is
// read where the API answers, which keeps it on https.
func (c *Client) recaptcha(ctx context.Context) (challenge, page, key string, err error) {
	var out struct {
		Challenge string `json:"challenge"`
		URL       string `json:"captcha_url"`
	}
	if err := c.call(ctx, "requestReCaptcha", map[string]any{}, &out); err != nil {
		return "", "", "", err
	}
	u, err := url.Parse(out.URL)
	if out.Challenge == "" || err != nil || u.Path == "" {
		return "", "", "", errors.New("requestReCaptcha was answered without a challenge and its page")
	}
	page = c.api + u.RequestURI()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return "", "", "", err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	html, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", "", "", err
	}
	m := siteKey.FindSubmatch(html)
	if resp.StatusCode != http.StatusOK || m == nil {
		return "", "", "", fmt.Errorf("the reCAPTCHA page answered %d without a key", resp.StatusCode)
	}
	return out.Challenge, page, string(m[1]), nil
}

// call posts in as JSON to an API method and decodes the answer into out.
func (c *Client) call(ctx context.Context, method string, in, out any) error {
	refusal, err := c.do(ctx, method, in, out)
	if refusal != nil {
		return refusal.classify(method)
	}
	return err
}

// do is call with a refusal left as the API wrote it.
func (c *Client) do(ctx context.Context, method string, in, out any) (*apiError, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+"/api/v2/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	var env struct {
		Status    string          `json:"status"`
		ErrorCode json.RawMessage `json:"errorCode"`
		Message   string          `json:"message"`
		Errors    []struct {
			Code          int    `json:"code"`
			TimeRemaining string `json:"timeRemaining"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, &APIError{Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
		}
		return nil, fmt.Errorf("%s answered with something that is not JSON", method)
	}
	if env.Status == "error" || resp.StatusCode != http.StatusOK {
		e := &apiError{status: resp.StatusCode, code: env.ErrorCode, message: env.Message}
		if len(env.Errors) > 0 {
			e.sub = env.Errors[0].Code
			// The seconds come as a decimal in a string.
			if secs, err := strconv.ParseFloat(env.Errors[0].TimeRemaining, 64); err == nil {
				e.wait = time.Duration(secs) * time.Second
			}
		}
		return e, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("the answer to %s does not read: %w", method, err)
	}
	return nil, nil
}

// apiError is a refusal as the API writes it. errorCode is mostly a number,
// and a word for the waits after too many captchas.
type apiError struct {
	status  int
	code    json.RawMessage
	sub     int
	message string
	// wait is the time a free download is asked to wait, 0 for none.
	wait time.Duration
}

// captchaCode is the errorCode of a refusal that asks for a captcha, 0 for
// none.
func captchaCode(e *apiError) int {
	var code int
	if e == nil || json.Unmarshal(e.code, &code) != nil {
		return 0
	}
	if code == 30 || code == 31 || code == 33 {
		return code
	}
	return 0
}

// classify reads a refusal of the API. Codes 21 and 42 only say the download
// is not possible, and the code in their errors list says why, in the same
// numbers the API uses on their own. Code 2 is a malformed request at status
// 400, which at a sign-in is the site holding the address off for a while,
// and spent traffic at 406.
func (e apiError) classify(method string) error {
	var code int
	if json.Unmarshal(e.code, &code) != nil {
		var word string
		_ = json.Unmarshal(e.code, &word)
		if strings.HasPrefix(word, "captcha_need_wait") {
			return ErrBusy
		}
		return &APIError{Status: e.status, Code: word, Message: e.message}
	}
	if (code == 21 || code == 42) && e.sub != 0 {
		code = e.sub
	}
	login := method == "login"
	switch {
	case code == 70:
		return &LoginError{Msg: "the login was turned down, so check the email address and password"}
	case code == 2 && e.status == http.StatusBadRequest && login:
		return ErrBusy
	case code == 2 && e.status == http.StatusBadRequest, code == 20, code == 23:
		return ErrGone
	case code == 22:
		return ErrBlocked
	case code == 2:
		return ErrTraffic
	case code == 1, code == 6:
		return ErrQuota
	case code == 3, code == 7:
		return ErrNotPremium
	case code == 4, code == 8, code == 9:
		return fmt.Errorf("%w (%s)", ErrRestricted, e.message)
	case login && (code == 30 || code == 31 || code == 33):
		return &LoginError{Captcha: true, Msg: "the sign-in asks for a captcha, which KnightLoader cannot answer, so sign in once on the site in a browser on this network and then switch the login off and on again"}
	case code == 10, code == 11, code == 30, code == 75:
		// A premium download asked for a captcha means the token was not
		// taken, as JDownloader's plugin found.
		return errSession
	case code == 71:
		return ErrBusy
	case code == 73, code == 77:
		return ErrDenied
	case code == 72, code == 74, code == 76:
		return &LoginError{Msg: "the login was turned down: " + e.message}
	}
	return &APIError{Status: e.status, Code: string(e.code), Message: e.message}
}
