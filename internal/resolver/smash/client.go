package smash

import (
	"bytes"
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

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// Sites are where Smash's services answer. Transfer holds {region} in place
// of the region a transfer is kept in.
type Sites struct {
	Account, Link, Transfer string
}

// DefaultSites are Smash's own. An account opens the transfers of every
// region, so one region for accounts will do.
var DefaultSites = Sites{
	Account:  "https://iam.eu-central-1.fromsmash.co",
	Link:     "https://link.fromsmash.co",
	Transfer: "https://transfer.{region}.fromsmash.co",
}

// The versions of the API the calls are written for, which Smash's services
// take with every request.
const (
	accountVersion  = "07-2020"
	linkVersion     = "10-2019"
	transferVersion = "01-2024"
)

// maxAnswer caps how much of an answer is read. A file takes a few hundred
// bytes of a listing, plus its signed links.
const maxAnswer = 8 << 20

var (
	errGone          = &hoster.Refusal{Reason: core.ReasonGone, Msg: "smash: the transfer has expired or was deleted"}
	errPassword      = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "smash: the transfer is protected by a password, which goes in the link password of the add-links form"}
	errWrongPassword = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "smash: the link password does not open the transfer"}
	errEmail         = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "smash: the sender asks every recipient for an email address, so the transfer only opens with the link from Smash's email"}
	errSuspended     = &hoster.Refusal{Reason: core.ReasonUnavailable, Msg: "smash: Smash has suspended the transfer, so its sender has to take it up with Smash"}
	errSpent         = &hoster.Refusal{Reason: core.ReasonUnavailable, Msg: "smash: the transfer has reached its download limit"}
)

// Client asks Smash's API about transfers and for their files' links. The
// API answers nobody without an account, so the client makes the nameless one
// the website makes for every visitor and keeps it in memory.
type Client struct {
	hc    *http.Client
	sites Sites

	mu      sync.Mutex
	visitor visitor
}

// visitor is the part of an account the client needs: the token that goes
// with every request and the one that renews it.
type visitor struct {
	Token struct {
		Token      string    `json:"token"`
		Expiration time.Time `json:"expiration"`
	} `json:"token"`
	RefreshToken struct {
		Token string `json:"token"`
	} `json:"refreshToken"`
}

// NewClient talks to sites, DefaultSites outside tests, through hc.
func NewClient(sites Sites, hc *http.Client) *Client {
	return &Client{hc: hc, sites: sites}
}

// file is one file of a transfer. A transfer keeps no folders.
type file struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// transfer is the part of a transfer the client reads. base is its address
// in the region that keeps it.
type transfer struct {
	base  string
	files []file

	Title  string `json:"title"`
	Status string `json:"status"`
}

// find is the file with id, or a transfer's only file for no id.
func (t transfer) find(id string) (file, bool) {
	if id == "" && len(t.files) == 1 {
		return t.files[0], true
	}
	for _, f := range t.files {
		if id != "" && f.ID == id {
			return f, true
		}
	}
	return file{}, false
}

// apiError is an error the API answered with.
type apiError struct {
	status int
	Name   string `json:"name"`
}

func (e *apiError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("smash: the API answered %d %s", e.status, e.Name))
}

// refusal says what an error of the API means for the transfer. The API
// tells a missing password and a wrong one the same way.
func refusal(err error, password string) error {
	var e *apiError
	if !errors.As(err, &e) {
		return err
	}
	switch {
	case e.status == http.StatusNotFound:
		return errGone
	case strings.HasPrefix(e.Name, "InvalidEmail"):
		return errEmail
	case strings.Contains(e.Name, "UsageExceeded"):
		return errSpent
	case e.status == http.StatusForbidden && password == "":
		return errPassword
	case e.status == http.StatusForbidden:
		return errWrongPassword
	}
	return err
}

// send makes one request with header and body, nil for none, and decodes the
// answer into out.
func (c *Client) send(ctx context.Context, method, address string, header map[string]string, body, out any) error {
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return err
	}
	// The API answers in XML unless asked for JSON.
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		e := &apiError{status: resp.StatusCode}
		_ = json.Unmarshal(raw, e)
		return e
	}
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("smash: the API answered in a shape it does not use")
	}
	return nil
}

