package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// rapideoSite is one of the multihosters on the Rapideo platform. They share
// the JSON API under /api/rest and the host list at /clipboard.php, and differ
// only in the domain.
type rapideoSite struct {
	id, label, base string
}

var (
	rapideoNet  = rapideoSite{"rapideo", "Rapideo", "https://www.rapideo.net"}
	noPremiumPl = rapideoSite{"nopremium", "NoPremium", "https://www.nopremium.pl"}
	twojLimitPl = rapideoSite{"twojlimit", "TwojLimit", "https://www.twojlimit.pl"}
)

// Rapideo speaks the API of the Rapideo platform, which publishes no
// documentation. Endpoints, fields and error codes follow JDownloader's
// RapideoCore.java (revision 53273), which Rapideo and NoPremium extend;
// TwojLimit answers the same API on its own domain.
type Rapideo struct {
	site rapideoSite
	user string
	pass string
	base string
	hc   *http.Client

	// mu guards token and is held across a login, so parallel unlocks share
	// one login.
	mu    loginLock
	token string
}

func NewRapideo(user, pass string) *Rapideo   { return newRapideo(rapideoNet, user, pass) }
func NewNoPremium(user, pass string) *Rapideo { return newRapideo(noPremiumPl, user, pass) }
func NewTwojLimit(user, pass string) *Rapideo { return newRapideo(twojLimitPl, user, pass) }

func newRapideo(site rapideoSite, user, pass string) *Rapideo {
	return &Rapideo{
		site: site,
		user: user,
		pass: pass,
		base: site.base,
		hc:   httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		mu:   newLoginLock(),
	}
}

func (r *Rapideo) ID() string    { return r.site.id }
func (r *Rapideo) Label() string { return r.site.label }

// rapideoRefusal is an answer carrying an error code and a message. The code
// sits at the top for the account and inside "file" for a link.
type rapideoRefusal struct {
	site, path string
	code       int64
	message    string
	file       bool
}

func (e *rapideoRefusal) Error() string {
	var why string
	switch {
	case e.file && e.code == 15:
		why = "this hoster is not supported right now"
	case e.file:
		why = "the link was refused"
	case e.code == 1:
		why = "the session token was refused"
	case e.code == 3:
		why = "the username or password was refused"
	case e.code == 4:
		why = "the account cannot be used right now"
	default:
		why = "refused with code " + strconv.FormatInt(e.code, 10)
	}
	if e.message != "" {
		why += " (" + e.message + ")"
	}
	return e.site + " " + e.path + ": " + why
}

func rapideoTokenRefused(err error) bool {
	var r *rapideoRefusal
	return errors.As(err, &r) && !r.file && r.code == 1
}

