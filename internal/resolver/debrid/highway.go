package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// HighWay speaks high-way.me's apiV2.php and load.php, which have no public
// documentation, following JDownloader's HighWayCore.java. Every request
// carries the download-manager login High-Way shows as Basic authentication
// besides the cookie session.
type HighWay struct {
	user string
	pass string
	base string
	hc   *http.Client

	// mu makes parallel unlocks wait for one login instead of each sending
	// their own, and guards loggedIn.
	mu       loginLock
	loggedIn bool

	capMu sync.Mutex
	// chunkCaps is each host's chunks from the last host list, or 1 for a host
	// High-Way cannot resume.
	chunkCaps map[string]int
}

func NewHighWay(user, pass string) *HighWay {
	// The session lives in cookies, so the jar belongs to this account alone.
	jar, _ := cookiejar.New(nil)
	return &HighWay{
		user:      user,
		pass:      pass,
		base:      "https://high-way.me",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second, Jar: jar}),
		mu:        newLoginLock(),
		chunkCaps: map[string]int{},
	}
}

func (*HighWay) ID() string    { return "highway" }
func (*HighWay) Label() string { return "High-Way" }

// highwayCachePollEvery is the pause between two questions about a file
// High-Way is still fetching, when the answer does not name one. Tests
// shorten it.
var highwayCachePollEvery = 10 * time.Second

// highwayRefusal is an answer with a code other than 0. High-Way's own
// messages are in German, so they are passed on only where the code alone
// says too little.
type highwayRefusal struct {
	call string
	code int64
	msg  string
}

func (e *highwayRefusal) Error() string {
	var why string
	withMsg := false
	switch e.code {
	case 1:
		why = "the username or password was refused. High-Way shows the login for download managers at high-way.me/pages/cred/"
	case 2:
		why = "the session was refused"
	case 9:
		why = "the file was not found, so the link is probably dead"
	case 10:
		why = "High-Way cannot use this hoster right now, try again later"
	case 13:
		why = "the file needs a password that was missing or wrong"
	case 3, 5, 12:
		why, withMsg = "the account cannot download right now", true
	default:
		why, withMsg = fmt.Sprintf("refused with code %d", e.code), true
	}
	if withMsg && e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "high-way " + e.call + ": " + why
}

// highwayAnswer is the code and message every answer may carry. An answer
// with neither, or with code 0, succeeded.
type highwayAnswer struct {
	Code  json.RawMessage `json:"code"`
	Error string          `json:"error"`
}

func (a highwayAnswer) refusal(call string) error {
	msg := strings.TrimSpace(a.Error)
	if len(a.Code) == 0 || string(a.Code) == "null" {
		// Without a code only this one message is a refusal.
		if strings.EqualFold(msg, "UserOrPassInvalid") {
			return &highwayRefusal{call: call, code: 1}
		}
		return nil
	}
	if code := looseInt(a.Code); code != 0 {
		return &highwayRefusal{call: call, code: code, msg: msg}
	}
	return nil
}

// highwayLoggedOut reports whether a call failed because the session is gone,
// which a fresh login cures.
func highwayLoggedOut(err error) bool {
	var r *highwayRefusal
	return errors.As(err, &r) && r.code == 2
}

