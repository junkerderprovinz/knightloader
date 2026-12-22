// Package icloud downloads files shared from iCloud Drive with a public link.
// iCloud's web page reads a share through CloudKit's public resolve call, which
// answers the file's name, its size and a download link without a sign-in, and
// so does this client. A shared folder and the photo streams under icloud.com
// are not opened.
package icloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// ResolverID is the routing id of the resolver and its backend.
const ResolverID = "icloud"

// prio puts the client below every debrid service, as the other clients of our
// own.
const prio = 42

// DefaultAPI is CloudKit's web service, which iCloud's own page asks.
const DefaultAPI = "https://ckdatabasews.icloud.com"

// resolvePath reads public shares of iCloud Drive's container.
const resolvePath = "/database/1/com.apple.cloudkit/production/public/records/resolve"

// Site is the domain shared links are written with.
const Site = "icloud.com"

// maxAnswer caps how much of an answer is read. One share is about 10 KB.
const maxAnswer = 4 << 20

// maxBatch is as many shares as one Inspect asks about at once.
const maxBatch = 50

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`)

// shareID is the id of an iCloud Drive share link, "" for anything else.
func shareID(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Site {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "iclouddrive" || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

// Normalize writes an iCloud Drive share link as
// https://www.icloud.com/iclouddrive/ID, without the name iCloud adds after
// the #. It reports false for anything else.
func Normalize(raw string) (string, bool) {
	id := shareID(raw)
	if id == "" {
		return "", false
	}
	return "https://www." + Site + "/iclouddrive/" + id, true
}

// Resolver claims iCloud Drive share links and answers what is behind them.
type Resolver struct {
	Client *Client
}

var (
	_ resolver.Resolver  = Resolver{}
	_ resolver.Inspector = Resolver{}
)

func (Resolver) Info() resolver.Info { return resolver.Info{ID: ResolverID, Prio: prio} }

func (Resolver) Domains() []string { return []string{Site} }

func (Resolver) Match(raw string) bool { return shareID(raw) != "" }

// Resolve says what to fetch without asking iCloud. The backend reads the
// share when the download starts, since its download link expires.
func (Resolver) Resolve(_ context.Context, req resolver.Request) (resolver.Result, error) {
	link, ok := Normalize(req.URL)
	if !ok {
		return resolver.Result{}, errors.New("icloud: not a link to an iCloud Drive share")
	}
	return resolver.Result{DirectURL: link, Name: req.URL}, nil
}

// Inspect asks about the shares in batches of maxBatch for their names,
// sizes and whether they are still there. A link that is no share and a
// share that could not be asked get no opinion.
func (r Resolver) Inspect(ctx context.Context, urls []string) []resolver.LinkInfo {
	out := make([]resolver.LinkInfo, len(urls))
	at := map[string][]int{}
	var ids []string
	for i, raw := range urls {
		id := shareID(raw)
		if id == "" {
			continue
		}
		if at[id] == nil {
			ids = append(ids, id)
		}
		at[id] = append(at[id], i)
	}
	for len(ids) > 0 {
		batch := ids[:min(maxBatch, len(ids))]
		ids = ids[len(batch):]
		results, err := r.Client.resolve(ctx, batch)
		if err != nil {
			continue
		}
		for _, id := range batch {
			res, ok := results[id]
			if !ok {
				continue
			}
			var info resolver.LinkInfo
			switch l, err := linkOf(res); {
			case hoster.IsGone(err):
				info.Availability = core.AvailOffline
			case err == nil:
				info = resolver.LinkInfo{Availability: core.AvailOnline, Name: l.Name, Size: l.Size}
			}
			for _, i := range at[id] {
				out[i] = info
			}
		}
	}
	return out
}

// Client asks CloudKit about iCloud Drive shares.
type Client struct {
	hc  *http.Client
	api string
}

// NewClient talks to api, DefaultAPI outside tests, through hc.
func NewClient(api string, hc *http.Client) *Client {
	return &Client{hc: hc, api: strings.TrimSuffix(api, "/")}
}

// field is one field of a CloudKit record.
type field struct {
	Value json.RawMessage `json:"value"`
}

type record struct {
	RecordType string           `json:"recordType"`
	Fields     map[string]field `json:"fields"`
}

// result is CloudKit's answer for one share.
type result struct {
	ShortGUID struct {
		Value string `json:"value"`
	} `json:"shortGUID"`
	ServerErrorCode string  `json:"serverErrorCode"`
	Reason          string  `json:"reason"`
	Share           record  `json:"share"`
	RootRecord      *record `json:"rootRecord"`
}

// resolve asks about the shares ids and returns the answers by id.
func (c *Client) resolve(ctx context.Context, ids []string) (map[string]result, error) {
	type guid struct {
		Value string `json:"value"`
	}
	q := struct {
		ShortGUIDs []guid `json:"shortGUIDs"`
	}{}
	for _, id := range ids {
		q.ShortGUIDs = append(q.ShortGUIDs, guid{id})
	}
	body, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+resolvePath, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	// iCloud's page posts the query as plain text, which spares the browser a
	// preflight, and CloudKit expects the page's origin.
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "https://www."+Site)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("icloud: CloudKit answered %d", resp.StatusCode)
	}
	var a struct {
		Results []result `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&a); err != nil {
		return nil, fmt.Errorf("icloud: CloudKit answered in a shape the client does not use: %w", err)
	}
	out := map[string]result{}
	for _, r := range a.Results {
		out[r.ShortGUID.Value] = r
	}
	return out, nil
}

