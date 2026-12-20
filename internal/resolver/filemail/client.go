package filemail

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultAPI is where Filemail's download page reads its transfers from.
const DefaultAPI = "https://api.filemail.com"

// maxAnswer caps how much of an answer is read. A file list of a thousand
// files stays well below it.
const maxAnswer = 4 << 20

// filesLimit is the most files one transfer opens into, as many as the
// download page lists at once.
const filesLimit = "1000"

// The error codes the API answers a transfer it will not show with.
const (
	codeNotFound       = 1005
	codeAccountExpired = 2004
	codeCaptcha        = 2005
	codeWrongPassword  = 2001
	codePassword       = 4002
	codeUploading      = 4003
)

var (
	errPassword = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "filemail: the transfer is protected by a password, which goes in the link password of the add-links form"}
	errExpired  = &hoster.Refusal{Reason: core.ReasonGone, Msg: "filemail: the transfer has expired or was deleted"}
)

// Client asks Filemail's API for transfers and their files, the way the
// site's download page does.
type Client struct {
	hc  *http.Client
	api string
}

// NewClient talks to api, DefaultAPI outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{hc: hc, api: strings.TrimSuffix(api, "/")}
}

// file is one file of a transfer.
type file struct {
	ID   string `json:"fileid"`
	Name string `json:"filename"`
	Size int64  `json:"filesize"`
	URL  string `json:"downloadurl"`
}

// transfer is the part of a transfer the client reads, with its files.
type transfer struct {
	Subject string
	Blocked bool
	Files   []file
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

// failure is the body the API answers a refused request with.
type failure struct {
	Code    int    `json:"errorcode"`
	Status  string `json:"responsestatus"`
	Message string `json:"errormessage"`
}

// get asks the API for path and decodes the data of its answer into v.
func (c *Client) get(ctx context.Context, path string, q url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Source", "WebApp")
	req.Header.Set("X-Api-Version", "2.0")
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
		var f failure
		if json.Unmarshal(raw, &f) != nil || f.Code == 0 {
			return fmt.Errorf("filemail: the API answered %d", resp.StatusCode)
		}
		return refusal(f)
	}
	answer := struct {
		Data json.RawMessage `json:"data"`
	}{}
	if json.Unmarshal(raw, &answer) != nil || json.Unmarshal(answer.Data, v) != nil {
		return fmt.Errorf("filemail: the API answered %d in a shape it does not use", resp.StatusCode)
	}
	return nil
}

func refusal(f failure) error {
	switch f.Code {
	case codeNotFound, codeAccountExpired:
		return errExpired
	case codePassword:
		return errPassword
	case codeWrongPassword:
		return &hoster.Refusal{Reason: core.ReasonAuth, Msg: "filemail: the link password does not open the transfer"}
	case codeCaptcha:
		return &hoster.Refusal{Reason: core.ReasonCaptcha, Msg: "filemail: after several wrong passwords the transfer only opens in a browser, past a captcha"}
	case codeUploading:
		return &hoster.WaitError{Wait: 10 * time.Minute, Why: "Filemail is still receiving the transfer", Reason: core.ReasonUnavailable}
	}
	return fmt.Errorf("filemail: the API refused the transfer: %s (%d)", f.Status, f.Code)
}

// transfer reads a transfer and its file list, through the password where
// the transfer is locked.
func (c *Client) transfer(ctx context.Context, l link, password string) (transfer, error) {
	q := url.Values{"id": {l.kind + "/" + l.id}}
	if password != "" {
		q.Set("password", password)
	}
	var page struct {
		Transfer struct {
			Subject string `json:"subject"`
			Expired bool   `json:"isexpired"`
			Blocked bool   `json:"blockdownloads"`
		} `json:"transfer"`
		FilesToken string `json:"filestoken"`
		Recovery   *struct {
			Status string `json:"status"`
		} `json:"recovery"`
	}
	if err := c.get(ctx, "/downloadpage/transfer", q, &page); err != nil {
		return transfer{}, err
	}
	// A recovery other than a finished one stands for a transfer past its
	// date, which only its sender can bring back.
	if page.Transfer.Expired || page.Recovery != nil && page.Recovery.Status != "complete" {
		return transfer{}, errExpired
	}
	t := transfer{Subject: page.Transfer.Subject, Blocked: page.Transfer.Blocked}
	if t.Blocked {
		return t, nil
	}
	var list struct {
		Files []file `json:"files"`
	}
	if err := c.get(ctx, "/downloadpage/files", url.Values{"filestoken": {page.FilesToken}, "filesLimit": {filesLimit}}, &list); err != nil {
		return transfer{}, err
	}
	t.Files = list.Files
	return t, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock returns the download link of one file of a transfer, or of a
// transfer's only file.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("filemail: %s is not a link to a transfer", raw)
	}
	t, err := c.transfer(ctx, l, password)
	if err != nil {
		return hoster.Link{}, err
	}
	if t.Blocked {
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonUnavailable, Msg: "filemail: the sender has closed the transfer to downloads"}
	}
	f, ok := t.find(l.file)
	switch {
	case !ok && l.file == "":
		return hoster.Link{}, fmt.Errorf("filemail: a transfer of several files opens into its files when it is added, and cannot be downloaded as one")
	case !ok || f.URL == "":
		return hoster.Link{}, hoster.Gone("filemail")
	}
	u, err := url.Parse(f.URL)
	if err != nil {
		return hoster.Link{}, fmt.Errorf("filemail: the file list gave a link it cannot read: %v", err)
	}
	// The site's own downloader asks with these, which skip the page that
	// offers a sign-up before the file.
	q := u.Query()
	q.Set("skipcheck", "true")
	q.Set("skipreg", "true")
	u.RawQuery = q.Encode()
	return hoster.Link{URL: u.String(), Name: f.Name, Size: f.Size}, nil
}
