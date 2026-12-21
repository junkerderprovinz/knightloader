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

// Prembox speaks the user API at prembox.com/uapi, which has no public
// documentation. Every call posts the website's login and password; the
// paths, fields and error words follow JDownloader's PremboxCom.java and the
// answers the live API gives.
type Prembox struct {
	user string
	pass string
	base string
	hc   *http.Client

	capMu sync.Mutex
	// chunkCaps is each host's maxChunks from the last /supportedHosts, or 1
	// for a host Prembox cannot resume.
	chunkCaps map[string]int
}

func NewPrembox(user, pass string) *Prembox {
	return &Prembox{
		user:      user,
		pass:      pass,
		base:      "https://prembox.com/uapi",
		hc:        httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second}),
		chunkCaps: map[string]int{},
	}
}

func (*Prembox) ID() string    { return "prembox" }
func (*Prembox) Label() string { return "Prembox" }

// premboxRefusal is an answer with success false, named by its error word.
type premboxRefusal struct {
	path   string
	word   string
	detail string
}

func (e *premboxRefusal) Error() string {
	var why string
	switch strings.ToLower(e.word) {
	case "loginfailed", "invalidloginorpassword":
		why = "the login was refused"
	case "filenotfound":
		why = "the file was not found, so the link is probably dead"
	case "invalidaccount":
		why = "this account cannot download this file"
	case "invalidurl":
		why = "Prembox does not take this link"
	case "toomanyconcurrentdownloads":
		why = "this account runs too many downloads at once"
	case "notpossibletodownload":
		why = "Prembox cannot download this file right now, try again later"
	default:
		why = "refused with " + e.word
	}
	if e.detail != "" {
		why += ": " + e.detail
	}
	return "prembox " + e.path + ": " + why
}

// call posts form to path, with the login added when signed is set, and
// returns the data of a successful answer.
func (p *Prembox) call(ctx context.Context, path string, form url.Values, signed bool) (json.RawMessage, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if signed {
		if p.user == "" || p.pass == "" {
			return nil, errors.New("prembox: a login and a password are required")
		}
		f := url.Values{"login": {p.user}, "pass": {p.pass}}
		for k, v := range form {
			f[k] = v
		}
		method, body = http.MethodPost, strings.NewReader(f.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, body)
	if err != nil {
		return nil, fmt.Errorf("prembox %s: %w", path, httpx.StripURL(err))
	}
	if signed {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("prembox %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("prembox %s: %w", path, err)
	}
	var env struct {
		Success bool            `json:"success"`
		Error   string          `json:"error"`
		Descr   []string        `json:"errorDescr"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil, fmt.Errorf("prembox %s: unreadable answer (%s)", path, resp.Status)
	}
	if !env.Success {
		r := &premboxRefusal{path: path, word: strings.TrimSpace(env.Error)}
		if len(env.Descr) > 0 {
			r.detail = strings.TrimSpace(env.Descr[0])
		}
		return nil, r
	}
	return env.Data, nil
}

// Authenticate posts the login to /login.
func (p *Prembox) Authenticate(ctx context.Context) error {
	_, err := p.call(ctx, "/login", nil, true)
	return err
}

// Hosts reads /supportedHosts, which needs no login. A host Prembox has
// switched off is left out, and so is one it serves only after fetching the
// file to its own servers, since Unlock asks for direct downloads only.
func (p *Prembox) Hosts(ctx context.Context) (map[string]bool, error) {
	raw, err := p.call(ctx, "/supportedHosts", nil, false)
	if err != nil {
		return nil, err
	}
	var list []struct {
		Host       string          `json:"host"`
		MaxChunks  json.RawMessage `json:"maxChunks"`
		Resumable  bool            `json:"resumable"`
		TurnedOff  json.RawMessage `json:"tmpTurnedOff"`
		ServerOnly json.RawMessage `json:"serverOnly"`
	}
	_ = json.Unmarshal(raw, &list)
	set := map[string]bool{}
	caps := map[string]int{}
	for _, h := range list {
		d := NormalizeHost(h.Host)
		// tmpTurnedOff reads backwards: The live list sends 1 for switched on.
		if d == "" || !strings.Contains(d, ".") || looseInt(h.TurnedOff) == 0 || looseInt(h.ServerOnly) == 1 {
			continue
		}
		set[d] = true
		chunks := int(looseInt(h.MaxChunks))
		if !h.Resumable {
			chunks = 1
		}
		if chunks > 0 {
			caps[d] = chunks
		}
	}
	if len(set) == 0 {
		return nil, errors.New("prembox /supportedHosts: named no working hosts")
	}
	p.capMu.Lock()
	p.chunkCaps = caps
	p.capMu.Unlock()
	return set, nil
}

// HostLimit satisfies HostLimiter with the host's maxChunks, and 0 for a host
// the list has not been read for.
func (p *Prembox) HostLimit(host string) int {
	p.capMu.Lock()
	defer p.capMu.Unlock()
	return p.chunkCaps[NormalizeHost(host)]
}

// Unlock posts the link to /downloadLink in direct mode, the one that answers
// at once.
func (p *Prembox) Unlock(ctx context.Context, link string) (Direct, error) {
	raw, err := p.call(ctx, "/downloadLink", url.Values{"url": {link}, "directDownload": {"1"}}, true)
	if err != nil {
		return Direct{}, err
	}
	var got struct {
		DownloadLink string `json:"downloadLink"`
	}
	_ = json.Unmarshal(raw, &got)
	if !strings.HasPrefix(got.DownloadLink, "http") {
		return Direct{}, errors.New("prembox /downloadLink: no direct link returned")
	}
	return Direct{URL: got.DownloadLink}, nil
}

// premboxTraffic is one of the two traffic pools an account holds.
type premboxTraffic struct {
	Expire json.RawMessage `json:"expireTstamp"`
}

// Account reads /login. Prembox sells traffic in a standard and a daily pool,
// each with its own end; the later end is when the account runs out. Neither
// pool says how large it was, so no traffic figure is given.
func (p *Prembox) Account(ctx context.Context) (AccountInfo, error) {
	raw, err := p.call(ctx, "/login", nil, true)
	if err != nil {
		return AccountInfo{}, err
	}
	var got struct {
		AccountType string `json:"accountType"`
		Traffic     struct {
			Standard premboxTraffic `json:"standard"`
			Daily    premboxTraffic `json:"daily"`
		} `json:"traffic"`
	}
	_ = json.Unmarshal(raw, &got)
	end := max(looseInt(got.Traffic.Standard.Expire), looseInt(got.Traffic.Daily.Expire))
	info := AccountInfo{Tier: "free"}
	if end > 0 {
		info.ExpiresAt = time.Unix(end, 0).UTC()
	}
	if strings.EqualFold(got.AccountType, "premium") && info.ExpiresAt.After(time.Now()) {
		info.Tier = "premium"
	}
	return info, nil
}
