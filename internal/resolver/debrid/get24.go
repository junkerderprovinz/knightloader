package debrid

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// GeT24 speaks the API of get24.org, which has no public documentation.
// Calls and refusal reasons follow JDownloader's GeT24Org.java. There is no
// session: every call that needs the account sends the email with the
// SHA-256 of the password, never the password itself.
type GeT24 struct {
	user     string
	passHash string
	base     string
	hc       *http.Client

	capMu sync.Mutex
	// chunkCaps is each host's max_chunks from its last unlock.
	chunkCaps map[string]int
}

func NewGeT24(user, pass string) *GeT24 {
	var hash string
	if pass != "" {
		sum := sha256.Sum256([]byte(pass))
		hash = hex.EncodeToString(sum[:])
	}
	return &GeT24{
		user:      user,
		passHash:  hash,
		base:      "https://get24.org",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second}),
		chunkCaps: map[string]int{},
	}
}

func (*GeT24) ID() string    { return "get24" }
func (*GeT24) Label() string { return "GeT24" }

// get24Refusal is an answer with ok false, named by its reason.
type get24Refusal struct {
	path   string
	reason string
}

func (e *get24Refusal) Error() string {
	var why string
	switch strings.ToLower(e.reason) {
	case "invalid credentials", "missing credentials":
		why = "the email or password was refused"
	case "user not activated":
		why = "the account's email address is not confirmed yet"
	case "no transfer":
		why = "the day's traffic is used up"
	case "daily request limit exceeded":
		why = "the day's requests are used up"
	case "host daily limit exceeded":
		why = "the daily limit for this hoster is used up"
	case "host not supported", "host disabled":
		why = "GeT24 cannot use this hoster right now"
	case "premium required", "premiumx required":
		why = "this hoster needs a higher plan"
	case "file removed":
		why = "the file was not found, so the link is probably dead"
	case "wrong url":
		why = "GeT24 does not take this as a valid link"
	case "":
		why = "refused without a reason"
	default:
		why = e.reason
	}
	return "get24 " + e.path + ": " + why
}

// post sends form to path with the login and returns the body of a successful
// answer. Refusals come as HTTP 400, 403 or 429 with the same JSON body.
func (g *GeT24) post(ctx context.Context, path string, form url.Values) ([]byte, error) {
	if g.user == "" || g.passHash == "" {
		return nil, errors.New("get24: an email and a password are required")
	}
	form.Set("email", g.user)
	form.Set("passwd_sha256", g.passHash)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("get24 %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get24 %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("get24 %s: %w", path, err)
	}
	var env struct {
		OK     bool   `json:"ok"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("get24 %s: unreadable answer (%s)", path, resp.Status)
	}
	if !env.OK {
		return nil, &get24Refusal{path: path, reason: strings.TrimSpace(env.Reason)}
	}
	return raw, nil
}

// Authenticate sends the login to /api/login. It is exported for the
// credential check, since the host list answers without one.
func (g *GeT24) Authenticate(ctx context.Context) error {
	_, err := g.post(ctx, "/api/login", url.Values{})
	return err
}

// Hosts reads /api/hosts/enabled, a plain list of domains.
func (g *GeT24) Hosts(ctx context.Context) (map[string]bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+"/api/hosts/enabled", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := g.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get24 /api/hosts/enabled: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	var list []string
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&list) != nil {
		return nil, fmt.Errorf("get24 /api/hosts/enabled: unreadable answer (%s)", resp.Status)
	}
	set := map[string]bool{}
	for _, h := range list {
		// Lower-cased first, because NormalizeHost strips only a lower-case "www.".
		if d := NormalizeHost(strings.ToLower(h)); strings.Contains(d, ".") {
			set[d] = true
		}
	}
	if len(set) == 0 {
		return nil, errors.New("get24 /api/hosts/enabled: named no hosts")
	}
	return set, nil
}

// HostLimit satisfies HostLimiter with the max_chunks of the host's last
// unlock. Before the first one a host gets one connection.
func (g *GeT24) HostLimit(host string) int {
	g.capMu.Lock()
	defer g.capMu.Unlock()
	if n := g.chunkCaps[NormalizeHost(host)]; n > 0 {
		return n
	}
	return 1
}

// Unlock posts the link to /api/debrid/geturl.
func (g *GeT24) Unlock(ctx context.Context, link string) (Direct, error) {
	raw, err := g.post(ctx, "/api/debrid/geturl", url.Values{"link": {link}})
	if err != nil {
		return Direct{}, err
	}
	var got struct {
		URL       string          `json:"url"`
		MaxChunks json.RawMessage `json:"max_chunks"`
	}
	_ = json.Unmarshal(raw, &got)
	if !strings.HasPrefix(got.URL, "http") {
		return Direct{}, errors.New("get24 /api/debrid/geturl: no direct link returned")
	}
	if u, err := url.Parse(link); err == nil {
		if n := int(looseInt(got.MaxChunks)); n > 0 {
			g.capMu.Lock()
			g.chunkCaps[NormalizeHost(u.Hostname())] = n
			g.capMu.Unlock()
		}
	}
	return Direct{URL: got.URL}, nil
}

// Account reads the plan, its end and the traffic from /api/login. The
// traffic comes in GiB, in fields that older answers name without the unit.
// date_expire is in UTC.
func (g *GeT24) Account(ctx context.Context) (AccountInfo, error) {
	raw, err := g.post(ctx, "/api/login", url.Values{})
	if err != nil {
		return AccountInfo{}, err
	}
	var got struct {
		Plan       string   `json:"plan"`
		DateExpire string   `json:"date_expire"`
		LeftGiB    *float64 `json:"transfer_left_gib"`
		Left       *float64 `json:"transfer_left"`
		MaxGiB     *float64 `json:"transfer_max_gib"`
		Max        *float64 `json:"transfer_max"`
	}
	_ = json.Unmarshal(raw, &got)
	plan := strings.ToLower(strings.TrimSpace(got.Plan))
	if plan == "" {
		plan = "free"
	}
	info := AccountInfo{Tier: plan}
	if plan != "free" {
		for _, layout := range []string{time.DateTime, time.DateOnly} {
			if t, err := time.Parse(layout, strings.TrimSpace(got.DateExpire)); err == nil {
				info.ExpiresAt = t
				break
			}
		}
	}
	gib := func(a, b *float64) int64 {
		if a == nil {
			a = b
		}
		if a == nil || *a < 0 {
			return 0
		}
		return int64(*a * (1 << 30))
	}
	if limit, left := gib(got.MaxGiB, got.Max), gib(got.LeftGiB, got.Left); limit > 0 {
		info.Traffic = TrafficInfo{UsedBytes: max(limit-left, 0), LimitBytes: limit}
	}
	return info, nil
}
