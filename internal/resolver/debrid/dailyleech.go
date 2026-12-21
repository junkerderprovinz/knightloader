package debrid

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// DailyLeech speaks the API under dailyleech.com/v2/api, which has no public
// documentation. Calls, fields and codes follow JDownloader's
// DailyleechCom.java: an unlock is a job that a bot works on, so the link is
// submitted, the job is asked about until it ends, and the file token it
// yields is traded for the download URL.
type DailyLeech struct {
	user string
	key  string
	base string
	hc   *http.Client
}

// NewDailyLeech takes the API username and API key that
// dailyleech.com/v2/jdownloader shows.
func NewDailyLeech(apiUser, apiKey string) *DailyLeech {
	return &DailyLeech{
		user: strings.TrimSpace(apiUser),
		key:  strings.TrimSpace(apiKey),
		base: "https://dailyleech.com/v2/api",
		hc:   httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second}),
	}
}

func (*DailyLeech) ID() string    { return "dailyleech" }
func (*DailyLeech) Label() string { return "DailyLeech" }

// dailyleechPollEvery is the pause between two questions about a job when the
// answer does not name one. Tests shorten it.
var dailyleechPollEvery = 5 * time.Second

// dailyleechRefusal is an answer with ok false, or a link the job could not
// fetch, named by its code.
type dailyleechRefusal struct {
	call    string
	code    string
	message string
}

func (e *dailyleechRefusal) Error() string {
	var why string
	switch e.code {
	case "AUTH_KEY":
		why = "the API username or API key was refused"
	case "FREE_ACCOUNT":
		why = "the account has no premium"
	case "RATE":
		why = "too many requests, try again in a minute"
	case "API_DISABLED":
		why = "the API is switched off for now"
	case "PENDING_LIMIT":
		why = "too many links are still being fetched"
	case "QUOTA":
		why = "the quota for this hoster is used up"
	case "DEAD_LINK", "dead":
		why = "the file was not found, so the link is probably dead"
	case "HOST_UNSUPPORTED", "unsupported":
		why = "DailyLeech does not support this hoster"
	case "UNAVAILABLE", "QUOTA_UNAVAILABLE", "CONFIG":
		why = "DailyLeech cannot fetch from this hoster right now, try again later"
	case "":
		why = "refused without a reason"
	default:
		why = "refused with " + e.code
		if e.message != "" {
			why += ": " + e.message
		}
	}
	return "dailyleech " + e.call + ": " + why
}

// dailyleechLink is one link of a job: its state, a code when it failed and
// the file token when it is done.
type dailyleechLink struct {
	State   string `json:"state"`
	Code    string `json:"code"`
	Message string `json:"message"`
	File    struct {
		Token string `json:"token"`
	} `json:"file"`
}

// refusal names a failed link by its code, or by its state when the job left
// the code off.
func (l dailyleechLink) refusal(call string) error {
	code := l.Code
	if code == "" {
		code = l.State
	}
	return &dailyleechRefusal{call: call, code: code, message: strings.TrimSpace(l.Message)}
}

