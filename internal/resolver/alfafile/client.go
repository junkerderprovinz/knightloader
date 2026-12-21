package alfafile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Only the documentation was seen of the calls that need a login, and of the
// link checker only the row of a file that is not there: its row of a file
// that is there is read as the table's header names it, URL, name, size and
// status.

// DefaultSite is where the API and the link checker answer.
const DefaultSite = "https://alfafile.net"

// maxBody caps how much of an answer is read. The link checker's page with
// fifty rows is under 40 kilobytes.
const maxBody = 1 << 20

// maxChecked is as many links as the link checker takes at once.
const maxChecked = 50

// The answers that settle a download, whoever tries again.
var (
	ErrGone       = errors.New("alfafile: the file has been deleted or never existed")
	ErrNoLogin    = errors.New("alfafile: no Alfafile login is stored")
	ErrNotPremium = errors.New("alfafile: the login has no premium, and KnightLoader downloads Alfafile only on premium")
	ErrTraffic    = errors.New("alfafile: the account has no traffic left")
	ErrBusy       = errors.New("alfafile: Alfafile says the file is unavailable for now")
	// errExpired is a token the API does not take.
	errExpired = errors.New("alfafile: Alfafile no longer takes the session")
)

// LoginError is Alfafile turning the login down.
type LoginError = ownlogin.LoginError

// Account is what Alfafile says about a login.
type Account = ownlogin.Account

// APIError is an answer of the API nothing else here explains, in
// Alfafile's own words.
type APIError struct {
	Status  int
	Details string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("alfafile: %s (status %d)", e.Details, e.Status)
}

// Client speaks to Alfafile's API and link checker.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient asks site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// user is the account as user/login and user/info describe it.
type user struct {
	IsPremium   bool   `json:"is_premium"`
	PremiumEnds *int64 `json:"premium_end_time"`
	Traffic     struct {
		Total int64 `json:"total"`
		Left  int64 `json:"left"`
	} `json:"traffic"`
}

func (u user) account() Account {
	a := Account{Premium: u.IsPremium, TrafficLeft: u.Traffic.Left, TrafficMax: u.Traffic.Total, TrafficKnown: true}
	if u.PremiumEnds != nil && *u.PremiumEnds > 0 {
		a.Expiry = time.Unix(*u.PremiumEnds, 0).UTC()
	}
	return a
}

// Login signs the login in and reads its account, returning the token the
// other calls go with.
func (c *Client) Login(ctx context.Context, login, password string) (string, Account, error) {
	var out struct {
		Token string `json:"token"`
		User  user   `json:"user"`
	}
	if err := c.call(ctx, "user/login", url.Values{"login": {login}, "password": {password}}, &out); err != nil {
		return "", Account{}, err
	}
	if out.Token == "" {
		return "", Account{}, errors.New("alfafile: the sign-in was answered without a token")
	}
	return out.Token, out.User.account(), nil
}

// Account reads the account behind token.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	var out struct {
		User user `json:"user"`
	}
	if err := c.call(ctx, "user/info", url.Values{"token": {token}}, &out); err != nil {
		return Account{}, err
	}
	return out.User.account(), nil
}

// File is what file/info says about one file.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// File reads the file id on the session token.
func (c *Client) File(ctx context.Context, token, id string) (File, error) {
	var out struct {
		File File `json:"file"`
	}
	err := c.call(ctx, "file/info", url.Values{"file_id": {id}, "token": {token}}, &out)
	return out.File, err
}

// Link asks for the download link of the file id on the session token.
func (c *Client) Link(ctx context.Context, token, id string) (string, error) {
	var out struct {
		URL string `json:"download_url"`
	}
	if err := c.call(ctx, "file/download", url.Values{"file_id": {id}, "token": {token}}, &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", errors.New("alfafile: the download was answered without a link")
	}
	return out.URL, nil
}

