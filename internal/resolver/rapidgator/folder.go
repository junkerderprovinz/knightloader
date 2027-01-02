package rapidgator

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
)

// FolderPause is how long a walk waits between two pages, as JDownloader's
// plugin does.
const FolderPause = 500 * time.Millisecond

var errFolderGone = &hoster.Refusal{Reason: core.ReasonGone, Msg: "rapidgator: the folder has been deleted or never existed"}

var (
	folderPath = regexp.MustCompile(`^/folder/(\d+)(?:/.*)?$`)
	folderName = regexp.MustCompile(`(?is)Downloading\s*:\s*</strong>(.*?)</p>`)
	// folderItem is a line's link. The table cell before a subfolder tells it
	// from the links to the other pages.
	folderItem = regexp.MustCompile(`"(/file/(?:[0-9a-fA-F]{32}|\d+)/[^"]*)"|<td[^>]*>\s*<a href="(/folder/\d+/[^"?]*)"`)
	folderSize = regexp.MustCompile(`(?i)>\s*([\d.,]+)\s*([KMGT]?B)\s*<`)
	folderPage = regexp.MustCompile(`"/folder/(\d+)/[^">]*[?&;]page=(\d+)`)
)

// Folders opens public folder links without a login.
type Folders struct {
	Client *Client
	// Pause spaces the pages of one walk.
	Pause time.Duration
}

var _ resolver.FolderLister = Folders{}

func (Folders) Match(raw string) bool {
	_, ok := folderOf(raw)
	return ok
}

// folderOf is the path of the folder page raw names.
func folderOf(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || hostalias.Canonical(u.Hostname()) != Site || !folderPath.MatchString(u.Path) {
		return "", false
	}
	return u.EscapedPath(), true
}

// List opens a folder link into one row per file, each subfolder under its
// own name. Any other link yields nothing.
func (f Folders) List(ctx context.Context, raw, _ string) ([]resolver.Listing, error) {
	page, ok := folderOf(raw)
	if !ok {
		return nil, nil
	}
	w := folderWalk{Folders: f, seen: map[string]bool{}, files: map[string]int{}}
	if err := w.open(ctx, page, "", 0); err != nil {
		return nil, err
	}
	return w.found, nil
}

// folderWalk is one folder link being opened.
type folderWalk struct {
	Folders
	found []resolver.Listing
	// seen holds the folders opened or about to be, which may hold each
	// other, and files where a file already listed stands in found.
	seen  map[string]bool
	files map[string]int
	asked bool
}

// open adds every file under the folder at link. A subfolder that is gone
// meanwhile is passed over.
func (w *folderWalk) open(ctx context.Context, link, parent string, depth int) error {
	id := folderPath.FindStringSubmatch(link)[1]
	w.seen[id] = true
	var dir string
	var inside []string
	for page, last := 1, 1; page <= last; page++ {
		body, err := w.read(ctx, link, page)
		if err != nil {
			return err
		}
		if page == 1 {
			dir = resolver.Subfolder(parent, nameOfFolder(body, link))
		}
		before := len(w.found) + len(inside)
		inside = append(inside, w.add(body, dir)...)
		if len(w.found) >= resolver.MaxListing {
			w.found = w.found[:resolver.MaxListing]
			return nil
		}
		// The site answers a page past the end with the last one.
		if len(w.found)+len(inside) == before {
			break
		}
		for _, m := range folderPage.FindAllStringSubmatch(body, -1) {
			if n, err := strconv.Atoi(m[2]); err == nil && m[1] == id {
				last = max(last, n)
			}
		}
	}
	if depth == resolver.MaxDepth {
		return nil
	}
	for _, sub := range inside {
		if err := w.open(ctx, sub, dir, depth+1); err != nil && !hoster.IsGone(err) {
			return err
		}
		if len(w.found) >= resolver.MaxListing {
			return nil
		}
	}
	return nil
}

// add lists the files of one page under dir and returns its subfolders not
// met before.
func (w *folderWalk) add(body, dir string) (inside []string) {
	items := folderItem.FindAllStringSubmatchIndex(body, -1)
	for i, m := range items {
		if m[4] >= 0 {
			sub := html.UnescapeString(body[m[4]:m[5]])
			if id := folderPath.FindStringSubmatch(sub)[1]; !w.seen[id] {
				w.seen[id] = true
				inside = append(inside, sub)
			}
			continue
		}
		end := len(body)
		if i+1 < len(items) {
			end = items[i+1][0]
		}
		var size int64
		if s := folderSize.FindStringSubmatch(body[m[1]:end]); s != nil {
			size = parseSize(s[1], s[2])
		}
		file := html.UnescapeString(body[m[2]:m[3]])
		link, _ := Normalize("https://" + Site + file)
		if at, ok := w.files[link]; ok {
			w.found[at].Size = max(w.found[at].Size, size)
			continue
		}
		w.files[link] = len(w.found)
		w.found = append(w.found, resolver.Listing{URL: link, Name: lastPart(file), Size: size, Folder: dir})
	}
	return inside
}

func (w *folderWalk) read(ctx context.Context, link string, page int) (string, error) {
	if w.asked {
		if err := hoster.Sleep(ctx, w.Pause); err != nil {
			return "", err
		}
	}
	w.asked = true
	if page > 1 {
		link += "?page=" + strconv.Itoa(page)
	}
	body, resp, err := w.Client.get(ctx, link)
	switch {
	case err != nil:
		return "", err
	case resp.StatusCode == http.StatusNotFound || !strings.HasPrefix(resp.Request.URL.Path, "/folder/") || strings.Contains(body, "E_FOLDERNOTFOUND"):
		return "", errFolderGone
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("rapidgator: the folder page answered %d", resp.StatusCode)
	}
	return body, nil
}

// nameOfFolder is the name its page gives a folder, or else the one in its
// link.
func nameOfFolder(body, link string) string {
	for _, p := range []*regexp.Regexp{folderName, titlePattern} {
		if m := p.FindStringSubmatch(body); m != nil {
			if name := strings.Join(strings.Fields(html.UnescapeString(markup.ReplaceAllString(m[1], " "))), " "); name != "" {
				return name
			}
		}
	}
	return lastPart(link)
}

// lastPart is the name a link ends with, without the .html the site adds.
func lastPart(link string) string {
	name := strings.TrimSuffix(path.Base(link), ".html")
	if plain, err := url.PathUnescape(name); err == nil {
		return plain
	}
	return name
}