// do sends one request to target, a path with its query below base or a full
// URL, and decodes a successful answer into out.
func (h *HighWay) do(ctx context.Context, method, call, target string, form url.Values, out any) error {
	ref, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("high-way %s: %w", call, err)
	}
	base, _ := url.Parse(h.base)
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, base.ResolveReference(ref).String(), body)
	if err != nil {
		return fmt.Errorf("high-way %s: %w", call, httpx.StripURL(err))
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(h.user, h.pass)
	resp, err := h.hc.Do(req)
	if err != nil {
		return fmt.Errorf("high-way %s: %w", call, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("high-way %s: %w", call, httpx.StripURL(err))
	}
	var ans highwayAnswer
	if json.Unmarshal(raw, &ans) != nil {
		return fmt.Errorf("high-way %s: unreadable answer (%s)", call, resp.Status)
	}
	if err := ans.refusal(call); err != nil {
		return err
	}
	if out != nil {
		// The answer parsed as an object above, so a field of an unexpected
		// type only stays empty.
		_ = json.Unmarshal(raw, out)
	}
	return nil
}

// loginLocked opens a session. h.mu must be held.
func (h *HighWay) loginLocked(ctx context.Context) error {
	h.loggedIn = false
	if h.user == "" || h.pass == "" {
		return errors.New("high-way: a username and a password are required")
	}
	if err := h.do(ctx, http.MethodPost, "login", "/apiV2.php?login", url.Values{"user": {h.user}, "pass": {h.pass}}, nil); err != nil {
		return err
	}
	h.loggedIn = true
	return nil
}

// ensure logs in unless a session is open or force asks for a new one.
func (h *HighWay) ensure(ctx context.Context, force bool) error {
	if err := h.mu.lock(ctx); err != nil {
		return err
	}
	defer h.mu.unlock()
	if h.loggedIn && !force {
		return nil
	}
	return h.loginLocked(ctx)
}

// get sends a GET in the session, logging in again once when High-Way says
// the session is gone.
func (h *HighWay) get(ctx context.Context, call, target string, out any) error {
	if err := h.ensure(ctx, false); err != nil {
		return err
	}
	err := h.do(ctx, http.MethodGet, call, target, nil, out)
	if !highwayLoggedOut(err) {
		return err
	}
	if err := h.ensure(ctx, true); err != nil {
		return err
	}
	return h.do(ctx, http.MethodGet, call, target, nil, out)
}

// Authenticate logs in afresh. It is exported for the credential check, so an
// open session cannot vouch for a password that was changed since.
func (h *HighWay) Authenticate(ctx context.Context) error {
	return h.ensure(ctx, true)
}

// highwayAccount is the answer to apiV2.php?hoster&user.
type highwayAccount struct {
	Premium bool `json:"premium"`
	User    struct {
		PremiumUntil   json.RawMessage `json:"premium_bis"`
		PremiumTraffic json.RawMessage `json:"premium_traffic"`
		PremiumMax     json.RawMessage `json:"premium_max"`
		FreeTraffic    json.RawMessage `json:"free_traffic"`
		FreeLeft       json.RawMessage `json:"remain_free_traffic"`
	} `json:"user"`
	Hoster []json.RawMessage `json:"hoster"`
}

func (h *HighWay) account(ctx context.Context) (highwayAccount, error) {
	var acct highwayAccount
	err := h.get(ctx, "hoster", "/apiV2.php?hoster&user", &acct)
	return acct, err
}

// highwayNotHosters are entries of the hoster list that are features of
// High-Way's rather than file hosters.
var highwayNotHosters = map[string]bool{"beta": true, "tv recorder": true, "webdav": true, "usenet": true}

// Hosts reads the hoster list of the account. A hoster High-Way has switched
// off, or whose daily traffic is used up, is left out.
func (h *HighWay) Hosts(ctx context.Context) (map[string]bool, error) {
	acct, err := h.account(ctx)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	caps := map[string]int{}
	for _, e := range acct.Hoster {
		// Decoded one by one, so a malformed entry costs that host only.
		var hoster struct {
			Name      string          `json:"name"`
			Active    json.RawMessage `json:"active"`
			Chunks    json.RawMessage `json:"chunks"`
			Resume    json.RawMessage `json:"resume"`
			MaxDaily  json.RawMessage `json:"maxTrafficDaily"`
			LeftDaily json.RawMessage `json:"remainingTrafficDaily"`
		}
		if json.Unmarshal(e, &hoster) != nil || looseInt(hoster.Active) != 1 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(hoster.Name))
		d := NormalizeHost(name)
		if highwayNotHosters[name] || !strings.Contains(d, ".") {
			continue
		}
		// -1 stands for no daily cap.
		if left := looseInt(hoster.LeftDaily); looseInt(hoster.MaxDaily) > 0 && len(hoster.LeftDaily) > 0 && left != -1 && left <= 0 {
			continue
		}
		set[d] = true
		chunks := int(looseInt(hoster.Chunks))
		if looseInt(hoster.Resume) != 1 {
			chunks = 1
		}
		if chunks > 0 {
			caps[d] = chunks
		}
	}
	if len(set) == 0 {
		return nil, errors.New("high-way hoster: named no active hosts")
	}
	h.capMu.Lock()
	h.chunkCaps = caps
	h.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the host's chunks. A host the list has
// not been read for gets no opinion, since High-Way's own default, four
// chunks, sits above most engine settings anyway.
func (h *HighWay) HostLimit(host string) int {
	h.capMu.Lock()
	defer h.capMu.Unlock()
	return h.chunkCaps[NormalizeHost(host)]
}

// highwayLoad is the answer of load.php and of the cache poll it may name.
type highwayLoad struct {
	Download    string          `json:"download"`
	Cache       string          `json:"cache"`
	CacheStatus string          `json:"cacheStatus"`
	RetryIn     json.RawMessage `json:"retry_in_seconds"`
}

// Unlock asks load.php for the link. A file High-Way has to fetch into its
// own cache first comes back with a cache URL, which is asked until the file
// is there, for as long as ctx allows.
func (h *HighWay) Unlock(ctx context.Context, link string) (Direct, error) {
	var got highwayLoad
	if err := h.get(ctx, "load", "/load.php?"+url.Values{"json": {"1"}, "link": {link}}.Encode(), &got); err != nil {
		return Direct{}, err
	}
	if got.Cache != "" {
		var err error
		if got, err = h.awaitCache(ctx, got.Cache); err != nil {
			return Direct{}, err
		}
	}
	if !strings.HasPrefix(got.Download, "http") {
		return Direct{}, errors.New("high-way load: no direct link returned")
	}
	return Direct{URL: got.Download}, nil
}

// awaitCache asks the cache URL until its status is i or s, the two that mean
// the file is ready.
func (h *HighWay) awaitCache(ctx context.Context, target string) (highwayLoad, error) {
	late := func() error {
		return fmt.Errorf("high-way: the file did not reach High-Way's cache in time: %w", ctx.Err())
	}
	for {
		var got highwayLoad
		if err := h.get(ctx, "cache", target, &got); err != nil {
			if ctx.Err() != nil {
				return highwayLoad{}, late()
			}
			return highwayLoad{}, err
		}
		if s := strings.ToLower(got.CacheStatus); s == "i" || s == "s" {
			return got, nil
		}
		wait := highwayCachePollEvery
		if n := looseInt(got.RetryIn); n > 0 {
			wait = time.Duration(n) * time.Second
		}
		select {
		case <-ctx.Done():
			return highwayLoad{}, late()
		case <-time.After(wait):
		}
	}
}

// Account reads the plan, its end and the traffic. A premium account counts
// its premium traffic, a free one its daily free traffic.
func (h *HighWay) Account(ctx context.Context) (AccountInfo, error) {
	acct, err := h.account(ctx)
	if err != nil {
		return AccountInfo{}, err
	}
	info := AccountInfo{Tier: "free"}
	limit, left := looseInt(acct.User.FreeTraffic), looseInt(acct.User.FreeLeft)
	if acct.Premium {
		info.Tier = "premium"
		if until := looseInt(acct.User.PremiumUntil); until > 0 {
			info.ExpiresAt = time.Unix(until, 0)
		}
		limit, left = looseInt(acct.User.PremiumMax), looseInt(acct.User.PremiumTraffic)
	}
	if limit > 0 {
		info.Traffic = TrafficInfo{UsedBytes: max(limit-left, 0), LimitBytes: limit}
	}
	return info, nil
}
