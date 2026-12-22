package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// Rapids speaks the JSON API at api.rapids.pl, which is not documented.
// Calls and fields follow JDownloader's RapidsPl.java (revision 51818). The
// service fetches a link to its server before it hands out the direct link,
// and a file downloads over one connection without resuming.
type Rapids struct {
	user string
	pass string
	base string
	hc   *http.Client

	// mu guards token and since and is held across a login.
	mu    loginLock
	token string
	since time.Time

	pollEvery, pollFor time.Duration
}

func NewRapids(user, pass string) *Rapids {
	return &Rapids{
		user:      user,
		pass:      pass,
		base:      "https://api.rapids.pl/api",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		mu:        newLoginLock(),
		pollEvery: 5 * time.Second,
		pollFor:   100 * time.Second,
	}
}

func (*Rapids) ID() string    { return "rapids" }
func (*Rapids) Label() string { return "Rapids.pl" }

// rapidsTokenLife is how long a token is used before the next login.
const rapidsTokenLife = 45 * time.Minute

// rapidsRefusal is an answer with an HTTP error status.
type rapidsRefusal struct {
	path    string
	status  int
	message string
}

func (e *rapidsRefusal) Error() string {
	var why string
	switch e.status {
	case http.StatusUnauthorized:
		why = "the session token was refused"
		if e.path == "/auth/login" {
			why = "the username or password was refused"
		}
	case http.StatusForbidden:
		why = "the account cannot be used right now"
	case http.StatusLocked:
		why = "the login asks for a captcha; log in once on rapids.pl and try again"
	case http.StatusNotFound:
		why = "the file was not found"
	default:
		why = fmt.Sprintf("refused with HTTP %d", e.status)
	}
	if e.message != "" {
		why += " (" + e.message + ")"
	}
	return "rapids " + e.path + ": " + why
}

// call sends body as JSON, or a GET when it is nil, and decodes the answer
// into out.
func (r *Rapids) call(ctx context.Context, path, token string, body, out any) error {
	method, reader := http.MethodGet, io.Reader(nil)
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		method, reader = http.MethodPost, bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, reader)
	if err != nil {
		return fmt.Errorf("rapids %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Lang", "en")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return fmt.Errorf("rapids %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("rapids %s: %w", path, err)
	}
	if resp.StatusCode >= 400 {
		var env struct {
			Message json.RawMessage `json:"message"`
		}
		_ = json.Unmarshal(raw, &env)
		return &rapidsRefusal{path: path, status: resp.StatusCode, message: megadebridString(env.Message)}
	}
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("rapids %s: unreadable answer (%s)", path, resp.Status)
	}
	return nil
}

// loginLocked trades the login for a token. r.mu must be held.
func (r *Rapids) loginLocked(ctx context.Context) error {
	r.token = ""
	if r.user == "" || r.pass == "" {
		return errors.New("rapids: a username and a password are required")
	}
	var got struct {
		AccessToken string `json:"access_token"`
	}
	if err := r.call(ctx, "/auth/login", "", map[string]string{"username": r.user, "password": r.pass}, &got); err != nil {
		return err
	}
	if got.AccessToken == "" {
		return errors.New("rapids /auth/login: answered without a token")
	}
	r.token, r.since = got.AccessToken, time.Now()
	return nil
}

// session returns the token, logging in first when there is none, when it is
// old enough to renew or when it equals stale, the token a call just had
// refused.
func (r *Rapids) session(ctx context.Context, stale string) (string, error) {
	if err := r.mu.lock(ctx); err != nil {
		return "", err
	}
	defer r.mu.unlock()
	if r.token != "" && r.token != stale && time.Since(r.since) < rapidsTokenLife {
		return r.token, nil
	}
	if err := r.loginLocked(ctx); err != nil {
		return "", err
	}
	return r.token, nil
}