var _ hoster.Unlocker = (*Client)(nil)

// Unlock asks CloudKit about the share and returns the link to its file.
func (c *Client) Unlock(ctx context.Context, raw, _ string) (hoster.Link, error) {
	id := shareID(raw)
	if id == "" {
		return hoster.Link{}, fmt.Errorf("icloud: %s is not a link to an iCloud Drive share", raw)
	}
	results, err := c.resolve(ctx, []string{id})
	if err != nil {
		return hoster.Link{}, err
	}
	res, ok := results[id]
	if !ok {
		return hoster.Link{}, errors.New("icloud: CloudKit did not answer for the share")
	}
	return linkOf(res)
}

// linkOf reads the download link, the name and the size out of one share's
// answer.
func linkOf(res result) (hoster.Link, error) {
	switch {
	case res.ServerErrorCode == "NOT_FOUND":
		return hoster.Link{}, hoster.Gone("icloud")
	case res.ServerErrorCode != "":
		return hoster.Link{}, fmt.Errorf("icloud: CloudKit turned the share down (%s %s)", res.ServerErrorCode, res.Reason)
	case res.RootRecord == nil:
		return hoster.Link{}, errors.New("icloud: CloudKit answered without the shared file")
	case res.RootRecord.RecordType != "content":
		return hoster.Link{}, &hoster.Refusal{Reason: core.ReasonUnsupported, Msg: "icloud: the link shares a folder, which KnightLoader does not open at iCloud"}
	}
	f := res.RootRecord.Fields
	var content struct {
		DownloadURL string `json:"downloadURL"`
		Size        int64  `json:"size"`
	}
	if err := json.Unmarshal(f["fileContent"].Value, &content); err != nil || content.DownloadURL == "" {
		return hoster.Link{}, errors.New("icloud: CloudKit answered without a download link")
	}
	name := stringOf(res.Share.Fields["cloudkit.title"])
	if name == "" {
		if b, err := base64.StdEncoding.DecodeString(stringOf(f["encryptedBasename"])); err == nil {
			name = string(b)
		}
	}
	if ext := stringOf(f["extension"]); ext != "" && name != "" && !strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(ext)) {
		name += "." + ext
	}
	// The link holds ${f} where iCloud's page puts the file's name.
	link := strings.ReplaceAll(content.DownloadURL, "${f}", url.PathEscape(name))
	return hoster.Link{URL: link, Name: name, Size: content.Size}, nil
}

func stringOf(f field) string {
	var s string
	_ = json.Unmarshal(f.Value, &s)
	return s
}