// call posts body as JSON to path under /api/rest and decodes the answer into
// out. Every call carries the device and version fields the platform expects.
func (r *Rapideo) call(ctx context.Context, path string, body map[string]any, out any) error {
	body["device"] = "KnightLoader"
	body["version"] = buildinfo.Version
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+"/api/rest"+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.site.id, path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := r.hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.site.id, path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%s %s: %w", r.site.id, path, err)
	}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		File    *struct {
			Error   json.RawMessage `json:"error"`
			Message string          `json:"message"`
		} `json:"file"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("%s %s: unreadable answer (%s)", r.site.id, path, resp.Status)
	}
	// An error field counts only with a message beside it: code 0 with "No
	// authtoken provided" is a refusal too.
	if env.File != nil && len(env.File.Error) > 0 && env.File.Message != "" {
		return &rapideoRefusal{site: r.site.id, path: path, code: looseInt(env.File.Error), message: env.File.Message, file: true}
	}
	if len(env.Error) > 0 && env.Message != "" {
		return &rapideoRefusal{site: r.site.id, path: path, code: looseInt(env.Error), message: env.Message}
	}
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("%s %s: unreadable answer", r.site.id, path)
	}
	return nil
}

// loginLocked trades the login for a token. r.mu must be held.
func (r *Rapideo) loginLocked(ctx context.Context) error {
	r.token = ""
	if r.user == "" || r.pass == "" {
		return fmt.Errorf("%s: a username and a password are required", r.site.id)
	}
	var got struct {
		Logged    bool            `json:"logged"`
		Authtoken json.RawMessage `json:"authtoken"`
	}
	if err := r.call(ctx, "/login", map[string]any{"login": r.user, "password": r.pass}, &got); err != nil {
		return err
	}
	token := megadebridString(got.Authtoken)
	if !got.Logged || token == "" {
		return fmt.Errorf("%s /login: the username or password was refused", r.site.id)
	}
	r.token = token
	return nil
}

// session returns the cached token, logging in first when there is none or
// when it equals stale, the token a call just had refused.
func (r *Rapideo) session(ctx context.Context, stale string) (string, error) {
	if err := r.mu.lock(ctx); err != nil {
		return "", err
	}
	defer r.mu.unlock()
	if r.token != "" && r.token != stale {
		return r.token, nil
	}
	if err := r.loginLocked(ctx); err != nil {
		return "", err
	}
	return r.token, nil
}

// authed sends a call with the token, logging in again once when the token
// was refused.
func (r *Rapideo) authed(ctx context.Context, path string, body map[string]any, out any) error {
	token, err := r.session(ctx, "")
	if err != nil {
		return err
	}
	body["authtoken"] = token
	err = r.call(ctx, path, body, out)
	if !rapideoTokenRefused(err) {
		return err
	}
	if token, err = r.session(ctx, token); err != nil {
		return err
	}
	body["authtoken"] = token
	return r.call(ctx, path, body, out)
}

// Authenticate logs in afresh, so the credential check cannot pass on a token
// from a password that was changed since.
func (r *Rapideo) Authenticate(ctx context.Context) error {
	if err := r.mu.lock(ctx); err != nil {
		return err
	}
	defer r.mu.unlock()
	return r.loginLocked(ctx)
}

// Hosts reads /clipboard.php?json=3, the list the website shows, which needs
// no login.
func (r *Rapideo) Hosts(ctx context.Context) (map[string]bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+"/clipboard.php?json=3", nil)
	if err != nil {
		return nil, fmt.Errorf("%s /clipboard.php: %w", r.site.id, httpx.StripURL(err))
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s /clipboard.php: %w", r.site.id, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	var list []struct {
		Domains []string `json:"domains"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("%s /clipboard.php: unreadable answer (%s)", r.site.id, resp.Status)
	}
	set := map[string]bool{}
	for _, h := range list {
		for _, d := range h.Domains {
			if d = NormalizeHost(strings.ToLower(d)); strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("%s /clipboard.php: named no hosts", r.site.id)
	}
	return set, nil
}

// Unlock registers the link with /files/check, which answers with a hash,
// and trades the hash for the direct link at /files/download.
func (r *Rapideo) Unlock(ctx context.Context, link string) (Direct, error) {
	var checked struct {
		File struct {
			Hash json.RawMessage `json:"hash"`
		} `json:"file"`
	}
	if err := r.authed(ctx, "/files/check", map[string]any{"url": link}, &checked); err != nil {
		return Direct{}, err
	}
	hash := megadebridString(checked.File.Hash)
	if hash == "" {
		return Direct{}, fmt.Errorf("%s /files/check: answered without a file hash", r.site.id)
	}
	var got struct {
		File struct {
			URL string `json:"url"`
		} `json:"file"`
	}
	if err := r.authed(ctx, "/files/download", map[string]any{"hash": hash, "mode": "qnap"}, &got); err != nil {
		return Direct{}, err
	}
	if !strings.HasPrefix(got.File.URL, "http") {
		return Direct{}, fmt.Errorf("%s /files/download: no direct link returned", r.site.id)
	}
	return Direct{URL: got.File.URL}, nil
}

// Account reads /account. The platform sells transfer, so an account counts as
// premium while it has some left or a premium period runs. The transfer left is
// all it reports, in GB.
func (r *Rapideo) Account(ctx context.Context) (AccountInfo, error) {
	var got struct {
		Account struct {
			PremiumActive bool            `json:"premium_active"`
			TransferLeft  json.RawMessage `json:"transfer_left_gb"`
			BonusLeft     json.RawMessage `json:"bonus_left_gb"`
		} `json:"account"`
	}
	if err := r.authed(ctx, "/account", map[string]any{}, &got); err != nil {
		return AccountInfo{}, err
	}
	left := rapideoGB(got.Account.TransferLeft) + rapideoGB(got.Account.BonusLeft)
	if !got.Account.PremiumActive && left <= 0 {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	// Only what is left is reported, so it becomes an allowance with nothing
	// spent, which reads back as the amount left.
	info.Traffic.LimitBytes = int64(left * (1 << 30))
	return info, nil
}

// rapideoGB reads a GB figure sent as a number or as numeric text.
func rapideoGB(raw json.RawMessage) float64 {
	f, err := strconv.ParseFloat(megadebridString(raw), 64)
	if err != nil || f < 0 {
		return 0
	}
	return f
}