// authed sends a call with the token, logging in again once when it was
// refused.
func (r *Rapids) authed(ctx context.Context, path string, body, out any) error {
	token, err := r.session(ctx, "")
	if err != nil {
		return err
	}
	err = r.call(ctx, path, token, body, out)
	var refused *rapidsRefusal
	if !errors.As(err, &refused) || refused.status != http.StatusUnauthorized {
		return err
	}
	if token, err = r.session(ctx, token); err != nil {
		return err
	}
	return r.call(ctx, path, token, body, out)
}

// Authenticate logs in afresh, for the credential check.
func (r *Rapids) Authenticate(ctx context.Context) error {
	if err := r.mu.lock(ctx); err != nil {
		return err
	}
	defer r.mu.unlock()
	return r.loginLocked(ctx)
}

// Hosts reads /services, which needs no login, and keeps the active ones.
func (r *Rapids) Hosts(ctx context.Context) (map[string]bool, error) {
	var got struct {
		Data []struct {
			Active  *bool    `json:"is_active"`
			Domains []string `json:"domains"`
		} `json:"data"`
	}
	if err := r.call(ctx, "/services", "", nil, &got); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, s := range got.Data {
		if s.Active != nil && !*s.Active {
			continue
		}
		for _, d := range s.Domains {
			if d = NormalizeHost(strings.ToLower(d)); strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("rapids /services: named no active hosts")
	}
	return set, nil
}

// HostLimit satisfies HostLimiter with one connection for every host.
func (*Rapids) HostLimit(string) int { return 1 }

// The states /files/check-and-add reports for a file on Rapids' server.
const (
	rapidsReady  = 3
	rapidsFailed = 4
)

// Unlock posts the link to /files/check-and-add until the file on Rapids'
// server is ready. Posting it again asks about the same file rather than adding
// it twice.
func (r *Rapids) Unlock(ctx context.Context, link string) (Direct, error) {
	giveUp := time.Now().Add(r.pollFor)
	for {
		var got struct {
			Data []struct {
				File struct {
					Status struct {
						Code    json.RawMessage `json:"code"`
						Percent json.RawMessage `json:"percentages"`
					} `json:"status"`
					Download string `json:"download"`
				} `json:"file"`
			} `json:"data"`
		}
		if err := r.authed(ctx, "/files/check-and-add", map[string]string{"file": link}, &got); err != nil {
			return Direct{}, err
		}
		if len(got.Data) == 0 {
			return Direct{}, errors.New("rapids /files/check-and-add: answered without the file")
		}
		f := got.Data[0].File
		switch looseInt(f.Status.Code) {
		case rapidsReady:
			if !strings.HasPrefix(f.Download, "http") {
				return Direct{}, errors.New("rapids /files/check-and-add: no direct link returned")
			}
			return Direct{URL: f.Download}, nil
		case rapidsFailed:
			return Direct{}, errors.New("rapids /files/check-and-add: Rapids could not fetch the file from the hoster")
		}
		if time.Now().Add(r.pollEvery).After(giveUp) {
			return Direct{}, fmt.Errorf("rapids: the file is still on its way to Rapids' server (%d%%), try again later", looseInt(f.Status.Percent))
		}
		select {
		case <-ctx.Done():
			return Direct{}, ctx.Err()
		case <-time.After(r.pollEvery):
		}
	}
}

// Account reads /users. The account is premium when it reports its transfer in
// bytes; the transfer left is all it reports.
func (r *Rapids) Account(ctx context.Context) (AccountInfo, error) {
	var got struct {
		Transfer json.RawMessage `json:"transfer"`
		Data     struct {
			Transfer json.RawMessage `json:"transfer"`
		} `json:"data"`
	}
	if err := r.authed(ctx, "/users", nil, &got); err != nil {
		return AccountInfo{}, err
	}
	transfer := got.Transfer
	if len(transfer) == 0 {
		transfer = got.Data.Transfer
	}
	digits := strings.Trim(string(transfer), `"`)
	if digits == "" || strings.ContainsFunc(digits, func(c rune) bool { return c < '0' || c > '9' }) {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	// Only what is left is reported, so it becomes an allowance with nothing
	// spent, which reads back as the amount left.
	info.Traffic.LimitBytes = looseInt(transfer)
	return info, nil
}