// token is the visitor's token, for an account made on first use. refused is
// a token the API turned down, "" for none. That one and an expired one are
// renewed, and an account that no longer renews gives way to a new one.
func (c *Client) token(ctx context.Context, refused string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.visitor.Token; t.Token != "" && t.Token != refused && time.Now().Before(t.Expiration) {
		return t.Token, nil
	}
	if r := c.visitor.RefreshToken.Token; r != "" {
		var renewed struct {
			Identity visitor `json:"identity"`
		}
		err := c.send(ctx, http.MethodPut, c.sites.Account+"/token?version="+accountVersion, nil, map[string]string{"refreshToken": r}, &renewed)
		if err == nil {
			c.visitor = renewed.Identity
			return c.visitor.Token.Token, nil
		}
	}
	var made struct {
		Account visitor `json:"account"`
	}
	if err := c.send(ctx, http.MethodPost, c.sites.Account+"/account?version="+accountVersion, nil, struct{}{}, &made); err != nil {
		return "", fmt.Errorf("smash: no visitor account: %w", err)
	}
	c.visitor = made.Account
	return c.visitor.Token.Token, nil
}

// call sends a request as the visitor, with a transfer's password where one
// is given, and once more when the API no longer takes the visitor's token.
func (c *Client) call(ctx context.Context, method, address, password string, body, out any) error {
	refused := ""
	for {
		token, err := c.token(ctx, refused)
		if err != nil {
			return err
		}
		header := map[string]string{"Authorization": "Bearer " + token}
		if password != "" {
			header["Smash-Authorization"] = encode(password)
		}
		err = c.send(ctx, method, address, header, body, out)
		var e *apiError
		if refused == "" && errors.As(err, &e) && e.status == http.StatusUnauthorized {
			refused = token
			continue
		}
		return refusal(err, password)
	}
}

// encode is the script's encodeURIComponent, which the website puts a
// password through before it goes into a header.
func encode(s string) string {
	return strings.NewReplacer("+", "%20", "%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*").Replace(url.QueryEscape(s))
}

// transfer looks up the transfer behind a link and reads it with every page
// of its files.
func (c *Client) transfer(ctx context.Context, l link, password string) (transfer, error) {
	var found struct {
		Target struct {
			Target string `json:"target"`
			Region string `json:"region"`
		} `json:"target"`
	}
	if err := c.call(ctx, http.MethodGet, c.sites.Link+"/target/"+url.PathEscape(l.host+"/"+l.id)+"?version="+linkVersion, "", nil, &found); err != nil {
		return transfer{}, err
	}
	base := strings.Replace(c.sites.Transfer, "{region}", found.Target.Region, 1) + "/transfer/" + url.PathEscape(found.Target.Target)

	q := l.query()
	var preview struct {
		Transfer transfer `json:"transfer"`
	}
	if err := c.call(ctx, http.MethodGet, base+"/preview?"+q.Encode(), password, nil, &preview); err != nil {
		return transfer{}, err
	}
	t := preview.Transfer
	t.base = base
	switch t.Status {
	case "Uploaded", "Processing":
	case "Suspended":
		return transfer{}, errSuspended
	default:
		return transfer{}, errGone
	}
	for {
		var page struct {
			Files []file `json:"files"`
			Next  string `json:"next"`
		}
		if err := c.call(ctx, http.MethodGet, base+"/files/preview?"+q.Encode(), password, nil, &page); err != nil {
			return transfer{}, err
		}
		t.files = append(t.files, page.Files...)
		if page.Next == "" || len(page.Files) == 0 {
			return t, nil
		}
		q.Set("start", page.Next)
	}
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock returns the signed link of one file of a transfer, or of a
// transfer's only file.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("smash: %s is not a link to a transfer", raw)
	}
	t, err := c.transfer(ctx, l, password)
	if err != nil {
		return hoster.Link{}, err
	}
	f, ok := t.find(l.file)
	switch {
	case !ok && l.file == "":
		return hoster.Link{}, fmt.Errorf("smash: a transfer of several files opens into its files when it is added, and cannot be downloaded as one")
	case !ok:
		return hoster.Link{}, hoster.Gone("smash")
	}
	var signed struct {
		Transfer struct {
			Files []struct {
				URL string `json:"url"`
			} `json:"files"`
		} `json:"transfer"`
	}
	want := map[string]any{"files": []map[string]string{{"id": f.ID}}}
	if err := c.call(ctx, http.MethodPut, t.base+"/urls?"+l.query().Encode(), password, want, &signed); err != nil {
		return hoster.Link{}, err
	}
	if len(signed.Transfer.Files) == 0 || signed.Transfer.Files[0].URL == "" {
		return hoster.Link{}, fmt.Errorf("smash: the API answered without a link")
	}
	return hoster.Link{URL: signed.Transfer.Files[0].URL, Name: f.Name, Size: f.Size}, nil
}
