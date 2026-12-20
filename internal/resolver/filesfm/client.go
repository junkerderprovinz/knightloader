package filesfm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultSite is where Files.fm's pages answer, and DefaultAPI where its
// documented API and download script do.
const (
	DefaultSite = "https://files.fm"
	DefaultAPI  = "https://api.files.fm"
)

// maxAnswer caps how much of a page or an answer is read. A live file page
// is about 900 KB, most of it script.
const maxAnswer = 8 << 20

// maxDepth is how deep a folder's subfolders are followed.
const maxDepth = 16

var (
	// filesData opens the file data a file page's script reads.
	filesData = []byte("var objFilesData = ")
	// goneMark is the box of the page Files.fm shows for a link that holds
	// nothing, deleted, expired or never there.
	goneMark = []byte(`class="dli" data-scenario=`)
)

var errLocked = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "files.fm: the folder is private or locked with a password, which KnightLoader cannot open"}

// Client reads Files.fm's file pages and lists its folders through its API.
type Client struct {
	hc   *http.Client
	site string
	api  string
}

// NewClient talks to site and api, DefaultSite and DefaultAPI outside tests,
// through hc.
func NewClient(site, api string, hc *http.Client) *Client {
	return &Client{hc: hc, site: strings.TrimSuffix(site, "/"), api: strings.TrimSuffix(api, "/")}
}

// file is what a file page's data says about the file.
type file struct {
	Hash string `json:"hash"`
	Name string `json:"display_name"`
	Size int64  `json:"size,string"`
}

func (c *Client) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, hoster.Gone("files.fm")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("files.fm: %s answered %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
}

// file reads the name and size of the file with hash off its page, from the
// data the page's script reads.
func (c *Client) file(ctx context.Context, hash string) (file, error) {
	page, err := c.get(ctx, c.site+"/f/"+hash)
	if err != nil {
		return file{}, err
	}
	i := bytes.Index(page, filesData)
	if i < 0 {
		if bytes.Contains(page, goneMark) {
			return file{}, hoster.Gone("files.fm")
		}
		return file{}, fmt.Errorf("files.fm: the page of %s carries no file data", hash)
	}
	var data map[string]file
	if err := json.NewDecoder(bytes.NewReader(page[i+len(filesData):])).Decode(&data); err != nil {
		return file{}, fmt.Errorf("files.fm: the file data of %s is in a shape it does not use", hash)
	}
	for _, f := range data {
		if f.Hash == hash {
			return f, nil
		}
	}
	return file{}, hoster.Gone("files.fm")
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock returns the download script's link for a file, after its page has
// said the file is there.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok || l.folder {
		return hoster.Link{}, fmt.Errorf("files.fm: %s is not a link to a file", raw)
	}
	f, err := c.file(ctx, l.hash)
	if err != nil {
		return hoster.Link{}, err
	}
	return hoster.Link{URL: c.api + "/down.php?i=" + url.QueryEscape(l.hash), Name: f.Name, Size: f.Size}, nil
}

// item is one entry of a folder listing, a file or a subfolder.
type item struct {
	Type string `json:"type"`
	Hash string `json:"hash"`
	Name string `json:"name"`
	Size int64  `json:"Size"`
}

// items lists the files and subfolders right under a folder. The listing
// answers a private or locked folder as it does one that is not there, so
// the folder's page tells the two apart.
func (c *Client) items(ctx context.Context, hash string) ([]item, error) {
	raw, err := c.get(ctx, c.api+"/api/get_file_list_for_upload.php?"+url.Values{"hash": {hash}, "include_folders": {"1"}}.Encode())
	if err != nil {
		return nil, err
	}
	var out []item
	if json.Unmarshal(raw, &out) == nil {
		return out, nil
	}
	var refusal struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &refusal) != nil || refusal.Error == "" {
		return nil, fmt.Errorf("files.fm: the folder listing is in a shape it does not use")
	}
	if refusal.Error != "not_authenticated_user" {
		return nil, fmt.Errorf("files.fm: the folder listing says %s", refusal.Error)
	}
	page, err := c.get(ctx, c.site+"/u/"+hash)
	switch {
	case err != nil:
		return nil, err
	case bytes.Contains(page, goneMark):
		return nil, hoster.Gone("files.fm")
	}
	return nil, errLocked
}

// walk hands add every file under the folder with hash, subfolders
// included, with the folder it sits in from dir down. A subfolder that is
// gone meanwhile is passed over.
func (c *Client) walk(ctx context.Context, hash, dir string, depth int, add func(f file, dir string)) error {
	items, err := c.items(ctx, hash)
	if err != nil {
		return err
	}
	for _, it := range items {
		switch {
		case strings.EqualFold(it.Type, "Folder") && depth < maxDepth:
			if err := c.walk(ctx, it.Hash, path.Join(dir, it.Name), depth+1, add); err != nil && !hoster.IsGone(err) {
				return err
			}
		case strings.EqualFold(it.Type, "File"):
			add(file{Hash: it.Hash, Name: it.Name, Size: it.Size}, dir)
		}
	}
	return nil
}
