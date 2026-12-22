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

// Opdeb speaks the API at opdeb.com/apiv1. Its documentation sits behind the
// account login, so the paths, fields and error words follow JDownloader's
// OpdebCom.java and the answers the live API gives a wrong key.
type Opdeb struct {
	key  string
	base string
	hc   *http.Client
}

// NewOpdeb takes the API key from https://opdeb.com/api.
func NewOpdeb(key string) *Opdeb {
	return &Opdeb{
		key:  key,
		base: "https://opdeb.com/apiv1",
		hc:   httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 30 * time.Second}),
	}
}

func (*Opdeb) ID() string    { return "opdeb" }
func (*Opdeb) Label() string { return "Opdeb" }

// opdebRefusal is an answer carrying a message, which Opdeb sends only to
// refuse a call.
type opdebRefusal struct {
	path string
	word string
}

func (e *opdebRefusal) Error() string {
	var why string
	switch {
	case e.word == "AUTH_KEY_EMPTY", e.word == "AUTH_KEY_BAD", e.word == "AUTH_BAD_APIKEY",
		strings.Contains(e.word, "does not exists or is not authorized"):
		why = "the API key was refused"
	case e.word == "AUTH_ACCOUNT_BANNED", e.word == "AUTH_API_BANNED":
		why = "the account is banned"
	case e.word == "AUTH_NOT_PREMIUM":
		why = "the account has no premium"
	case e.word == "VPN_DETECTION":
		why = "Opdeb refuses downloads over a VPN or proxy"
	case e.word == "GEN_LIMIT":
		why = "the daily limit for this hoster is used up"
	case e.word == "GEN_SERVER_ERROR", e.word == "GEN_ERROR":
		why = "Opdeb could not generate the link, try again later"
	default:
		why = "refused with " + e.word
	}
	return "opdeb " + e.path + ": " + why
}

// call GETs path with the key as the key query parameter, which is how the
// API takes it, and decodes the answer into out.
func (o *Opdeb) call(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("key", o.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return fmt.Errorf("opdeb %s: %w", path, httpx.StripURL(err))
	}
	req.Header.Set("Accept", "application/json")
	resp, err := o.hc.Do(req)
	if err != nil {
		return fmt.Errorf("opdeb %s: %w", path, httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("opdeb %s: %w", path, err)
	}
	var env struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return fmt.Errorf("opdeb %s: unreadable answer (%s)", path, resp.Status)
	}
	if word := strings.TrimSpace(env.Message); word != "" {
		return &opdebRefusal{path: path, word: word}
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("opdeb %s: %s", path, resp.Status)
	}
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("opdeb %s: unreadable answer", path)
	}
	return nil
}

// opdebAccount is the one entry /account lists.
type opdebAccount struct {
	PlanExpire json.RawMessage `json:"plan_expire"`
}

func (o *Opdeb) account(ctx context.Context) (opdebAccount, error) {
	if o.key == "" {
		return opdebAccount{}, errors.New("opdeb: an API key is required")
	}
	var got struct {
		Account []opdebAccount `json:"account"`
	}
	if err := o.call(ctx, "/account", nil, &got); err != nil {
		return opdebAccount{}, err
	}
	if len(got.Account) == 0 {
		return opdebAccount{}, errors.New("opdeb /account: the answer named no account")
	}
	return got.Account[0], nil
}

// Authenticate checks the key against /account.
func (o *Opdeb) Authenticate(ctx context.Context) error {
	_, err := o.account(ctx)
	return err
}

// Hosts reads /hosters and leaves out every host Opdeb marks as down.
func (o *Opdeb) Hosts(ctx context.Context) (map[string]bool, error) {
	var got struct {
		Hosters []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"hosters"`
	}
	if err := o.call(ctx, "/hosters", nil, &got); err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, h := range got.Hosters {
		d := NormalizeHost(h.Name)
		if d == "" || !strings.Contains(d, ".") || strings.EqualFold(h.Status, "down") {
			continue
		}
		set[d] = true
	}
	if len(set) == 0 {
		return nil, errors.New("opdeb /hosters: named no working hosts")
	}
	return set, nil
}

// Unlock asks /generator for the link. The address the account is tied to is
// left out, since it only matters when the download runs on another machine
// than the unlock.
func (o *Opdeb) Unlock(ctx context.Context, link string) (Direct, error) {
	var got struct {
		Generator []struct {
			Link string `json:"link"`
		} `json:"generator"`
	}
	if err := o.call(ctx, "/generator", url.Values{"link": {link}}, &got); err != nil {
		return Direct{}, err
	}
	if len(got.Generator) == 0 || !strings.HasPrefix(got.Generator[0].Link, "http") {
		return Direct{}, errors.New("opdeb /generator: no direct link returned")
	}
	return Direct{URL: got.Generator[0].Link}, nil
}

// Account reads the plan and its expiry from /account. Opdeb meters by links
// per hoster rather than by traffic, so the account has no ceiling of its own.
func (o *Opdeb) Account(ctx context.Context) (AccountInfo, error) {
	acct, err := o.account(ctx)
	if err != nil {
		return AccountInfo{}, err
	}
	info := AccountInfo{Tier: "free"}
	if until := looseInt(acct.PlanExpire); until > 0 {
		info.ExpiresAt = time.Unix(until, 0).UTC()
		if info.ExpiresAt.After(time.Now()) {
			info.Tier = "premium"
			info.Traffic.Unlimited = true
		}
	}
	return info, nil
}
