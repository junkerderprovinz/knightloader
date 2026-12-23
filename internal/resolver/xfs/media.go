package xfs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Media is what a site hosts, when it is more than files.
type Media int

const (
	// Files is a file hoster, whose pages lead through the download forms.
	Files Media = iota
	// Video is a video hoster. The client takes what the player plays, a
	// file or an HLS stream yt-dlp fetches, and the script's own video
	// download where the player plays nothing it can read (see
	// Site.Original).
	Video
	// Picture is an image host, whose page shows the picture in full.
	Picture
)

// base is what a site of the kind reads its pages with where its own
// patterns leave a field nil.
func (m Media) base() Patterns {
	p := Classic
	if m == Video {
		p.Gone = videoGone
		p.Link = slices.Concat([]*regexp.Regexp{directDownloadLink}, Classic.Link)
	}
	return p
}

var (
	// videoGone adds the words of the video templates to the script's.
	videoGone = regexp.MustCompile(Classic.Gone.String() + `|(?i)>\s*(?:File was deleted|Video not found|Video (?:is )?(?:removed|deleted|unavailable)|This video (?:has been|was) (?:removed|deleted)|File is no longer available)\b`)

	// directDownloadLink is the script's video download handing out the file.
	directDownloadLink = regexp.MustCompile(`href="(https?://[^"]+)"[^>]*>\s*(?:<i[^>]*>[^<]*</i>)?\s*Direct Download Link`)
)

// ErrNoStreams is a video that plays as an HLS stream while yt-dlp, which
// fetches those, is not running.
var ErrNoStreams = errors.New("the video plays as an HLS stream, which only yt-dlp fetches, and yt-dlp is not running")

// Stream is what a video site's player plays, or the picture an image host's
// page shows.
type Stream struct {
	// Title is what the page calls the video or picture, without an
	// extension.
	Title string
	URL   string
	// HLS is set for a playlist of segments, which yt-dlp fetches rather
	// than the engine.
	HLS bool
	// Referer is the page the player is on, which the site's video servers
	// want to see.
	Referer string
	// ID is the file's code.
	ID string
}

// FileName is the name the file is saved under: the title with the
// extension of the file the site serves, mp4 for a stream.
func (s Stream) FileName() string {
	ext := ".mp4"
	if u, err := url.Parse(s.URL); err == nil && !s.HLS && mediaExt[strings.ToLower(path.Ext(u.Path))] {
		ext = strings.ToLower(path.Ext(u.Path))
	}
	return s.Title + ext
}

var mediaExt = map[string]bool{
	".mp4": true, ".mkv": true, ".webm": true, ".avi": true, ".mov": true, ".flv": true, ".m4v": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true,
}

// MediaDownloader is the Downloader of a video or picture site, which also
// takes what the player plays or the page shows.
type MediaDownloader interface {
	Downloader
	// HandoverStream starts the transfer of a player's stream: a file through
	// the engine under s.FileName with the player's page as its referer, and
	// an HLS playlist through yt-dlp. relink reads the player again for a
	// fresh address. Pause, Resume and Remove go to whichever took the task.
	// It returns ErrNoStreams for an HLS playlist while yt-dlp is not running.
	HandoverStream(taskID string, s Stream, conns int, relink func(context.Context) (Stream, error)) error
}

// mediaPath is a video's or picture's link: the file page, the player page
// under /e/, /emb or /embed-, or the download page under /d/.
var mediaPath = regexp.MustCompile(`^/(?:e/|d/|v/|f/|embed/|embed-|emb)?([A-Za-z0-9]{12})(?:-\d+x\d+)?(?:\.html)?(?:/[^/]*)?$`)

