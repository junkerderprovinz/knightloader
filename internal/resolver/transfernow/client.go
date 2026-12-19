package transfernow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where TransferNow's API answers. The site's pages sit
// behind a Cloudflare check, its API does not.
const DefaultSite = "https://www.transfernow.net"

// maxAnswer caps how much of an answer is read. The metadata of a live
// transfer of 238 files is about 15 KB.
const maxAnswer = 4 << 20

var (
	errGone     = &hoster.Refusal{Reason: core.ReasonGone, Msg: "transfernow: the transfer has expired or was deleted"}
	errPassword = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "transfernow: the transfer is protected by a password, which goes in the link password of the add-links form"}
)

// Client asks TransferNow's API about transfers and for their files' links.
type Client struct {
	hc   *http.Client
	site string
}

// NewClient talks to site, DefaultSite outside tests, through hc.
func NewClient(site string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/")}
}

// file is one file of a transfer. A transfer keeps no folders.
type file struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// transfer is the part of a transfer's metadata the client reads. A
// password locks the download of the files, not the metadata.
type transfer struct {
	Name         string `json:"transferName"`
	Status       string `json:"status"`
	NeedPassword bool   `json:"needPassword"`
	Files        []file `json:"files"`
}

// find is the file with id, or a transfer's only file for no id.
func (t transfer) find(id string) (file, bool) {
	if id == "" && len(t.Files) == 1 {
		return t.Files[0], true
	}
	for _, f := range t.Files {
		if id != "" && f.ID == id {
			return f, true
		}
	}
	return file{}, false
}

func decode(raw []byte) (transfer, error) {
	var t transfer
	err := json.Unmarshal(raw, &t)
	return t, err
}

// get asks the API at path with the transfer's id and secret and q, and
// returns the answer's status and body.
func (c *Client) get(ctx context.Context, path string, l link, q url.Values) (int, []byte, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("transferId", l.id)
	q.Set("userSecret", l.secret)
	q.Set("preview", "false")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.site+path+"?"+q.Encode(), nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	return resp.StatusCode, raw, err
}

// transfer reads a transfer's metadata. A transfer that is there but no
// longer enabled, deleted or expired, is gone as well.
func (c *Client) transfer(ctx context.Context, l link) (transfer, error) {
	status, raw, err := c.get(ctx, "/api/transfer/downloads/metadata", l, nil)
	switch {
	case err != nil:
		return transfer{}, err
	case status == http.StatusNotFound:
		return transfer{}, errGone
	case status != http.StatusOK:
		return transfer{}, fmt.Errorf("transfernow: the API answered %d", status)
	}
	t, err := decode(raw)
	switch {
	case err != nil:
		return transfer{}, fmt.Errorf("transfernow: the API answered in a shape it does not use")
	case !strings.EqualFold(t.Status, "ENABLED"):
		return transfer{}, errGone
	}
	return t, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock returns the signed link of one file of a transfer, or of a
// transfer's only file.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("transfernow: %s is not a link to a transfer", raw)
	}
	t, err := c.transfer(ctx, l)
	if err != nil {
		return hoster.Link{}, err
	}
	f, ok := t.find(l.file)
	switch {
	case !ok && l.file == "":
		return hoster.Link{}, fmt.Errorf("transfernow: a transfer of several files opens into its files when it is added, and cannot be downloaded as one")
	case !ok:
		return hoster.Link{}, hoster.Gone("transfernow")
	case t.NeedPassword && password == "":
		return hoster.Link{}, errPassword
	}
	q := url.Values{"fileId": {f.ID}}
	if t.NeedPassword {
		q.Set("password", password)
	}
	status, body, err := c.get(ctx, "/api/transfer/downloads/link", l, q)
	switch {
	case err != nil:
		return hoster.Link{}, err
	case status == http.StatusForbidden && t.NeedPassword:
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonAuth, Msg: "transfernow: the link password does not open the transfer"}
	case status == http.StatusNotFound:
		return hoster.Link{}, errGone
	}
	var answer struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.URL == "" {
		return hoster.Link{}, fmt.Errorf("transfernow: the API answered %d without a link", status)
	}
	return hoster.Link{URL: answer.URL, Name: f.Name, Size: f.Size}, nil
}
