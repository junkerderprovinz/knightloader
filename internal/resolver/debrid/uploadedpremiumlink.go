package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// UploadedPremiumLink speaks the API at api.uploadedpremiumlink.net, which
// takes the API key as a form field on every POST. It has no public
// documentation; the calls, fields and error categories follow JDownloader's
// UploadedpremiumlinkNet.java and the answers the live API gives.
type UploadedPremiumLink struct {
	key  string
	base string
	hc   *http.Client
	// maxPoll caps the wait between two looks at a delayed link.
	maxPoll time.Duration
}

// NewUploadedPremiumLink takes the API key from
// https://www.uploadedpremiumlink.net/myaccount.
func NewUploadedPremiumLink(key string) *UploadedPremiumLink {
	return &UploadedPremiumLink{
		key:     key,
		base:    "https://api.uploadedpremiumlink.net/wp-json/api",
		hc:      httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		maxPoll: 15 * time.Second,
	}
}

func (*UploadedPremiumLink) ID() string    { return "uploadedpremiumlink" }
func (*UploadedPremiumLink) Label() string { return "Uploaded Premium Link" }

// uplRefusal is an answer with success false, named by its category.
type uplRefusal struct {
	path     string
	category string
	msg      string
}

func (e *uplRefusal) Error() string {
	var why string
	switch e.category {
	case "AUTH_MISSING_APIKEY", "AUTH_BAD_APIKEY":
		why = "the API key was refused"
	case "AUTH_USER_BANNED", "AUTH_IP_BANNED", "PROXY_NOT_ALLOWED":
		why = "the account or this address is blocked"
	case "LINK_GENERATION_LIMIT_EXCEEDED", "PREMIUM_TRAFFIC_UNAVAILABLE", "RATE_LIMIT_EXCEEDED",
		"TRAFFIC_LIMIT_EXCEEDED", "USER_QUOTA_EXCEEDED", "WEEKLY_LIMIT_EXCEEDED",
		"FREE_TRAFFIC_LIMIT_EXCEEDED", "FREE_USER_DAILY_LIMIT_EXCEEDED":
		why = "the account has reached a limit"
	case "HOSTER_DAILY_LIMIT_EXCEEDED", "HOSTER_MAINTENANCE", "HOSTER_NOT_AVAILABLE_BY_API",
		"HOSTER_TEMPORARILY_UNAVAILABLE", "UNSUPPORTED_HOSTER", "SERVER_TRAFFIC_LIMIT_REACHED":
		why = "this hoster is not available through Uploaded Premium Link right now"
	case "FILE_NOT_FOUND":
		why = "the file was not found, so the link is probably dead"
	case "LINK_PASS_PROTECTED":
		why = "the file is password protected"
	case "MUST_BE_PREMIUM", "LINK_THIRD_PARTY_PR_SUB_REQUIRED":
		why = "this file needs a premium account"
	default:
		why = "refused with " + e.category
	}
	if e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "uploadedpremiumlink " + e.path + ": " + why
}

