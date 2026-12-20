package transferit

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver/mega"
)

// DefaultAPI is the MEGA API host transfer.it's web client talks to.
const DefaultAPI = "https://bt7.api.mega.co.nz"

// maxConns is as many connections as a file opens. MEGA's download servers
// stop a download that opens many.
const maxConns = 5

// quotaWait is how long a file waits whose address MEGA refused for the
// spent transfer quota without saying until when.
const quotaWait = 30 * time.Minute

var errPassword = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "transfer.it: the transfer is protected by a password, which goes in the link password of the add-links form"}

// Client asks MEGA's API about transfer.it transfers.
type Client struct {
	mega *mega.Client
}

// NewClient talks to the API at api, DefaultAPI outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{mega: mega.NewClient(api, hc)}
}

// file is one file of a transfer, with the folders it was sent in.
type file struct {
	handle, name, folder string
	size                 int64
}

// transfer is a transfer's title and files, and the token its password
// derives to, "" for an open one.
type transfer struct {
	title, token string
	files        []file
}

// find is the file with handle, or a transfer's only file for no handle.
func (t transfer) find(handle string) (file, bool) {
	if handle == "" {
		if len(t.files) != 1 {
			return file{}, false
		}
		return t.files[0], true
	}
	for _, f := range t.files {
		if f.handle == handle {
			return f, true
		}
	}
	return file{}, false
}

// scope is what every call about the transfer xh carries, with the token of
// its password.
func scope(xh, token string) url.Values {
	q := url.Values{"v": {"3"}, "domain": {"transferit"}}
	if xh != "" {
		q.Set("x", xh)
	}
	if token != "" {
		q.Set("pw", token)
	}
	return q
}

// transfer reads a transfer's info and lists its files, through the password
// where the transfer is locked.
func (c *Client) transfer(ctx context.Context, xh, password string) (transfer, error) {
	var info struct {
		PW    json.RawMessage `json:"pw"`
		Title string          `json:"t"`
	}
	if err := c.mega.Call(ctx, scope("", ""), map[string]any{"a": "xi", "xh": xh}, &info); err != nil {
		return transfer{}, refusal(err)
	}
	t := transfer{title: xh}
	if title, err := base64.RawURLEncoding.DecodeString(info.Title); err == nil && strings.TrimSpace(string(title)) != "" {
		t.title = strings.TrimSpace(string(title))
	}
	locked := len(info.PW) > 0 && !slices.Contains([]string{"0", "false", "null", `""`}, string(info.PW))
	if locked {
		if password == "" {
			return transfer{}, errPassword
		}
		var err error
		if t.token, err = passwordToken(xh, password); err != nil {
			return transfer{}, err
		}
	}

	var listing struct {
		F []struct {
			H string `json:"h"`
			P string `json:"p"`
			T int    `json:"t"`
			A string `json:"a"`
			K string `json:"k"`
			S int64  `json:"s"`
		} `json:"f"`
	}
	err := c.mega.Call(ctx, scope(xh, t.token), map[string]any{"a": "f", "c": 1, "r": 1}, &listing)
	var e mega.APIError
	switch {
	case errors.As(err, &e) && e == -14 && locked:
		return transfer{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "transfer.it: the link password does not open the transfer"}
	case errors.As(err, &e) && e == -14:
		return transfer{}, errPassword
	case err != nil:
		return transfer{}, refusal(err)
	}

	// The keys come plain, so every name opens on its own, and a folder's
	// path is the names of the folders above it.
	folders := map[string]struct{ name, parent string }{}
	for _, n := range listing.F {
		if n.T != 1 {
			continue
		}
		key, err := base64.RawURLEncoding.DecodeString(n.K)
		if err != nil {
			continue
		}
		if name, err := mega.NodeName(key, n.A); err == nil {
			folders[n.H] = struct{ name, parent string }{strings.TrimSpace(name), n.P}
		}
	}
	dir := func(parent string) string {
		var parts []string
		seen := map[string]bool{}
		for f, ok := folders[parent]; ok && !seen[parent]; f, ok = folders[parent] {
			seen[parent] = true
			parts = append([]string{f.name}, parts...)
			parent = f.parent
		}
		if len(parts) == 0 {
			return t.title
		}
		return path.Join(parts...)
	}
	for _, n := range listing.F {
		if n.T != 0 {
			continue
		}
		key, err := base64.RawURLEncoding.DecodeString(n.K)
		if err != nil {
			continue
		}
		name, err := mega.NodeName(key, n.A)
		if err != nil || name == "" {
			continue
		}
		t.files = append(t.files, file{handle: n.H, name: name, folder: dir(n.P), size: n.S})
	}
	return t, nil
}