// call posts form to an API method and decodes the answer's response into
// out. The API puts its own status in the body, next to the response.
func (c *Client) call(ctx context.Context, method string, form url.Values, out any) error {
	status, raw, err := c.post(ctx, "/api/v1/"+method, form)
	if err != nil {
		return fmt.Errorf("alfafile: %s: %w", method, err)
	}
	var env struct {
		Response json.RawMessage `json:"response"`
		Status   int             `json:"status"`
		Details  string          `json:"details"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		if status != http.StatusOK {
			return &APIError{Status: status, Details: http.StatusText(status)}
		}
		return fmt.Errorf("alfafile: %s answered with something that is not JSON", method)
	}
	if env.Status != http.StatusOK {
		return classify(env.Status, env.Details)
	}
	if err := json.Unmarshal(env.Response, out); err != nil {
		return fmt.Errorf("alfafile: the answer to %s does not read: %w", method, err)
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+path, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, httpx.StripURL(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, httpx.StripURL(err)
	}
	return resp.StatusCode, raw, nil
}

var againIn = regexp.MustCompile(`(?i)again in (\d+) minutes?`)

// classify reads a refusal of the API by its status and the words of its
// details.
func classify(status int, details string) error {
	d := strings.ToLower(details)
	switch {
	case status == http.StatusUnauthorized && strings.Contains(d, "token"):
		return errExpired
	case status == http.StatusUnauthorized:
		return &LoginError{Msg: "alfafile: Alfafile turned the login down, so check the email address and password"}
	case status == http.StatusNotFound:
		return ErrGone
	case status == http.StatusConflict && strings.Contains(d, "temporarily unavailable"):
		return ErrBusy
	case status == http.StatusConflict:
		wait := time.Hour
		if m := againIn.FindStringSubmatch(details); m != nil {
			n, _ := strconv.Atoi(m[1])
			wait = time.Duration(n) * time.Minute
		}
		return &ownlogin.PauseError{Wait: wait, Msg: "alfafile: " + details}
	}
	return &APIError{Status: status, Details: details}
}

// checked is one row of the link checker.
type checked struct {
	gone bool
	name string
	size int64
}

var (
	rowPattern  = regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellPattern = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	altPattern  = regexp.MustCompile(`alt="([^"]*)"`)
)

// Check has the link checker look at up to maxChecked links and returns its
// rows by link.
func (c *Client) Check(ctx context.Context, links []string) (map[string]checked, error) {
	status, raw, err := c.post(ctx, "/link_checker", url.Values{"links": {strings.Join(links, "\n")}})
	if err != nil {
		return nil, fmt.Errorf("alfafile: link checker: %w", err)
	}
	if status != http.StatusOK {
		return nil, &APIError{Status: status, Details: "the link checker did not answer"}
	}
	rows := map[string]checked{}
	for _, row := range rowPattern.FindAllStringSubmatch(string(raw), -1) {
		cells := cellPattern.FindAllStringSubmatch(row[1], -1)
		if len(cells) < 5 {
			continue
		}
		link, ok := Normalize(strings.TrimSpace(html.UnescapeString(cells[1][1])))
		if !ok {
			continue
		}
		r := checked{name: strings.TrimSpace(html.UnescapeString(cells[2][1])), size: sizeOf(cells[3][1])}
		if m := altPattern.FindStringSubmatch(cells[4][1]); m != nil && strings.EqualFold(m[1], "Not found") {
			r = checked{gone: true}
		}
		rows[link] = r
	}
	return rows, nil
}

var sizePattern = regexp.MustCompile(`(?i)([\d.,]+)\s*([KMGT]?B)`)

// sizeOf reads a size as the site writes it, such as "1.5 GB", and 0 for
// anything else.
func sizeOf(s string) int64 {
	m := sizePattern.FindStringSubmatch(html.UnescapeString(s))
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if err != nil {
		return 0
	}
	shift := strings.Index("BKMGT", strings.ToUpper(m[2][:1]))
	return int64(v * float64(int64(1)<<(10*shift)))
}
