package debrid

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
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

// Zapisz speaks the Zapisz.se API v1 with the key from the profile's API page.
// Calls, fields and error codes follow JDownloader's ZapiszSe.java (revision
// 54047). A link is added as a file on Zapisz.se, and its download answers
// 409 until the file is ready there.
type Zapisz struct {
	key  string
	base string
	hc   *http.Client

	mu sync.Mutex
	// files is the file added for a link and not yet handed out, so an unlock
	// tried again picks it up instead of adding the link twice.
	files map[string]int64
	// accountChunks is how many connections the account allows a download,
	// and chunkCaps the smaller count an unlock reported for a host.
	accountChunks int
	chunkCaps     map[string]int

	pollEvery, pollFor time.Duration
}

func NewZapisz(key string) *Zapisz {
	return &Zapisz{
		key:       key,
		base:      "https://zapisz.se/api/v1",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		files:     map[string]int64{},
		chunkCaps: map[string]int{},
		pollEvery: 3 * time.Second,
		pollFor:   100 * time.Second,
	}
}

func (*Zapisz) ID() string    { return "zapisz" }
func (*Zapisz) Label() string { return "Zapisz.se" }

type zapiszRefusal struct {
	path   string
	status int
	code   string
}

func (e *zapiszRefusal) Error() string {
	var why string
	switch {
	case e.code == "INVALID_API_KEY":
		why = "the API key is invalid or revoked"
	case e.status == http.StatusUnauthorized || e.status == http.StatusForbidden:
		why = "the API key was refused"
	case e.status == http.StatusTooManyRequests:
		why = "too many requests, try again in a minute"
	case e.status == http.StatusServiceUnavailable:
		why = "the API or the service is switched off for now"
	case e.status == http.StatusNotFound || e.status == http.StatusGone:
		why = "the file is gone from Zapisz.se"
	default:
		why = "refused with HTTP " + strconv.Itoa(e.status)
	}
	if e.code != "" && e.code != "INVALID_API_KEY" {
		why += " (" + e.code + ")"
	}
	return "zapisz " + e.path + ": " + why
}

// errZapiszNotReady is the 409 a download answers while the file is
// prepared.
var errZapiszNotReady = errors.New("the file is not ready yet")

// call sends body as JSON, or nothing when it is nil, and decodes the answer
// into out.
func (z *Zapisz) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, z.base+path, reader)
	if err != nil {
		return fmt.Errorf("zapisz %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+z.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		// A retried add must not add the link twice.
		id := make([]byte, 16)
		_, _ = rand.Read(id)
		req.Header.Set("Idempotency-Key", hex.EncodeToString(id))
	}
	resp, err := z.hc.Do(req)
	if err != nil {
		return fmt.Errorf("zapisz %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return errZapiszNotReady
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("zapisz %s: %w", path, err)
	}
	var env struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	jsonErr := json.Unmarshal(raw, &env)
	if env.Error != nil || resp.StatusCode >= 400 {
		r := &zapiszRefusal{path: path, status: resp.StatusCode}
		if env.Error != nil {
			r.code = env.Error.Code
		}
		return r
	}
	if jsonErr != nil || json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("zapisz %s: unreadable answer (%s)", path, resp.Status)
	}
	return nil
}