// openMedia reads the page of a video's or picture's link in s, the player
// page where the site has one apart. It returns the step that sends the form
// of the original's download where the site offers that, and the player's
// stream otherwise.
func (c *Client) openMedia(ctx context.Context, s *Session, link string) (*Page, error) {
	norm, ok := c.site.Normalize(link)
	if !ok {
		return nil, fmt.Errorf("%s is not a link to a file", link)
	}
	code := path.Base(norm)
	pageURL := c.base.String() + "/" + code
	if c.site.Player != "" {
		pageURL = c.base.String() + fmt.Sprintf(c.site.Player, code)
	}
	// Many sites move their players to mirror domains that keep the code.
	// The pages go without a referer, which some players refuse when it is
	// the site's own.
	r, err := s.get(ctx, pageURL, "")
	for hop := 0; err == nil && r.location != nil && hop < 3 && strings.Contains(strings.ToLower(r.location.Path), code); hop++ {
		r, err = s.get(ctx, r.location.String(), "")
	}
	if to := mirrorScript(r.body, r.at, code); err == nil && r.location == nil && to != "" {
		r, err = s.get(ctx, to, "")
	}
	if f := readPage(r.body, c.pat).formWith("embed"); err == nil && r.location == nil && f != nil {
		r, err = pressPlay(ctx, s, r, f, code)
	}
	switch {
	case err != nil:
		return nil, err
	case r.status == http.StatusNotFound || r.status == http.StatusGone:
		return nil, ErrGone
	case r.location != nil:
		return nil, fmt.Errorf("the video page sent the request on to %s", r.location.Host)
	}
	pg := readPage(r.body, c.pat)
	switch {
	case pg.gone:
		return nil, ErrGone
	case r.status != http.StatusOK:
		return nil, fmt.Errorf("the video page answered %d", r.status)
	// A page that never names the code is another video's, which some sites
	// show for a code they do not know.
	case !c.site.CodeOffPage && !strings.Contains(strings.ToLower(r.body), code):
		return nil, ErrGone
	}
	// The script's name for the file is cut short with an ellipsis on some
	// templates, where the page title still has it whole.
	name := pg.name
	if name == "" || strings.HasSuffix(name, "\u2026") {
		name = cmp.Or(pageTitle(r.body, c.site), name)
	}
	if c.site.Media == Picture {
		return picture(r.body, r.at, code, name)
	}
	if c.site.Play != nil {
		return c.play(ctx, s, r, code, name)
	}
	p, playing := played(r.body, r.at, code, name)
	if playing && !c.site.Original {
		return p, nil
	}
	if o, err := c.original(ctx, s, r.body, r.at, code); o != nil || err != nil {
		if o != nil && o.Name == "" {
			o.Name = cmp.Or(name, code)
			if trimExt(o.Name) == o.Name {
				o.Name += ".mp4"
			}
		}
		return o, err
	}
	if playing {
		return p, nil
	}
	// Some sites play the video only after a form that asks the visitor to
	// wait and go on.
	if f := pg.downloadForm(false); f != nil {
		p := &Page{Name: name, Countdown: pg.countdown, URL: r.at, body: r.body, s: s}
		p.form = &Form{Op: f.Op, Action: f.Action, Fields: f.Fields, Password: f.Password, buttons: f.buttons, inner: f.inner}
		p.Captcha = captchaOf(p.form, r.at)
		if err := s.picture(ctx, p.Captcha); err != nil {
			return nil, err
		}
		return p, nil
	}
	return &Page{Name: name, URL: r.at}, ErrNoPlayer
}

// pressPlay sends the form a player page posts when the visitor presses
// play, on a site whose player loads only then, and returns the answer.
func pressPlay(ctx context.Context, s *Session, r reply, f *Form, code string) (reply, error) {
	action, err := url.Parse(r.at)
	if err == nil {
		action, err = action.Parse(f.Action)
	}
	if err != nil {
		return reply{}, fmt.Errorf("the play form goes nowhere: %w", err)
	}
	form := Form{Op: f.Op, Action: f.Action, Fields: maps.Clone(f.Fields)}
	form.Fields.Set("file_code", code)
	answer, err := s.send(ctx, http.MethodPost, action.String(), &form, r.at)
	answer.at = action.String()
	return answer, err
}

// Fetch reads an address the player asks its site for, relative to the
// player page and with it as referer.
type Fetch func(ctx context.Context, target string) (string, error)

// play reads the player on the page r through the site's own Play.
func (c *Client) play(ctx context.Context, s *Session, r reply, code, name string) (*Page, error) {
	fetch := func(ctx context.Context, target string) (string, error) {
		u, err := url.Parse(r.at)
		if err == nil {
			u, err = u.Parse(target)
		}
		if err != nil {
			return "", err
		}
		got, err := s.get(ctx, u.String(), r.at)
		switch {
		case err != nil:
			return "", err
		case got.status != http.StatusOK:
			return "", fmt.Errorf("the player's request to %s answered %d", u.Path, got.status)
		}
		return got.body, nil
	}
	st, err := c.site.Play(ctx, r.body, r.at, fetch)
	if err != nil {
		return &Page{Name: name, URL: r.at}, err
	}
	// The address goes to other programs, which would read some texts as an
	// option or a file of this machine.
	if u, err := url.Parse(st.URL); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return &Page{Name: name, URL: r.at}, ErrNoPlayer
	}
	st.ID, st.Referer = code, r.at
	st.Title = cmp.Or(trimExt(name), trimExt(st.Title), code)
	return &Page{Name: st.FileName(), Direct: st.URL, Stream: &st, URL: r.at}, nil
}

// scriptRedirect is an address a script sends the window on to, leaving
// out the frame's parent, where a player's "watch on site" button goes.
var scriptRedirect = regexp.MustCompile(`(?:^|[^.\w])(?:window\.)?location\.href\s*=\s*['"](https?://[^'"]+)['"]`)

