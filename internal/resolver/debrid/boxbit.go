package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// Boxbit speaks the API at api.boxbit.app, which has no public documentation.
// Calls, fields and error keys follow JDownloader's BoxbitApp.java.
type Boxbit struct {
	user string
	pass string
	base string
	hc   *http.Client

	// mu guards the session and is held across a login, so parallel unlocks
	// wait for one login instead of each sending their own.
	mu      loginLock
	token   string
	userID  string
	expires time.Time

	capMu sync.Mutex
	// chunkCaps is each host's max_chunks from its last unlock.
	chunkCaps map[string]int
}

func NewBoxbit(user, pass string) *Boxbit {
	return &Boxbit{
		user:      user,
		pass:      pass,
		base:      "https://api.boxbit.app",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second}),
		mu:        newLoginLock(),
		chunkCaps: map[string]int{},
	}
}

func (*Boxbit) ID() string    { return "boxbit" }
func (*Boxbit) Label() string { return "Boxbit" }

// boxbitRefusal is an answer Boxbit declined, named by its error keys or, for
// a refusal without any, by its HTTP status.
type boxbitRefusal struct {
	path   string
	status int
	keys   []string
	msg    string
}

func (e *boxbitRefusal) Error() string {
	var why string
	switch {
	case e.has("subscription_not_active"):
		why = "the subscription is not active"
	case e.has("user_missing_filehost"):
		why = "this hoster is not part of the subscription"
	case e.has("unsupported_filehost"):
		why = "Boxbit does not support this hoster"
	case e.has("filehost_unavailable"):
		why = "Boxbit cannot reach this hoster right now, try again later"
	case e.has("filehost_links_quota_exceeded"), e.has("filehost_traffic_quota_exceeded"):
		why = "the quota for this hoster is used up"
	case e.has("busy_worker"):
		why = "Boxbit is busy, try again shortly"
	case e.has("wrong_password"):
		why = "the file needs a password that was missing or wrong"
	case e.has("file_not_found"):
		why = "the file was not found, so the link is probably dead"
	case e.status == http.StatusUnauthorized && e.path == "/auth/login":
		why = "the email or password was refused"
	case e.status == http.StatusUnauthorized:
		why = "the session token was refused"
	case e.msg != "":
		why = e.msg
	default:
		why = fmt.Sprintf("refused without a reason (%d)", e.status)
	}
	return "boxbit " + e.path + ": " + why
}

