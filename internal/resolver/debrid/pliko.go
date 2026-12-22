package debrid

import (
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

// Pliko speaks the API pliko.pl keeps for download managers under /jd2. It is
// not documented; calls, fields and status codes follow JDownloader's
// PlikoPl.java (revision 52936). The login buys a key that lasts a while, and
// a link is fetched to pliko.pl's server first, so an unlock waits for a job.
type Pliko struct {
	user string
	pass string
	base string
	hc   *http.Client

	// mu guards key and keyUntil and is held across a login.
	mu       loginLock
	key      string
	keyUntil time.Time

	capMu sync.Mutex
	// chunkCaps is each host's maxChunks from the last account read, or 1
	// for a host pliko.pl cannot resume.
	chunkCaps map[string]int

	jobMu sync.Mutex
	// jobs is the server job started for a link and not yet finished, so an
	// unlock tried again picks it up instead of paying for the file twice.
	jobs map[string]string

	// pollEvery is the wait between questions about a job when the answer
	// names none; pollFor bounds the whole wait, leaving the rest of the
	// unlock's time for the download to start.
	pollEvery, pollFor time.Duration
}

func NewPliko(user, pass string) *Pliko {
	return &Pliko{
		user:      user,
		pass:      pass,
		base:      "https://pliko.pl/jd2",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		mu:        newLoginLock(),
		chunkCaps: map[string]int{},
		jobs:      map[string]string{},
		pollEvery: 5 * time.Second,
		pollFor:   100 * time.Second,
	}
}

func (*Pliko) ID() string    { return "pliko" }
func (*Pliko) Label() string { return "pliko.pl" }

// plikoKeyMargin is how long before its end a key is renewed.
const plikoKeyMargin = 35 * time.Minute

// plikoAnswer is the envelope every call shares. A job still running comes
// back with success false and one of the waiting statuses.
type plikoAnswer struct {
	Success  bool            `json:"success"`
	Status   json.RawMessage `json:"status"`
	Msg      string          `json:"msg"`
	Data     json.RawMessage `json:"data"`
	JobID    json.RawMessage `json:"job_id"`
	Retry    json.RawMessage `json:"retry_in_seconds"`
	Progress json.RawMessage `json:"progress_percent"`
}

type plikoRefusal struct {
	path   string
	status int64
	msg    string
}

func (e *plikoRefusal) Error() string {
	var why string
	switch s := e.status; {
	case s >= 1 && s <= 3:
		why = "the username or password was refused"
	case s == 4:
		why = "the session key was refused"
	case s == 51:
		why = "the account cannot be used right now"
	case s == 101:
		why = "the request was incomplete"
	case s == 102 || s == 105:
		why = "the file was not found, so the link is probably dead"
	case s == 52 || s == 53 || s == 103 || s == 104 || s == 110:
		why = "this hoster is unavailable right now"
	case s == 109 || s == 113 || s == 114:
		why = "the download failed for now, try again later"
	case s >= 900:
		why = "pliko.pl had an internal error"
	default:
		why = "refused with status " + strconv.FormatInt(s, 10)
	}
	if e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "pliko " + e.path + ": " + why
}

// plikoWaiting reports whether status is one a job in progress answers with.
func plikoWaiting(status int64) bool {
	return status == 0 || status == 120 || status == 121
}

// call posts form to path. The key and the password travel in the body only,
// and errors leave the URL out as well.
func (p *Pliko) call(ctx context.Context, path string, form url.Values) (plikoAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return plikoAnswer{}, fmt.Errorf("pliko %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := p.hc.Do(req)
	if err != nil {
		return plikoAnswer{}, fmt.Errorf("pliko %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return plikoAnswer{}, fmt.Errorf("pliko %s: %w", path, err)
	}
	var ans plikoAnswer
	if json.Unmarshal(raw, &ans) != nil {
		return plikoAnswer{}, fmt.Errorf("pliko %s: unreadable answer (%s)", path, resp.Status)
	}
	if status := looseInt(ans.Status); !ans.Success && !plikoWaiting(status) {
		return plikoAnswer{}, &plikoRefusal{path: path, status: status, msg: strings.TrimSpace(ans.Msg)}
	}
	return ans, nil
}

// plikoAccount is the data of /account.php, which the login answers with
// too.
type plikoAccount struct {
	APIKey         string          `json:"apikey"`
	KeyLifetime    json.RawMessage `json:"apikey_expires_in_seconds"`
	Premium        bool            `json:"premium"`
	TrafficLeft    json.RawMessage `json:"trafficleft"`
	TrafficMax     json.RawMessage `json:"trafficmax"`
	TimeLeft       json.RawMessage `json:"timeleft"`
	SupportedHosts []struct {
		Host      string          `json:"host"`
		Domains   []string        `json:"domains"`
		MaxChunks json.RawMessage `json:"maxChunks"`
		Resumable *bool           `json:"resumable"`
		Working   *bool           `json:"currently_working"`
	} `json:"supportedhosts"`
}

// loginLocked trades the login for a key. p.mu must be held.
func (p *Pliko) loginLocked(ctx context.Context) error {
	p.key = ""
	if p.user == "" || p.pass == "" {
		return errors.New("pliko: a username and a password are required")
	}
	ans, err := p.call(ctx, "/account.php", url.Values{"login": {p.user}, "password": {p.pass}})
	if err != nil {
		return err
	}
	var acct plikoAccount
	_ = json.Unmarshal(ans.Data, &acct)
	if acct.APIKey == "" {
		return errors.New("pliko /account.php: answered without a key")
	}
	p.key = acct.APIKey
	p.keyUntil = time.Now().Add(time.Duration(looseInt(acct.KeyLifetime))*time.Second - plikoKeyMargin)
	return nil
}

// session returns the key, logging in first when there is none, when it is
// about to run out or when it equals stale, the key a call just had refused.
func (p *Pliko) session(ctx context.Context, stale string) (string, error) {
	if err := p.mu.lock(ctx); err != nil {
		return "", err
	}
	defer p.mu.unlock()
	if p.key != "" && p.key != stale && time.Now().Before(p.keyUntil) {
		return p.key, nil
	}
	if err := p.loginLocked(ctx); err != nil {
		return "", err
	}
	return p.key, nil
}

// authed sends a call with the key, logging in again once when the key was
// refused.
func (p *Pliko) authed(ctx context.Context, path string, form url.Values) (plikoAnswer, error) {
	key, err := p.session(ctx, "")
	if err != nil {
		return plikoAnswer{}, err
	}
	form.Set("apikey", key)
	ans, err := p.call(ctx, path, form)
	var r *plikoRefusal
	if !errors.As(err, &r) || r.status != 4 {
		return ans, err
	}
	if key, err = p.session(ctx, key); err != nil {
		return plikoAnswer{}, err
	}
	form.Set("apikey", key)
	return p.call(ctx, path, form)
}

// Authenticate logs in afresh, for the credential check.
func (p *Pliko) Authenticate(ctx context.Context) error {
	if err := p.mu.lock(ctx); err != nil {
		return err
	}
	defer p.mu.unlock()
	return p.loginLocked(ctx)
}

func (p *Pliko) account(ctx context.Context) (plikoAccount, error) {
	ans, err := p.authed(ctx, "/account.php", url.Values{})
	if err != nil {
		return plikoAccount{}, err
	}
	var acct plikoAccount
	if json.Unmarshal(ans.Data, &acct) != nil {
		return plikoAccount{}, errors.New("pliko /account.php: unreadable account")
	}
	return acct, nil
}

// Hosts reads the supported hosts from the account, leaving out those
// pliko.pl marks as not working.
func (p *Pliko) Hosts(ctx context.Context) (map[string]bool, error) {
	acct, err := p.account(ctx)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	caps := map[string]int{}
	for _, h := range acct.SupportedHosts {
		if h.Working != nil && !*h.Working {
			continue
		}
		chunks := int(looseInt(h.MaxChunks))
		if h.Resumable != nil && !*h.Resumable {
			chunks = 1
		}
		for _, d := range append([]string{h.Host}, h.Domains...) {
			d = NormalizeHost(strings.ToLower(d))
			if !strings.Contains(d, ".") {
				continue
			}
			set[d] = true
			if chunks > 0 {
				caps[d] = chunks
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("pliko /account.php: named no hosts")
	}
	p.capMu.Lock()
	p.chunkCaps = caps
	p.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the host's maxChunks. A host the list
// has not been read for gets one connection.
func (p *Pliko) HostLimit(host string) int {
	p.capMu.Lock()
	defer p.capMu.Unlock()
	if n := p.chunkCaps[NormalizeHost(host)]; n > 0 {
		return n
	}
	return 1
}

// Unlock starts a job for the link at /download.php, or picks up the one an
// earlier try started, and asks /status.php about it until the direct link
// is ready.
func (p *Pliko) Unlock(ctx context.Context, link string) (Direct, error) {
	p.jobMu.Lock()
	job := p.jobs[link]
	p.jobMu.Unlock()
	var ans plikoAnswer
	var err error
	if job == "" {
		ans, err = p.authed(ctx, "/download.php", url.Values{"link": {link}})
	} else {
		ans, err = p.authed(ctx, "/status.php", url.Values{"job_id": {job}})
	}
	giveUp := time.Now().Add(p.pollFor)
	for err == nil {
		var data struct {
			Ready     bool   `json:"ready"`
			DirectURL string `json:"direct_url"`
		}
		_ = json.Unmarshal(ans.Data, &data)
		if ans.Success || data.Ready {
			p.forget(link)
			if !strings.HasPrefix(data.DirectURL, "http") {
				return Direct{}, errors.New("pliko: the finished job named no direct link")
			}
			return Direct{URL: data.DirectURL}, nil
		}
		if job = megadebridString(ans.JobID); job == "" {
			return Direct{}, errors.New("pliko /download.php: answered without a job")
		}
		p.jobMu.Lock()
		p.jobs[link] = job
		p.jobMu.Unlock()
		wait := time.Duration(looseInt(ans.Retry)) * time.Second
		if wait <= 0 {
			wait = p.pollEvery
		}
		if time.Now().Add(wait).After(giveUp) {
			return Direct{}, fmt.Errorf("pliko: the file is still on its way to pliko.pl's server (%s%%), try again later", megadebridString(ans.Progress))
		}
		select {
		case <-ctx.Done():
			return Direct{}, ctx.Err()
		case <-time.After(wait):
		}
		ans, err = p.authed(ctx, "/status.php", url.Values{"job_id": {job}})
	}
	// A refused job is not picked up again, so the next try starts afresh.
	p.forget(link)
	return Direct{}, err
}

func (p *Pliko) forget(link string) {
	p.jobMu.Lock()
	delete(p.jobs, link)
	p.jobMu.Unlock()
}

// Account reads the plan, the traffic and the time left, which comes in
// milliseconds.
func (p *Pliko) Account(ctx context.Context) (AccountInfo, error) {
	acct, err := p.account(ctx)
	if err != nil {
		return AccountInfo{}, err
	}
	if !acct.Premium {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if ms := looseInt(acct.TimeLeft); ms > 0 {
		info.ExpiresAt = time.Now().Add(time.Duration(ms) * time.Millisecond).UTC()
	}
	if limit := looseInt(acct.TrafficMax); limit > 0 {
		info.Traffic.LimitBytes = limit
		info.Traffic.UsedBytes = max(limit-looseInt(acct.TrafficLeft), 0)
	}
	return info, nil
}