// call posts params with the credentials as JSON to endpoint and returns the
// data of a successful answer. A submit that no link of survived says why in
// the first link.
func (d *DailyLeech) call(ctx context.Context, endpoint string, params map[string]any, idempotency string) (json.RawMessage, error) {
	if d.user == "" || d.key == "" {
		return nil, errors.New("dailyleech: an API username and an API key are required")
	}
	body := map[string]any{"apiusername": d.user, "apikey": d.key}
	for k, v := range params {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+"/v1/"+endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("dailyleech %s: %w", endpoint, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if idempotency != "" {
		req.Header.Set("Idempotency-Key", idempotency)
	}
	resp, err := d.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dailyleech %s: %w", endpoint, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("dailyleech %s: %w", endpoint, err)
	}
	var env struct {
		OK      bool             `json:"ok"`
		Code    json.RawMessage  `json:"code"`
		Message string           `json:"message"`
		Data    json.RawMessage  `json:"data"`
		Links   []dailyleechLink `json:"links"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("dailyleech %s: unreadable answer (%s)", endpoint, resp.Status)
	}
	if env.OK {
		return env.Data, nil
	}
	code := megadebridString(env.Code)
	if code == "NO_GOOD_LINK" && len(env.Links) > 0 {
		return nil, env.Links[0].refusal(endpoint)
	}
	return nil, &dailyleechRefusal{call: endpoint, code: code, message: strings.TrimSpace(env.Message)}
}

// Hosts reads the public host list. A host DailyLeech marks offline is left
// out.
func (d *DailyLeech) Hosts(ctx context.Context) (map[string]bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+"/hosts.php", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := d.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dailyleech hosts.php: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	var body struct {
		OK   bool `json:"ok"`
		Data struct {
			Hosts []struct {
				Host   string `json:"host"`
				Online bool   `json:"online"`
			} `json:"hosts"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body) != nil || !body.OK {
		return nil, fmt.Errorf("dailyleech hosts.php: unreadable answer (%s)", resp.Status)
	}
	set := map[string]bool{}
	for _, h := range body.Data.Hosts {
		// Lower-cased first, because NormalizeHost strips only a lower-case "www.".
		if host := NormalizeHost(strings.ToLower(h.Host)); h.Online && strings.Contains(host, ".") {
			set[host] = true
		}
	}
	if len(set) == 0 {
		return nil, errors.New("dailyleech hosts.php: named no host that is online")
	}
	return set, nil
}

// Unlock submits the link as a job, waits for the bot to finish it for as
// long as ctx allows, and trades the file token for the download URL. The
// idempotency key makes a submit that is sent twice one job.
func (d *DailyLeech) Unlock(ctx context.Context, link string) (Direct, error) {
	idem := make([]byte, 16)
	_, _ = rand.Read(idem)
	data, err := d.call(ctx, "submit.php", map[string]any{"links": []string{link}}, hex.EncodeToString(idem))
	if err != nil {
		return Direct{}, err
	}
	var job struct {
		JobID json.RawMessage `json:"job_id"`
	}
	_ = json.Unmarshal(data, &job)
	id := megadebridString(job.JobID)
	if id == "" {
		return Direct{}, errors.New("dailyleech submit.php: answered without a job")
	}
	token, err := d.await(ctx, id)
	if err != nil {
		return Direct{}, err
	}
	data, err = d.call(ctx, "file.php", map[string]any{"token": token}, "")
	if err != nil {
		return Direct{}, err
	}
	var file struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(data, &file)
	if !strings.HasPrefix(file.URL, "http") {
		return Direct{}, errors.New("dailyleech file.php: no direct link returned")
	}
	return Direct{URL: file.URL}, nil
}

// await asks about job id until it is done or failed and returns the file
// token of its link.
func (d *DailyLeech) await(ctx context.Context, id string) (string, error) {
	late := func() error {
		return fmt.Errorf("dailyleech: the bot did not finish the link in time: %w", ctx.Err())
	}
	for {
		data, err := d.call(ctx, "job.php", map[string]any{"job_id": id}, "")
		if err != nil {
			if ctx.Err() != nil {
				return "", late()
			}
			return "", err
		}
		var job struct {
			State     string           `json:"state"`
			Code      string           `json:"code"`
			Message   string           `json:"message"`
			PollAfter json.RawMessage  `json:"poll_after_seconds"`
			Links     []dailyleechLink `json:"links"`
		}
		if json.Unmarshal(data, &job) != nil {
			return "", errors.New("dailyleech job.php: unreadable answer")
		}
		if job.State == "done" || job.State == "failed" {
			if len(job.Links) == 0 {
				return "", &dailyleechRefusal{call: "job.php", code: job.Code, message: strings.TrimSpace(job.Message)}
			}
			l := job.Links[0]
			if l.State == "done" && l.File.Token != "" {
				return l.File.Token, nil
			}
			if l.Code == "" {
				l.Code, l.Message = job.Code, job.Message
			}
			return "", l.refusal("job.php")
		}
		wait := dailyleechPollEvery
		if n := looseInt(job.PollAfter); n > 0 {
			wait = time.Duration(n) * time.Second
		}
		select {
		case <-ctx.Done():
			return "", late()
		case <-time.After(wait):
		}
	}
}

// Account reads me.php. premium_until is in UTC+7. The quota is only the
// traffic left, which has no ceiling to set it against, so Traffic is filled
// only for a premium account without one.
func (d *DailyLeech) Account(ctx context.Context) (AccountInfo, error) {
	data, err := d.call(ctx, "me.php", nil, "")
	if err != nil {
		return AccountInfo{}, err
	}
	var me struct {
		Premium      bool            `json:"premium"`
		PremiumUntil string          `json:"premium_until"`
		Quota        json.RawMessage `json:"quota"`
	}
	_ = json.Unmarshal(data, &me)
	if !me.Premium {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: "premium"}
	if until, err := time.Parse("2006-01-02 15:04:05 -0700", strings.TrimSpace(me.PremiumUntil)+" +0700"); err == nil {
		info.ExpiresAt = until
	}
	if q := strings.TrimSpace(string(me.Quota)); q == "" || q == "null" {
		info.Traffic.Unlimited = true
	}
	return info, nil
}
