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
	"sync"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// DropX speaks the API dropx.to keeps for download managers at dropx.to/api/jd,
// which has no public documentation. Calls, fields and status ranges follow
// JDownloader's DropxTo.java.
type DropX struct {
	key  string
	base string
	hc   *http.Client

	capMu sync.Mutex
	// chunkCaps is each host's maxChunks from the last host list, or 1 for a
	// host DropX cannot resume.
	chunkCaps map[string]int
}

// NewDropX takes the API key generated under Security on dropx.to.
func NewDropX(key string) *DropX {
	return &DropX{
		key:       strings.TrimSpace(key),
		base:      "https://dropx.to/api/jd",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second}),
		chunkCaps: map[string]int{},
	}
}

func (*DropX) ID() string    { return "dropx" }
func (*DropX) Label() string { return "DropX" }

// dropxRefusal is an answer with success false. DropX sorts its status codes
// into ranges: 1 to 50 the key, 51 to 100 the account, 101 to 200 the link.
// Its own messages are in Polish, so they are passed on only where the code
// alone says too little.
type dropxRefusal struct {
	path   string
	status int64
	msg    string
}

func (e *dropxRefusal) Error() string {
	var why string
	withMsg := false
	switch s := e.status; {
	case s >= 1 && s <= 50:
		why = "the API key was refused"
	case s >= 51 && s <= 100:
		why, withMsg = "the account cannot download right now", true
	case s == 101:
		why = "the file was not found, so the link is probably dead"
	case s == 110:
		why = "the file needs a password that was missing or wrong"
	case s == 102, s == 103, s == 105, s == 106:
		why = "DropX cannot use this hoster right now, try again later"
	case s == 0 && e.msg == "":
		why = "refused without a reason"
	default:
		why, withMsg = fmt.Sprintf("refused with status %d", s), true
	}
	if withMsg && e.msg != "" {
		why += " (" + e.msg + ")"
	}
	return "dropx " + e.path + ": " + why
}

// call posts form to path and returns the body of a successful answer.
func (x *DropX) call(ctx context.Context, path string, form url.Values) ([]byte, error) {
	if x.key == "" {
		return nil, errors.New("dropx: an API key is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("dropx %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+x.key)
	resp, err := x.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dropx %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("dropx %s: %w", path, err)
	}
	var env struct {
		Success bool            `json:"success"`
		Status  json.RawMessage `json:"status"`
		Msg     string          `json:"msg"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("dropx %s: unreadable answer (%s)", path, resp.Status)
	}
	if !env.Success {
		return nil, &dropxRefusal{path: path, status: looseInt(env.Status), msg: strings.TrimSpace(env.Msg)}
	}
	return raw, nil
}

// Hosts reads /hosts. A host DropX marks as not working is left out.
func (x *DropX) Hosts(ctx context.Context) (map[string]bool, error) {
	raw, err := x.call(ctx, "/hosts", url.Values{})
	if err != nil {
		return nil, err
	}
	var body struct {
		Hosts []json.RawMessage `json:"supportedhosts"`
	}
	_ = json.Unmarshal(raw, &body)
	set := map[string]bool{}
	caps := map[string]int{}
	for _, e := range body.Hosts {
		// Decoded one by one, so a malformed entry costs that host only.
		var h struct {
			Host      string `json:"host"`
			MaxChunks int    `json:"maxChunks"`
			Resumable *bool  `json:"resumable"`
			Working   *bool  `json:"currently_working"`
		}
		if json.Unmarshal(e, &h) != nil || (h.Working != nil && !*h.Working) {
			continue
		}
		// Lower-cased first, because NormalizeHost strips only a lower-case "www.".
		d := NormalizeHost(strings.ToLower(h.Host))
		if !strings.Contains(d, ".") {
			continue
		}
		set[d] = true
		chunks := h.MaxChunks
		if h.Resumable != nil && !*h.Resumable {
			chunks = 1
		}
		if chunks > 0 {
			caps[d] = chunks
		}
	}
	if len(set) == 0 {
		return nil, errors.New("dropx /hosts: named no working host")
	}
	x.capMu.Lock()
	x.chunkCaps = caps
	x.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the host's maxChunks. A host the list
// has not been read for gets one connection.
func (x *DropX) HostLimit(host string) int {
	x.capMu.Lock()
	defer x.capMu.Unlock()
	if n := x.chunkCaps[NormalizeHost(host)]; n > 0 {
		return n
	}
	return 1
}

// Unlock posts the link to /download.
func (x *DropX) Unlock(ctx context.Context, link string) (Direct, error) {
	raw, err := x.call(ctx, "/download", url.Values{"url": {link}})
	if err != nil {
		return Direct{}, err
	}
	var got struct {
		Data struct {
			Link string `json:"link"`
		} `json:"data"`
	}
	_ = json.Unmarshal(raw, &got)
	if !strings.HasPrefix(got.Data.Link, "http") {
		return Direct{}, errors.New("dropx /download: no direct link returned")
	}
	return Direct{URL: got.Data.Link}, nil
}

// Account reads /account. timeleft is the premium left in milliseconds, and
// the traffic figures are the day's.
func (x *DropX) Account(ctx context.Context) (AccountInfo, error) {
	raw, err := x.call(ctx, "/account", url.Values{})
	if err != nil {
		return AccountInfo{}, err
	}
	var got struct {
		Account struct {
			Type        string          `json:"type"`
			TrafficMax  json.RawMessage `json:"trafficmax_daily"`
			TrafficLeft json.RawMessage `json:"trafficleft"`
			TimeLeft    json.RawMessage `json:"timeleft"`
		} `json:"account"`
	}
	_ = json.Unmarshal(raw, &got)
	tier := strings.ToLower(strings.TrimSpace(got.Account.Type))
	if tier == "" || tier == "free" {
		return AccountInfo{Tier: "free"}, nil
	}
	info := AccountInfo{Tier: tier}
	if ms := looseInt(got.Account.TimeLeft); ms > 0 {
		info.ExpiresAt = time.Now().Add(time.Duration(ms) * time.Millisecond)
	}
	if limit, left := looseInt(got.Account.TrafficMax), looseInt(got.Account.TrafficLeft); limit > 0 {
		info.Traffic = TrafficInfo{UsedBytes: max(limit-left, 0), LimitBytes: limit}
	}
	return info, nil
}
