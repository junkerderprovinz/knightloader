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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// Rapidb speaks the JSON API behind rapidb.it's web app, which is not
// documented. Calls, fields and error codes follow JDownloader's RapidbIt.java
// (revision 50303). A link is fetched to Rapidb's server first and the direct
// link shows up on the file once it is there, so an unlock waits for it.
type Rapidb struct {
	email string
	pass  string
	base  string
	hc    *http.Client

	// mu guards token and is held across a login.
	mu    loginLock
	token string

	fileMu sync.Mutex
	// files is the server file started for a link and not yet handed out, so
	// an unlock tried again picks it up instead of paying for it twice.
	files map[string]string

	pollEvery, pollFor time.Duration
}

func NewRapidb(email, pass string) *Rapidb {
	return &Rapidb{
		email:     email,
		pass:      pass,
		base:      "https://rapidb.it/api",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		mu:        newLoginLock(),
		files:     map[string]string{},
		pollEvery: 10 * time.Second,
		pollFor:   100 * time.Second,
	}
}

func (*Rapidb) ID() string    { return "rapidb" }
func (*Rapidb) Label() string { return "Rapidb.it" }

type rapidbRefusal struct {
	path string
	code int64
}

func (e *rapidbRefusal) Error() string {
	var why string
	switch e.code {
	case 105:
		why = "this address is banned after too many failed logins"
	case 106:
		why = "the session token was refused"
	case 107:
		why = "the account may not use this call"
	case 108:
		why = "the request held characters the API does not take"
	default:
		why = "refused with error " + strconv.FormatInt(e.code, 10)
	}
	return "rapidb " + e.path + ": " + why
}

// call sends body as JSON, or a GET when it is nil, and decodes the answer
// into out. Refusals come with an HTTP error status and an error code in the
// body, so the body decides.
func (r *Rapidb) call(ctx context.Context, path, token string, body any, out any) error {
	method, reader := http.MethodGet, io.Reader(nil)
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		method, reader = http.MethodPost, bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, reader)
	path, _, _ = strings.Cut(path, "?")
	if err != nil {
		return fmt.Errorf("rapidb %s: %w", path, httpx.StripURL(err))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Auth", token)
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return fmt.Errorf("rapidb %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("rapidb %s: %w", path, err)
	}
	var env struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("rapidb %s: unreadable answer (%s)", path, resp.Status)
	}
	if code := looseInt(env.Error); code != 0 {
		return &rapidbRefusal{path: path, code: code}
	}
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("rapidb %s: unreadable answer", path)
	}
	return nil
}

// loginLocked trades the email and password for a token that does not
// expire. r.mu must be held.
func (r *Rapidb) loginLocked(ctx context.Context) error {
	r.token = ""
	if r.email == "" || r.pass == "" {
		return errors.New("rapidb: an email address and a password are required")
	}
	var got struct {
		AccessToken string `json:"access_token"`
	}
	err := r.call(ctx, "/users/login", "", map[string]any{
		"email": r.email, "password": r.pass, "googleauth": nil, "never_expires": true,
	}, &got)
	var refused *rapidbRefusal
	if errors.As(err, &refused) && refused.code != 105 {
		return fmt.Errorf("rapidb /users/login: the email address or password was refused (error %d)", refused.code)
	}
	if err != nil {
		return err
	}
	if got.AccessToken == "" {
		return errors.New("rapidb /users/login: answered without a token")
	}
	r.token = got.AccessToken
	return nil
}

