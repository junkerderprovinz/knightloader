package archiveorg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// DefaultSite is where the archive answers.
const DefaultSite = "https://archive.org"

const (
	// maxItem caps how much of an item's metadata is read. An item with tens
	// of thousands of files comes to several megabytes.
	maxItem = 64 << 20
	// maxAnswer caps the answer to a sign-in.
	maxAnswer = 1 << 20
	// sessionAge is how long the cookies of a sign-in are used. They last a
	// year, but a password changed at the archive ends them unseen.
	sessionAge = 12 * time.Hour
	// busyWait is the pause when the archive is short of servers.
	busyWait = 2 * time.Minute
)

var (
	errNoLogin    = errors.New("archive.org: no archive.org login is stored")
	errNeedsLogin = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "archive.org: this file is for signed-in visitors only, so add your archive.org login under Accounts"}
	errKeptBack   = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "archive.org: the archive keeps this file back, also from your login"}
	errLent       = &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "archive.org: this book is only lent out in the archive's reader, not given away as a file"}
	errCollection = &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "archive.org: this is a collection, so paste the links of the items in it"}
	errItem       = &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "archive.org: the item could not be opened into its files, so paste its link again"}
)

// Client reads the archive's items and signs in to it.
type Client struct {
	// Login is the stored archive.org login. Only a file the archive shows to
	// nobody else goes out on it.
	Login *ownlogin.Login

	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	c := &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
	c.Login = ownlogin.NewLogin(ownlogin.Signer{
		Login: c.signIn,
		// The archive has no plans and names no volume.
		Account: func(context.Context, string) (ownlogin.Account, error) { return ownlogin.Account{}, nil },
		Reason:  func(error) core.Reason { return core.ReasonAuth },
		Expired: func(error) bool { return false },
		Age:     sessionAge,
		None:    errNoLogin,
	})
	return c
}

// oneOrMore is a metadata field that is a string, or a list once it holds
// more than one.
type oneOrMore []string

func (o *oneOrMore) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*o = oneOrMore{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(o))
}

type itemFile struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Format string `json:"format"`
	Size   bytes  `json:"size"`
	// Original is what the archive made a derivative from.
	Original oneOrMore `json:"original"`
}

// bytes is a size the archive writes as a string, and leaves out for some
// files of its own.
type bytes int64

func (n *bytes) UnmarshalJSON(b []byte) error {
	v, _ := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	*n = bytes(v)
	return nil
}

type item struct {
	Dark     bool `json:"is_dark"`
	Metadata struct {
		Identifier string    `json:"identifier"`
		Title      oneOrMore `json:"title"`
		MediaType  string    `json:"mediatype"`
		Collection oneOrMore `json:"collection"`
	} `json:"metadata"`
	Files []itemFile `json:"files"`
}

// title names the item's package.
func (it item) title() string {
	if len(it.Metadata.Title) > 0 {
		if t := strings.TrimSpace(strings.ReplaceAll(it.Metadata.Title[0], "/", "-")); t != "" {
			return t
		}
	}
	return it.Metadata.Identifier
}

// closed is why the item does not open into files, nil when it does.
func (it item) closed() error {
	switch {
	case it.Metadata.MediaType == "collection":
		return errCollection
	case slices.Contains(it.Metadata.Collection, "inlibrary"), slices.Contains(it.Metadata.Collection, "printdisabled"):
		return errLent
	}
	return nil
}

func (it item) file(name string) (itemFile, bool) {
	i := slices.IndexFunc(it.Files, func(f itemFile) bool { return f.Name == name })
	if i < 0 {
		return itemFile{}, false
	}
	return it.Files[i], true
}

func (f itemFile) fromTorrent() bool {
	return slices.ContainsFunc(f.Original, func(o string) bool { return strings.HasSuffix(o, ".torrent") })
}

// uploads are the files somebody put into the item, without the versions the
// archive made of them and its own bookkeeping. An item made from a torrent
// holds only the torrent as an upload, and its files as derivatives of it.
func (it item) uploads() []itemFile {
	var all, uploaded []itemFile
	for _, f := range it.Files {
		switch f.Format {
		case "Metadata", "Archive BitTorrent", "BitTorrent", "BitTorrentContents":
			continue
		}
		if f.Source == "metadata" || f.Name == "__ia_thumb.jpg" {
			continue
		}
		all = append(all, f)
		if f.Source == "original" || f.fromTorrent() {
			uploaded = append(uploaded, f)
		}
	}
	if len(uploaded) == 0 {
		return all
	}
	return uploaded
}

// item reads what the archive knows about the item id. An item that is not
// there answers with an empty object.
func (c *Client) item(ctx context.Context, id string) (item, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+"/metadata/"+id, nil)
	if err != nil {
		return item{}, err
	}
	var it item
	status, err := c.answer(req, maxItem, &it)
	if err != nil {
		return item{}, err
	}
	if status != http.StatusOK {
		return item{}, fmt.Errorf("archive.org: the item %s answered %d", id, status)
	}
	if it.Dark || it.Metadata.Identifier == "" {
		return item{}, hoster.Gone("archive.org")
	}
	return it, nil
}

