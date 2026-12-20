package pcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// DefaultAPI and DefaultEUAPI are where the API answers for the links of
// pCloud's US and European regions.
const (
	DefaultAPI   = "https://api.pcloud.com"
	DefaultEUAPI = "https://eapi.pcloud.com"
)

// maxAnswer caps how much of an answer is read. A folder's listing comes
// whole, at some 500 bytes per item.
const maxAnswer = 32 << 20

// limitWait is how long a file waits whose link pCloud has stopped for its
// traffic, and busyWait how long one waits while pCloud has no server free.
const (
	limitWait = time.Hour
	busyWait  = 5 * time.Minute
)

// Client asks pCloud's public link API about links.
type Client struct {
	hc     *http.Client
	us, eu string
}

// NewClient talks to the API at us and eu, DefaultAPI and DefaultEUAPI
// outside tests, through hc.
func NewClient(us, eu string, hc *http.Client) *Client {
	return &Client{hc: hc, us: strings.TrimSuffix(us, "/"), eu: strings.TrimSuffix(eu, "/")}
}

// item is a shared file or folder as the API describes it. A folder holds
// its whole tree.
type item struct {
	Name     string `json:"name"`
	IsFolder bool   `json:"isfolder"`
	FileID   int64  `json:"fileid"`
	Size     int64  `json:"size"`
	Contents []item `json:"contents"`
}

// walk calls fn for every file under it, with the folders it sits in below
// folder.
func (it item) walk(folder string, fn func(f item, folder string)) {
	for _, c := range it.Contents {
		if c.IsFolder {
			c.walk(path.Join(folder, c.Name), fn)
			continue
		}
		fn(c, folder)
	}
}

// find is the file with id under it, or it itself for id 0 when it is a
// file.
func (it item) find(id int64) (item, bool) {
	if !it.IsFolder {
		return it, id == 0 || id == it.FileID
	}
	if id == 0 {
		return item{}, false
	}
	var out item
	var found bool
	it.walk("", func(f item, _ string) {
		if f.FileID == id {
			out, found = f, true
		}
	})
	return out, found
}

// answer is the frame of every answer: result 0 for success, anything else
// with pCloud's words for it.
type answer struct {
	Result int    `json:"result"`
	Error  string `json:"error"`
}

func (a answer) err() error {
	switch a.Result {
	case 0:
		return nil
	case 2009, 7001, 7002, 7003, 7004:
		// A file or link pCloud does not know, a link its owner deleted or
		// that was taken down for abuse, and one that expired.
		return hoster.Gone("pcloud")
	case 7006:
		return &hoster.Refusal{Reason: core.ReasonGone, Msg: "pcloud: the link has been downloaded as often as its owner allowed"}
	case 7005:
		return &hoster.WaitError{Wait: limitWait, Why: "pCloud stopped this link for its traffic", Reason: core.ReasonLimit}
	case 5002:
		return &hoster.WaitError{Wait: busyWait, Why: "pCloud has no download server free", Reason: core.ReasonUnavailable}
	case 2258:
		return &hoster.Refusal{Reason: core.ReasonAuth, Msg: "pcloud: the link is protected by a password, which goes in the link password of the add-links form"}
	case 1125:
		return &hoster.Refusal{Reason: core.ReasonAuth, Msg: "pcloud: the link password does not open the link"}
	}
	if a.Error != "" {
		return fmt.Errorf("pcloud: %s", a.Error)
	}
	return fmt.Errorf("pcloud: the API answered with error %d", a.Result)
}

// get asks the API of l's region for method and decodes a successful answer
// into out.
func (c *Client) get(ctx context.Context, l link, method string, q url.Values, out any) error {
	api := c.us
	if l.eu {
		api = c.eu
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"/"+method+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("pcloud: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("pcloud: %w", httpx.StripURL(err))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pcloud: the API answered HTTP %d", resp.StatusCode)
	}
	var a answer
	if err := json.Unmarshal(body, &a); err != nil {
		return fmt.Errorf("pcloud: the API answered in a shape it does not use: %w", err)
	}
	if err := a.err(); err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("pcloud: the API answered in a shape it does not use: %w", err)
	}
	return nil
}

func query(l link, password string) url.Values {
	q := url.Values{"code": {l.code}}
	if password != "" {
		q.Set("linkpassword", password)
	}
	return q
}

// show reads what l's code shares, a folder with its whole tree.
func (c *Client) show(ctx context.Context, l link, password string) (item, error) {
	var s struct {
		Metadata item `json:"metadata"`
	}
	err := c.get(ctx, l, "showpublink", query(l, password), &s)
	return s.Metadata, err
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock reads the link's listing for the file and then asks for the address
// it downloads from. A folder is opened into its files when it is added, so
// it cannot come here as one download.
func (c *Client) Unlock(ctx context.Context, raw, password string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok {
		return hoster.Link{}, fmt.Errorf("pcloud: %s is not a public link", raw)
	}
	top, err := c.show(ctx, l, password)
	if err != nil {
		return hoster.Link{}, err
	}
	if top.IsFolder && l.file == 0 {
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "pcloud: a folder link opens into its files when it is added, and cannot be downloaded as one"}
	}
	f, found := top.find(l.file)
	if !found {
		return hoster.Link{}, hoster.Gone("pcloud")
	}
	q := query(l, password)
	q.Set("fileid", strconv.FormatInt(f.FileID, 10))
	q.Set("forcedownload", "1")
	var d struct {
		Path  string   `json:"path"`
		Hosts []string `json:"hosts"`
	}
	if err := c.get(ctx, l, "getpublinkdownload", q, &d); err != nil {
		return hoster.Link{}, err
	}
	if d.Path == "" || len(d.Hosts) == 0 {
		return hoster.Link{}, fmt.Errorf("pcloud: the API named no address for %s", f.Name)
	}
	return hoster.Link{URL: "https://" + d.Hosts[0] + d.Path, Name: f.Name, Size: f.Size}, nil
}