// call posts form with the key to path and decodes the data of a successful
// answer into out.
func (u *UploadedPremiumLink) call(ctx context.Context, path string, form url.Values, out any) error {
	if u.key == "" {
		return errors.New("uploadedpremiumlink: an API key is required")
	}
	f := url.Values{"api_key": {u.key}}
	for k, v := range form {
		f[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.base+path, strings.NewReader(f.Encode()))
	if err != nil {
		return fmt.Errorf("uploadedpremiumlink %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := u.hc.Do(req)
	if err != nil {
		return fmt.Errorf("uploadedpremiumlink %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("uploadedpremiumlink %s: %w", path, err)
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("uploadedpremiumlink %s: unreadable answer (%s)", path, resp.Status)
	}
	if !env.Success {
		var why struct {
			Message  string `json:"message"`
			Category string `json:"category_error"`
		}
		_ = json.Unmarshal(env.Data, &why)
		return &uplRefusal{path: path, category: strings.TrimSpace(why.Category), msg: strings.TrimSpace(why.Message)}
	}
	if json.Unmarshal(env.Data, out) != nil {
		return fmt.Errorf("uploadedpremiumlink %s: unreadable answer", path)
	}
	return nil
}

// uplUser is the data of /user: the account and every hoster with its quotas.
type uplUser struct {
	ExpireDate        json.RawMessage `json:"expire_date_timestamp"`
	DailyTrafficLimit json.RawMessage `json:"daily_traffic_limit"`
	DailyTrafficUsed  json.RawMessage `json:"daily_traffic_used"`
	Hosters           []struct {
		Primary          string          `json:"primary_domain"`
		Alternatives     []string        `json:"alternatives_domain"`
		Status           string          `json:"status"`
		Type             string          `json:"type"`
		DailyQuotaLeft   json.RawMessage `json:"daily_quota_left"`
		WeeklyQuotaLeft  json.RawMessage `json:"weekly_quota_left"`
		DailyLinksLimit  json.RawMessage `json:"daily_links_limit"`
		DailyLinksUsed   json.RawMessage `json:"daily_links_used"`
		PercentUsed      json.RawMessage `json:"percentage_used"`
		WeeklyPercentUse json.RawMessage `json:"weekly_percentage_used"`
	} `json:"hosters"`
}

func (u uplUser) premium() bool {
	return time.Unix(looseInt(u.ExpireDate), 0).After(time.Now())
}

// Authenticate checks the key against /user.
func (u *UploadedPremiumLink) Authenticate(ctx context.Context) error {
	var got uplUser
	return u.call(ctx, "/user", nil, &got)
}

// Hosts reads the hosters from /user with all their domains. One that is
// offline, that a free account may not use, or whose daily or weekly quota is
// spent is left out.
func (u *UploadedPremiumLink) Hosts(ctx context.Context) (map[string]bool, error) {
	var got uplUser
	if err := u.call(ctx, "/user", nil, &got); err != nil {
		return nil, err
	}
	premium := got.premium()
	// These come as any JSON number, so a fraction has to read as well as a
	// whole one.
	num := func(raw json.RawMessage) int64 { n, _ := mydebridBytes(raw); return n }
	set := map[string]bool{}
	for _, h := range got.Hosters {
		switch {
		case strings.EqualFold(h.Status, "offline"),
			!premium && !strings.EqualFold(h.Type, "free"),
			num(h.DailyQuotaLeft) <= 0, num(h.WeeklyQuotaLeft) <= 0,
			num(h.DailyLinksUsed) >= num(h.DailyLinksLimit),
			num(h.PercentUsed) >= 100, num(h.WeeklyPercentUse) >= 100:
			continue
		}
		for _, name := range append([]string{h.Primary}, h.Alternatives...) {
			if d := NormalizeHost(name); d != "" && strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("uploadedpremiumlink /user: named no usable hosters")
	}
	return set, nil
}

// uplLink is the data of /generate_link_by_api and /check_delayed_link.
type uplLink struct {
	Link     string          `json:"link"`
	Delayed  json.RawMessage `json:"delayed"`
	Status   json.RawMessage `json:"status"`
	TimeLeft json.RawMessage `json:"time_left"`
}

// Unlock posts the link to /generate_link_by_api. A link the service has to
// prepare first comes back as a delayed id, which /check_delayed_link reports
// on: status 1 while it waits, 3 when it failed, anything else with the link.
func (u *UploadedPremiumLink) Unlock(ctx context.Context, link string) (Direct, error) {
	var got uplLink
	if err := u.call(ctx, "/generate_link_by_api", url.Values{"link": {link}}, &got); err != nil {
		return Direct{}, err
	}
	if id := megadebridString(got.Delayed); id != "" {
		for {
			got = uplLink{}
			if err := u.call(ctx, "/check_delayed_link", url.Values{"id": {id}}, &got); err != nil {
				return Direct{}, err
			}
			status := looseInt(got.Status)
			if status == 3 {
				return Direct{}, errors.New("uploadedpremiumlink: preparing the link failed")
			}
			if status != 1 {
				break
			}
			wait := min(time.Duration(max(looseInt(got.TimeLeft), 1))*time.Second, u.maxPoll)
			select {
			case <-ctx.Done():
				return Direct{}, fmt.Errorf("uploadedpremiumlink: the link is still being prepared: %w", ctx.Err())
			case <-time.After(wait):
			}
		}
	}
	if !strings.HasPrefix(got.Link, "http") {
		return Direct{}, errors.New("uploadedpremiumlink: no direct link returned")
	}
	return Direct{URL: got.Link}, nil
}

// Account reads /user: the premium end and the daily traffic allowance.
func (u *UploadedPremiumLink) Account(ctx context.Context) (AccountInfo, error) {
	var got uplUser
	if err := u.call(ctx, "/user", nil, &got); err != nil {
		return AccountInfo{}, err
	}
	info := AccountInfo{Tier: "free"}
	if got.premium() {
		info.Tier = "premium"
		info.ExpiresAt = time.Unix(looseInt(got.ExpireDate), 0).UTC()
	}
	if limit, _ := mydebridBytes(got.DailyTrafficLimit); limit > 0 {
		info.Traffic.LimitBytes = limit
		info.Traffic.UsedBytes, _ = mydebridBytes(got.DailyTrafficUsed)
	}
	return info, nil
}
