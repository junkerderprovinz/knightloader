package nexusmods

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

// DefaultAPI is where Nexus Mods' public API answers.
const DefaultAPI = "https://api.nexusmods.com"

// maxAnswer caps how much of an answer is read. The file list of a mod with
// hundreds of old versions stays well below it.
const maxAnswer = 4 << 20

// limitWait is the pause after the key used up its requests when the API
// does not say until when.
const limitWait = time.Hour

var (
	errKey     = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "nexusmods: Nexus Mods does not take the API key of the stored login"}
	errPremium = &hoster.Refusal{Reason: core.ReasonAuth, Msg: "nexusmods: Nexus Mods hands out download links through its API to premium members only"}
)

// Client asks Nexus Mods' API about mods and files and for their download
// links, with the API key of the stored login.
type Client struct {
	hc  *http.Client
	api string

	// Key returns the API key of the stored Nexus Mods login, "" for none.
	Key func() string
}

// NewClient talks to api, DefaultAPI outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{hc: hc, api: strings.TrimSuffix(api, "/")}
}

func (c *Client) key() string {
	if c.Key == nil {
		return ""
	}
	return c.Key()
}

// file is the part of the API's file info the client reads. size_kb is the
// size in kilobytes, size_in_bytes the exact one.
type file struct {
	ID       int64  `json:"file_id"`
	FileName string `json:"file_name"`
	Category string `json:"category_name"`
	SizeKB   int64  `json:"size_kb"`
	Size     int64  `json:"size_in_bytes"`
}

func (f file) size() int64 {
	if f.Size > 0 {
		return f.Size
	}
	return f.SizeKB * 1024
}

// current reports whether the file is one the mod page lists above its old
// versions.
func (f file) current() bool {
	switch f.Category {
	case "OLD_VERSION", "ARCHIVED", "DELETED":
		return false
	}
	return true
}

// get asks the API at path with the key and decodes the answer into v.
func (c *Client) get(ctx context.Context, path string, v any) error {
	key := c.key()
	if key == "" {
		return errKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", key)
	req.Header.Set("Accept", "application/json")
	// The API asks every client to name itself.
	req.Header.Set("User-Agent", "KnightLoader/"+buildinfo.Version)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return errKey
	case http.StatusForbidden:
		return errPremium
	case http.StatusNotFound:
		return hoster.Gone("nexusmods")
	case http.StatusTooManyRequests:
		wait := limitWait
		if reset, err := time.Parse(time.RFC3339, resp.Header.Get("X-RL-Hourly-Reset")); err == nil && time.Until(reset) > 0 {
			wait = time.Until(reset)
		}
		return &hoster.WaitError{Wait: wait, Why: "Nexus Mods limits the API requests of a key", Reason: core.ReasonLimit}
	default:
		return fmt.Errorf("nexusmods: the API answered %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(v); err != nil {
		return fmt.Errorf("nexusmods: the API answered in a shape it does not use")
	}
	return nil
}

func modPath(l link) string { return "/v1/games/" + l.game + "/mods/" + strconv.FormatInt(l.mod, 10) }

func filePath(l link) string { return modPath(l) + "/files/" + strconv.FormatInt(l.file, 10) }

func (c *Client) file(ctx context.Context, l link) (file, error) {
	var f file
	return f, c.get(ctx, filePath(l)+".json", &f)
}

// mod returns a mod's name and its files.
func (c *Client) mod(ctx context.Context, l link) (string, []file, error) {
	var info struct {
		Name string `json:"name"`
	}
	if err := c.get(ctx, modPath(l)+".json", &info); err != nil {
		return "", nil, err
	}
	var list struct {
		Files []file `json:"files"`
	}
	if err := c.get(ctx, modPath(l)+"/files.json", &list); err != nil {
		return "", nil, err
	}
	return info.Name, list.Files, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock returns the link of a file on the download server the member put
// first in their settings, which the API lists first.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	l, ok := parse(raw)
	if !ok || l.file == 0 {
		return hoster.Link{}, fmt.Errorf("nexusmods: %s is not a link to a file", raw)
	}
	f, err := c.file(ctx, l)
	if err != nil {
		return hoster.Link{}, err
	}
	var mirrors []struct {
		Name string `json:"name"`
		URI  string `json:"URI"`
	}
	if err := c.get(ctx, filePath(l)+"/download_link.json", &mirrors); err != nil {
		return hoster.Link{}, err
	}
	if len(mirrors) == 0 || mirrors[0].URI == "" {
		return hoster.Link{}, fmt.Errorf("nexusmods: the API handed out no download link")
	}
	return hoster.Link{URL: mirrors[0].URI, Name: f.FileName, Size: f.size()}, nil
}