// passwordToken is what a transfer's password goes to the API as: PBKDF2
// over the password with a salt from the transfer's handle, as the web client
// works it out. A longer handle holds a second one in base64.
func passwordToken(xh, password string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(xh)
	if err == nil && len(xh) > 12 {
		raw, err = base64.RawURLEncoding.DecodeString(string(raw))
		if err == nil && len(raw) >= 7 {
			raw = raw[:len(raw)-1]
		}
	}
	if err != nil || len(raw) < 6 {
		return "", fmt.Errorf("transfer.it: the transfer handle %s holds no salt for its password", xh)
	}
	part := raw[len(raw)-6:]
	salt := append(append(append([]byte{}, part...), part...), part...)
	key, err := pbkdf2.Key(sha256.New, strings.TrimSpace(password), salt, 100000, 32)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key), nil
}

// refusal turns MEGA's answers into the reasons a task fails or waits with,
// and leaves any other error as it is.
func refusal(err error) error {
	var e mega.APIError
	var q *mega.QuotaError
	switch {
	case errors.As(err, &q):
		wait := q.Wait
		if wait <= 0 {
			wait = quotaWait
		}
		return &hoster.WaitError{Wait: wait, Why: "MEGA's transfer quota of this address is used up", Reason: core.ReasonLimit}
	case errors.As(err, &e) && (e == -8 || e == -9 || e == -16):
		// Expired, never there, and taken down.
		return &hoster.Refusal{Reason: core.ReasonGone, Msg: "transfer.it: the transfer has expired or was deleted"}
	}
	return err
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock lists the transfer for the file and asks MEGA for the address that
// serves it decrypted. A transfer of more than one file is opened into its
// files when it is added, so it cannot come here as one download.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("transfer.it: %s is not a link to a transfer", raw)
	}
	t, err := c.transfer(ctx, l.xh, password)
	if err != nil {
		return hoster.Link{}, err
	}
	f, found := t.find(l.file)
	switch {
	case !found && l.file == "":
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "transfer.it: a transfer opens into its files when it is added, and cannot be downloaded as one"}
	case !found:
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonGone, Msg: "transfer.it: the file is no longer in the transfer"}
	}
	var g struct {
		S  int64  `json:"s"`
		G  string `json:"g"`
		E  int    `json:"e"`
		TL int64  `json:"tl"`
	}
	if err := c.mega.Call(ctx, scope(l.xh, t.token), map[string]any{"a": "g", "n": f.handle, "pt": 1, "g": 1, "ssl": 1}, &g); err != nil {
		return hoster.Link{}, refusal(err)
	}
	switch {
	case g.E == -17 || g.E == -4:
		return hoster.Link{}, refusal(&mega.QuotaError{Wait: time.Duration(g.TL) * time.Second})
	case g.E < 0:
		return hoster.Link{}, refusal(mega.APIError(g.E))
	case g.G == "":
		return hoster.Link{}, fmt.Errorf("transfer.it: MEGA gave no address for %s", f.name)
	}
	size := g.S
	if size == 0 {
		size = f.size
	}
	return hoster.Link{URL: g.G, Name: f.name, Size: size, Conns: maxConns}, nil
}