// Hosts reads /hosts and keeps the hosters that are both enabled and active.
func (z *Zapisz) Hosts(ctx context.Context) (map[string]bool, error) {
	var got struct {
		Hosts []struct {
			Domains []string `json:"domains"`
			Enabled bool     `json:"enabled"`
			Active  bool     `json:"active"`
		} `json:"hosts"`
	}
	if err := z.call(ctx, http.MethodGet, "/hosts", nil, &got); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, h := range got.Hosts {
		if !h.Enabled || !h.Active {
			continue
		}
		for _, d := range h.Domains {
			if d = NormalizeHost(strings.ToLower(d)); strings.Contains(d, ".") {
				set[d] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, errors.New("zapisz /hosts: named no active hosts")
	}
	return set, nil
}

// HostLimit satisfies HostLimiter: the smaller cap an unlock reported for the
// host, else the account's, else one connection.
func (z *Zapisz) HostLimit(host string) int {
	z.mu.Lock()
	defer z.mu.Unlock()
	if n := z.chunkCaps[NormalizeHost(host)]; n > 0 {
		return n
	}
	return max(z.accountChunks, 1)
}

// zapiszChunks is the download's connection count, one when it cannot resume.
func zapiszChunks(chunks json.RawMessage, resume *bool) int {
	if resume != nil && !*resume {
		return 1
	}
	return int(looseInt(chunks))
}

// Unlock adds the link at /files, or picks up the file an earlier try added,
// and asks for its download until Zapisz.se has the file ready.
func (z *Zapisz) Unlock(ctx context.Context, link string) (Direct, error) {
	z.mu.Lock()
	id, kept := z.files[link]
	z.mu.Unlock()
	if !kept {
		var added struct {
			Results []struct {
				Status    string          `json:"status"`
				FileID    json.RawMessage `json:"file_id"`
				ErrorCode string          `json:"error_code"`
			} `json:"results"`
		}
		if err := z.call(ctx, http.MethodPost, "/files", map[string][]string{"links": {link}}, &added); err != nil {
			return Direct{}, err
		}
		if len(added.Results) == 0 {
			return Direct{}, errors.New("zapisz /files: answered without a result")
		}
		res := added.Results[0]
		switch {
		case res.Status == "added" && looseInt(res.FileID) > 0:
			id = looseInt(res.FileID)
		case res.ErrorCode == "HOSTING-NOT-SUPPORTED":
			return Direct{}, errors.New("zapisz /files: this hoster is not supported")
		case strings.Contains(res.ErrorCode, "TRANSFER") || strings.Contains(res.ErrorCode, "BALANCE"):
			return Direct{}, fmt.Errorf("zapisz /files: not enough transfer left (%s)", res.ErrorCode)
		default:
			return Direct{}, fmt.Errorf("zapisz /files: the link was not added (%s)", cmp.Or(res.ErrorCode, res.Status))
		}
		z.mu.Lock()
		z.files[link] = id
		z.mu.Unlock()
	}
	path := "/files/" + strconv.FormatInt(id, 10) + "/download"
	giveUp := time.Now().Add(z.pollFor)
	for {
		var got struct {
			Download struct {
				URL    string          `json:"url"`
				Chunks json.RawMessage `json:"chunks"`
				Resume *bool           `json:"resume"`
			} `json:"download"`
		}
		err := z.call(ctx, http.MethodPost, path, nil, &got)
		if err == nil {
			z.forget(link)
			if !strings.HasPrefix(got.Download.URL, "http") {
				return Direct{}, fmt.Errorf("zapisz %s: no direct link returned", path)
			}
			z.rememberChunks(link, zapiszChunks(got.Download.Chunks, got.Download.Resume))
			return Direct{URL: got.Download.URL}, nil
		}
		if !errors.Is(err, errZapiszNotReady) {
			z.forget(link)
			return Direct{}, err
		}
		if time.Now().Add(z.pollEvery).After(giveUp) {
			return Direct{}, errors.New("zapisz: the file is still being prepared on Zapisz.se, try again later")
		}
		select {
		case <-ctx.Done():
			return Direct{}, ctx.Err()
		case <-time.After(z.pollEvery):
		}
	}
}

func (z *Zapisz) forget(link string) {
	z.mu.Lock()
	delete(z.files, link)
	z.mu.Unlock()
}

// rememberChunks keeps the smallest connection count an unlock reported for
// link's host.
func (z *Zapisz) rememberChunks(link string, n int) {
	u, err := url.Parse(link)
	if err != nil || n <= 0 {
		return
	}
	host := NormalizeHost(u.Hostname())
	z.mu.Lock()
	defer z.mu.Unlock()
	if cur, ok := z.chunkCaps[host]; !ok || n < cur {
		z.chunkCaps[host] = n
	}
}

// Account reads /account. Every key belongs to a paying account, so the tier
// is premium; the transfer balance is all it reports.
func (z *Zapisz) Account(ctx context.Context) (AccountInfo, error) {
	var got struct {
		Account struct {
			Balance json.RawMessage `json:"transfer_balance_bytes"`
		} `json:"account"`
		Download struct {
			Chunks json.RawMessage `json:"chunks"`
			Resume *bool           `json:"resume"`
		} `json:"download"`
	}
	if err := z.call(ctx, http.MethodGet, "/account", nil, &got); err != nil {
		return AccountInfo{}, err
	}
	z.mu.Lock()
	z.accountChunks = zapiszChunks(got.Download.Chunks, got.Download.Resume)
	z.mu.Unlock()
	info := AccountInfo{Tier: "premium"}
	// Only what is left is reported, so it becomes an allowance with nothing
	// spent, which reads back as the amount left.
	info.Traffic.LimitBytes = max(looseInt(got.Account.Balance), 0)
	return info, nil
}