// session returns the token, logging in first when there is none or when it
// equals stale, the token a call just had refused.
func (r *Rapidb) session(ctx context.Context, stale string) (string, error) {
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

// authed sends a call with the token, logging in again once when it was
// refused.
func (r *Rapidb) authed(ctx context.Context, path string, body, out any) error {
	token, err := r.session(ctx, "")
	if err != nil {
		return err
	}
	err = r.call(ctx, path, token, body, out)
	var refused *rapidbRefusal
	if !errors.As(err, &refused) || refused.code != 106 {
		return err
	}
	if token, err = r.session(ctx, token); err != nil {
		return err
	}
	return r.call(ctx, path, token, body, out)
}

// Authenticate logs in afresh, for the credential check.
func (r *Rapidb) Authenticate(ctx context.Context) error {
	if err := r.mu.lock(ctx); err != nil {
		return err
	}
	defer r.mu.unlock()
	return r.loginLocked(ctx)
}

// rapidbConfig is the part of /system/config the client reads: the hosters
// with their state, and the plans with their free allowance.
type rapidbConfig struct {
	Levels []struct {
		Name       string          `json:"name"`
		PointsFree json.RawMessage `json:"points_free_mb"`
	} `json:"levels"`
	Filehostings []struct {
		Name    string          `json:"name"`
		Status  json.RawMessage `json:"status"`
		Domains []string        `json:"domains"`
	} `json:"filehostings"`
}

// Hosts reads the hosters of /system/config, which needs no login, and keeps
// those with status 1, the ones working.
func (r *Rapidb) Hosts(ctx context.Context) (map[string]bool, error) {
	var cfg rapidbConfig
	if err := r.call(ctx, "/system/config", "", nil, &cfg); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, h := range cfg.Filehostings {
		if looseInt(h.Status) != 1 {
			continue
		}
		for _, d := range h.Domains {
			if d = NormalizeHost(strings.ToLower(d)); strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("rapidb /system/config: named no working hosts")
	}
	return set, nil
}

// Unlock queues the link with /services/downloadfile, or picks up the file an
// earlier try queued, and reads the file from /files until it carries its
// download link.
func (r *Rapidb) Unlock(ctx context.Context, link string) (Direct, error) {
	r.fileMu.Lock()
	id := r.files[link]
	r.fileMu.Unlock()
	if id == "" {
		var added struct {
			FileID json.RawMessage `json:"file_id"`
		}
		err := r.authed(ctx, "/services/downloadfile", map[string]any{
			"url": link, "group_id": time.Now().Unix(), "notif_db": false, "notif_email": false,
		}, &added)
		if err != nil {
			return Direct{}, err
		}
		if id = megadebridString(added.FileID); id == "" {
			return Direct{}, errors.New("rapidb /services/downloadfile: answered without a file id")
		}
		r.fileMu.Lock()
		r.files[link] = id
		r.fileMu.Unlock()
	}
	q := url.Values{"id": {id}, "sort": {"id"}, "order": {"asc"}, "offset": {"0"}, "limit": {"1"}}
	giveUp := time.Now().Add(r.pollFor)
	for {
		var got struct {
			Result []struct {
				DownloadURL string          `json:"download_url"`
				Percent     json.RawMessage `json:"download_percent"`
			} `json:"result"`
		}
		if err := r.authed(ctx, "/files?"+q.Encode(), nil, &got); err != nil {
			r.forget(link)
			return Direct{}, err
		}
		progress := "0"
		if len(got.Result) > 0 {
			if dl := got.Result[0].DownloadURL; strings.HasPrefix(dl, "http") {
				r.forget(link)
				return Direct{URL: dl}, nil
			}
			progress = megadebridString(got.Result[0].Percent)
		}
		if time.Now().Add(r.pollEvery).After(giveUp) {
			return Direct{}, fmt.Errorf("rapidb: the file is still on its way to Rapidb's server (%s%%), try again later", progress)
		}
		select {
		case <-ctx.Done():
			return Direct{}, ctx.Err()
		case <-time.After(r.pollEvery):
		}
	}
}

func (r *Rapidb) forget(link string) {
	r.fileMu.Lock()
	delete(r.files, link)
	r.fileMu.Unlock()
}

// Account reads /users/me and the plans of /system/config. Plan 0 is the free
// one. The transfer left is the points bought plus the plan's free megabytes
// less what of those is used.
func (r *Rapidb) Account(ctx context.Context) (AccountInfo, error) {
	var user struct {
		LevelID    json.RawMessage `json:"level_id"`
		Points     json.RawMessage `json:"points"`
		PointsUsed json.RawMessage `json:"points_free_used"`
	}
	if err := r.authed(ctx, "/users/me", nil, &user); err != nil {
		return AccountInfo{}, err
	}
	level := looseInt(user.LevelID)
	if level <= 0 {
		return AccountInfo{Tier: "free"}, nil
	}
	var cfg rapidbConfig
	if err := r.call(ctx, "/system/config", "", nil, &cfg); err != nil {
		return AccountInfo{}, err
	}
	left := looseInt(user.Points) - looseInt(user.PointsUsed)
	if int(level) <= len(cfg.Levels) {
		left += looseInt(cfg.Levels[level-1].PointsFree) * 1000 * 1000
	}
	info := AccountInfo{Tier: "premium"}
	// Only what is left is reported, so it becomes an allowance with nothing
	// spent, which reads back as the amount left.
	info.Traffic.LimitBytes = max(left, 0)
	return info, nil
}