// answer sends req and reads the JSON it is answered with into out.
func (c *Client) answer(req *http.Request, limit int64, out any) (int, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("archive.org: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("archive.org: the answer (%d) does not read: %w", resp.StatusCode, err)
	}
	return resp.StatusCode, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock follows a file's link to the server that holds it. It signs in only
// for a file the archive refuses to a visitor.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("archive.org: %s is not a link to an item", raw)
	}
	if !l.file() {
		it, err := c.item(ctx, l.id)
		if err == nil {
			err = it.closed()
		}
		if err == nil {
			err = errItem
		}
		return hoster.Link{}, err
	}
	a, err := c.peek(ctx, l, "")
	if err != nil {
		return hoster.Link{}, err
	}
	if !refused(a.Status) {
		return found(l, a, nil)
	}
	s, err := c.session(ctx)
	if err != nil {
		return hoster.Link{}, err
	}
	if a, err = c.peek(ctx, l, s.Token); err != nil {
		return hoster.Link{}, err
	}
	if refused(a.Status) {
		return hoster.Link{}, errKeptBack
	}
	return found(l, a, map[string]string{"Cookie": s.Token})
}

func refused(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

// session is the stored login signed in. One the archive turned down is not
// tried again until the user changes it.
func (c *Client) session(ctx context.Context) (ownlogin.Session, error) {
	if st := c.Login.Status(); st.Refused {
		return ownlogin.Session{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: st.Err}
	}
	s, err := c.Login.Session(ctx, false)
	var turnedDown *ownlogin.LoginError
	switch {
	case errors.Is(err, errNoLogin):
		return s, errNeedsLogin
	case errors.As(err, &turnedDown):
		return s, &hoster.Refusal{Reason: core.ReasonAuth, Msg: turnedDown.Msg}
	}
	return s, err
}

func (c *Client) peek(ctx context.Context, l link, cookie string) (*hoster.Answer, error) {
	header := http.Header{}
	if cookie != "" {
		header.Set("Cookie", cookie)
	}
	a, err := hoster.Peek(ctx, c.hc, c.site+strings.TrimPrefix(l.String(), DefaultSite), header)
	if err != nil {
		return nil, fmt.Errorf("archive.org: %w", httpx.StripURL(err))
	}
	return a, nil
}

// found is the download behind an answer. A web page is a file like any other
// here, since an item may hold some.
func found(l link, a *hoster.Answer, headers map[string]string) (hoster.Link, error) {
	switch {
	case a.Status == http.StatusNotFound:
		return hoster.Link{}, hoster.Gone("archive.org")
	case a.Status == http.StatusTooManyRequests, a.Status == http.StatusServiceUnavailable:
		return hoster.Link{}, &hoster.WaitError{Wait: busyWait, Why: "archive.org is busy", Reason: core.ReasonUnavailable}
	case a.Status/100 != 2:
		return hoster.Link{}, fmt.Errorf("archive.org: the file answered %d", a.Status)
	}
	return hoster.Link{URL: a.URL.String(), Headers: headers, Name: path.Base(l.path), Size: a.Size}, nil
}

// signIn signs in the way the archive's own client does and returns the
// cookies of the session as one Cookie header.
func (c *Client) signIn(ctx context.Context, user, password, _ string) (string, ownlogin.Account, error) {
	form := url.Values{"email": {user}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.site+"/services/xauthn/?op=login", strings.NewReader(form.Encode()))
	if err != nil {
		return "", ownlogin.Account{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var a struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Values  struct {
			Reason  string            `json:"reason"`
			Cookies map[string]string `json:"cookies"`
		} `json:"values"`
	}
	status, err := c.answer(req, maxAnswer, &a)
	if err != nil {
		return "", ownlogin.Account{}, err
	}
	if !a.Success {
		return "", ownlogin.Account{}, signInError(status, a.Values.Reason, a.Error)
	}
	var cookies []string
	for _, name := range []string{"logged-in-user", "logged-in-sig"} {
		// The value comes with the attributes of a Set-Cookie header.
		v, _, _ := strings.Cut(a.Values.Cookies[name], ";")
		if v == "" {
			return "", ownlogin.Account{}, errors.New("archive.org: the sign-in was answered without a session")
		}
		cookies = append(cookies, name+"="+v)
	}
	return strings.Join(cookies, "; "), ownlogin.Account{}, nil
}

// signInError reads why the archive did not sign the login in. Without a
// reason that names the account the archive itself has a problem, which says
// nothing about the login.
func signInError(status int, reason, message string) error {
	switch reason {
	case "account_not_found", "account_bad_password":
		return &ownlogin.LoginError{Msg: "archive.org: archive.org turned the login down, so check the email address and the password"}
	case "account_not_verified":
		return &ownlogin.LoginError{Msg: "archive.org: the account is not verified yet, so open the link archive.org mailed you", Activate: true}
	}
	if strings.HasPrefix(reason, "account_") {
		return &ownlogin.LoginError{Msg: "archive.org: archive.org turned the login down (" + reason + ")"}
	}
	if reason == "" {
		reason = message
	}
	return fmt.Errorf("archive.org: the sign-in answered %d %s", status, reason)
}