func (e *boxbitRefusal) has(key string) bool {
	for _, k := range e.keys {
		if strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}

// boxbitSessionRefused reports whether a call failed on its token, which a
// fresh login cures.
func boxbitSessionRefused(err error) bool {
	var r *boxbitRefusal
	return errors.As(err, &r) && r.status == http.StatusUnauthorized && r.path != "/auth/login"
}

// call sends one request to target and returns the body of a successful
// answer. Errors name the call by path, which leaves out the user's uuid. A
// validation failure lists its keys per field rather than as a list, so only
// the list form names error keys.
func (b *Boxbit) call(ctx context.Context, method, path, target, token string, payload any) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.base+target, body)
	if err != nil {
		return nil, fmt.Errorf("boxbit %s: %w", path, httpx.StripURL(err))
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := b.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("boxbit %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("boxbit %s: %w", path, err)
	}
	var env struct {
		Message string          `json:"message"`
		Errors  json.RawMessage `json:"errors"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("boxbit %s: unreadable answer (%s)", path, resp.Status)
	}
	var keys []string
	_ = json.Unmarshal(env.Errors, &keys)
	if resp.StatusCode < 400 && len(keys) == 0 {
		return raw, nil
	}
	return nil, &boxbitRefusal{path: path, status: resp.StatusCode, keys: keys, msg: strings.TrimSpace(env.Message)}
}

// loginLocked trades the email and password for a token. b.mu must be held.
func (b *Boxbit) loginLocked(ctx context.Context) error {
	b.token, b.userID = "", ""
	if b.user == "" || b.pass == "" {
		return errors.New("boxbit: an email and a password are required")
	}
	raw, err := b.call(ctx, http.MethodPost, "/auth/login", "/auth/login", "", map[string]string{"email": b.user, "password": b.pass})
	if err != nil {
		return err
	}
	var got struct {
		User struct {
			UUID string `json:"uuid"`
		} `json:"user"`
		Auth struct {
			AccessToken string          `json:"access_token"`
			ExpiresIn   json.RawMessage `json:"expires_in"`
		} `json:"auth"`
	}
	_ = json.Unmarshal(raw, &got)
	if got.Auth.AccessToken == "" || got.User.UUID == "" {
		return errors.New("boxbit /auth/login: answered without a token")
	}
	b.token, b.userID = got.Auth.AccessToken, got.User.UUID
	b.expires = time.Now().Add(time.Duration(looseInt(got.Auth.ExpiresIn)) * time.Second)
	return nil
}

// session returns the token and user id, logging in first when there is no
// token, when it runs out within a minute, or when it equals stale, the token
// a call just had refused.
func (b *Boxbit) session(ctx context.Context, stale string) (token, userID string, err error) {
	if err := b.mu.lock(ctx); err != nil {
		return "", "", err
	}
	defer b.mu.unlock()
	if b.token == "" || b.token == stale || time.Until(b.expires) < time.Minute {
		if err := b.loginLocked(ctx); err != nil {
			return "", "", err
		}
	}
	return b.token, b.userID, nil
}

// authed sends a call for the logged-in user to /users/<uuid> plus path, and
// logs in again once when the token is refused.
func (b *Boxbit) authed(ctx context.Context, method, path, query string, payload any) ([]byte, error) {
	token, userID, err := b.session(ctx, "")
	if err != nil {
		return nil, err
	}
	target := func(userID string) string { return "/users/" + url.PathEscape(userID) + path + query }
	raw, err := b.call(ctx, method, "/users"+path, target(userID), token, payload)
	if !boxbitSessionRefused(err) {
		return raw, err
	}
	if token, userID, err = b.session(ctx, token); err != nil {
		return nil, err
	}
	return b.call(ctx, method, "/users"+path, target(userID), token, payload)
}

// Authenticate logs in afresh. It is exported for the credential check, so a
// cached token cannot vouch for a password that was changed since.
func (b *Boxbit) Authenticate(ctx context.Context) error {
	if err := b.mu.lock(ctx); err != nil {
		return err
	}
	defer b.mu.unlock()
	return b.loginLocked(ctx)
}

// boxbitSubscription is the current subscription from the user's details,
// nil when there is none.
type boxbitSubscription struct {
	IsActive  bool   `json:"is_active"`
	EndDate   string `json:"end_date"`
	Filehosts []struct {
		Details struct {
			Identifier string `json:"identifier"`
			Status     string `json:"status"`
		} `json:"details"`
	} `json:"filehosts"`
}

func (b *Boxbit) subscription(ctx context.Context) (*boxbitSubscription, error) {
	raw, err := b.authed(ctx, http.MethodGet, "/", "?with[]=subscription&with[]=current_subscription_filehosts", nil)
	if err != nil {
		return nil, err
	}
	var got struct {
		Subscription struct {
			Current *boxbitSubscription `json:"current"`
		} `json:"subscription"`
	}
	if json.Unmarshal(raw, &got) != nil {
		return nil, errors.New("boxbit /users/: unreadable answer")
	}
	return got.Subscription.Current, nil
}

// Hosts reads the hosters of the current subscription and looks up their
// domains in /filehosts/domains, which keys them by the same identifier. A
// hoster Boxbit does not mark as working is left out.
func (b *Boxbit) Hosts(ctx context.Context) (map[string]bool, error) {
	sub, err := b.subscription(ctx)
	if err != nil {
		return nil, err
	}
	if sub == nil || !sub.IsActive {
		return nil, errors.New("boxbit: the subscription is not active, so no hoster can be used")
	}
	raw, err := b.call(ctx, http.MethodGet, "/filehosts/domains", "/filehosts/domains", "", nil)
	if err != nil {
		return nil, err
	}
	var domains map[string][]string
	if json.Unmarshal(raw, &domains) != nil {
		return nil, errors.New("boxbit /filehosts/domains: unreadable answer")
	}
	set := map[string]bool{}
	for _, fh := range sub.Filehosts {
		if !strings.EqualFold(fh.Details.Status, "working") {
			continue
		}
		for _, d := range domains[fh.Details.Identifier] {
			// Lower-cased first, because NormalizeHost strips only a lower-case "www.".
			if d = NormalizeHost(strings.ToLower(d)); strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("boxbit: the subscription names no working hoster")
	}
	return set, nil
}

// HostLimit satisfies HostLimiter with the max_chunks of the host's last
// unlock. Before the first one a host gets one connection.
func (b *Boxbit) HostLimit(host string) int {
	b.capMu.Lock()
	defer b.capMu.Unlock()
	if n := b.chunkCaps[NormalizeHost(host)]; n > 0 {
		return n
	}
	return 1
}

// Unlock posts the link to the user's downloader.
func (b *Boxbit) Unlock(ctx context.Context, link string) (Direct, error) {
	raw, err := b.authed(ctx, http.MethodPost, "/downloader/request-file", "", map[string]string{"link": link})
	if err != nil {
		return Direct{}, err
	}
	var got struct {
		Link      string          `json:"link"`
		MaxChunks json.RawMessage `json:"max_chunks"`
	}
	_ = json.Unmarshal(raw, &got)
	if !strings.HasPrefix(got.Link, "http") {
		return Direct{}, errors.New("boxbit /users/downloader/request-file: no direct link returned")
	}
	if u, err := url.Parse(link); err == nil {
		if n := int(looseInt(got.MaxChunks)); n > 0 {
			b.capMu.Lock()
			b.chunkCaps[NormalizeHost(u.Hostname())] = n
			b.capMu.Unlock()
		}
	}
	return Direct{URL: got.Link}, nil
}

// Account reads the current subscription. Without an active one the account
// reads as free.
func (b *Boxbit) Account(ctx context.Context) (AccountInfo, error) {
	sub, err := b.subscription(ctx)
	if err != nil {
		return AccountInfo{}, err
	}
	if sub == nil || !sub.IsActive {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if end, err := time.Parse(time.RFC3339, strings.TrimSpace(sub.EndDate)); err == nil {
		info.ExpiresAt = end
	}
	return info, nil
}