// mirrorScript is the mirror a page without a player sends the browser on
// to with a script, a page on another domain under the same code, or ""
// for none.
func mirrorScript(body, pageURL, code string) string {
	at, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	if _, ok := readPlayer(body, pageURL); ok {
		return ""
	}
	for _, m := range scriptRedirect.FindAllStringSubmatch(body, -1) {
		if u, err := url.Parse(m[1]); err == nil && u.Host != at.Host && strings.Contains(strings.ToLower(u.Path), code) {
			return m[1]
		}
	}
	return ""
}

// played is the page of what the player on body plays, named name, false
// when it plays nothing the client can read.
func played(body, pageURL, code, name string) (*Page, bool) {
	st, ok := readPlayer(body, pageURL)
	if !ok {
		return nil, false
	}
	st.ID, st.Title = code, trimExt(name)
	if st.Title == "" {
		st.Title = code
	}
	return &Page{Name: st.FileName(), Direct: st.URL, Stream: &st, URL: pageURL}, true
}

// picture is the page of a picture's full size on an image host's page at
// pageURL. The full picture is named after the file's code, which sets it
// apart from the thumbnails beside it, and a thumbnail named so sits under
// /th/.
func picture(body, pageURL, code, name string) (*Page, error) {
	full := ""
	for _, m := range regexp.MustCompile(`["'](https?://[^"'<>\s]+/`+code+`\.(?:jpe?g|png|gif|webp|bmp)(?:/[^"'<>\s]*)?)["']`).FindAllStringSubmatch(body, -1) {
		if !strings.Contains(m[1], "/th/") {
			full = m[1]
			break
		}
	}
	if full == "" {
		return &Page{Name: name, URL: pageURL}, ErrNoPlayer
	}
	st := Stream{Title: trimExt(name), URL: full, Referer: pageURL, ID: code}
	if st.Title == "" {
		st.Title = code
	}
	return &Page{Name: st.FileName(), Direct: st.URL, Stream: &st, URL: pageURL}, nil
}

// originalWait is how long the form of the video download wants before it goes
// in. Sent sooner, the script answers with a security error.
const originalWait = 5 * time.Second

// downloadModes are the qualities the script's video download offers, best
// first: the original as uploaded, then the encodes from the highest down.
var downloadModes = []string{"o", "x", "h", "n", "l"}

// original is the step that sends the form for the video's best download,
// nil without an error when the page offers no download, or none that goes
// ahead without premium.
func (c *Client) original(ctx context.Context, s *Session, body, pageURL, code string) (*Page, error) {
	links := regexp.MustCompile(`["'](?:https?://[^"'/]+)?(/d/`+code+`_([a-z]))["']`).FindAllStringSubmatch(body, -1)
	calls := regexp.MustCompile(`download_video\('`+code+`','([a-z])','([^'"<>]+)'\)`).FindAllStringSubmatch(body, -1)
	var target string
	for _, mode := range downloadModes {
		for _, m := range links {
			if m[2] == mode && target == "" {
				target = m[1]
			}
		}
		for _, m := range calls {
			if m[1] == mode && target == "" {
				target = "/dl?op=download_orig&id=" + code + "&mode=" + mode + "&hash=" + url.QueryEscape(m[2])
			}
		}
	}
	if target == "" {
		return nil, nil
	}
	at, err := url.Parse(pageURL)
	if err == nil {
		at, err = at.Parse(target)
	}
	if err != nil {
		return nil, nil
	}
	r, err := s.get(ctx, at.String(), pageURL)
	if err != nil || r.location != nil || r.status != http.StatusOK {
		return nil, err
	}
	pg := readPage(r.body, c.pat)
	if pg.premiumOnly || pg.gone {
		return nil, nil
	}
	p := &Page{Name: pg.name, Size: pg.size, Countdown: max(pg.countdown, originalWait), URL: r.at, body: r.body, s: s}
	if pg.link != "" {
		p.Direct = pg.link
		return p, nil
	}
	f := pg.formWith("download_orig")
	if f == nil {
		f = pg.downloadForm(false)
	}
	if f == nil {
		return nil, nil
	}
	p.form = &Form{Op: f.Op, Action: f.Action, Fields: f.Fields, Password: f.Password, buttons: f.buttons, inner: f.inner}
	p.Captcha = captchaOf(p.form, r.at)
	if err := s.picture(ctx, p.Captcha); err != nil {
		return nil, err
	}
	return p, nil
}

// ErrNoPlayer is a page the client finds neither a download nor a player nor a
// picture on that it can read.
var ErrNoPlayer = errors.New("the page has neither a download nor a player nor a picture the client can read")
