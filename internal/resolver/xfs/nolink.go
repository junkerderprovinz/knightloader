package xfs

import (
	"fmt"
	"html"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxSays is how much of a page's own words go into an error, in runes.
const maxSays = 200

// maxShapes is how many links a page's description names.
const maxShapes = 10

var (
	titlePattern  = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	noticePattern = regexp.MustCompile(`(?is)<(?:div|p|center)\b[^>]*\bclass="[^"]*\b(?:err|alert-danger)\b[^"]*"[^>]*>(.*?)</(?:div|p|center)>` +
		`|<(?:span|b|font)\b[^>]*\bclass="[^"]*\berr\b[^"]*"[^>]*>(.*?)</(?:span|b|font)>`)
	tagPattern  = regexp.MustCompile(`<[^>]*>`)
	hrefPattern = regexp.MustCompile(`"(https?://[^<>"\s]+)"|'(https?://[^<>"'\s]+)'`)
	plainPart   = regexp.MustCompile(`^[A-Za-z]{1,24}$`)
)

// noLinkError is an answer to a download form that holds neither the link nor
// another form.
type noLinkError struct {
	// captcha is set when the form went in with a captcha's answer, which
	// another try would have to ask for again.
	captcha bool
	// says is what the page shows as its error, "" for nothing.
	says string
	// page describes the page for the log.
	page string
}

func (e *noLinkError) Error() string {
	text := "the answer to the download form held no download link"
	if e.captcha {
		text = "the page after the captcha held no download link"
	}
	if e.says != "" {
		text += " and says " + strconv.Quote(e.says)
	}
	return text
}

func newNoLinkError(r reply, pg page, captcha bool) *noLinkError {
	e := &noLinkError{captcha: captcha, says: notice(r.body), page: describe(r, pg)}
	if e.says != "" {
		e.page += ", says " + strconv.Quote(e.says)
	}
	return e
}

// notice is the first error a page shows, in plain words and cut short.
func notice(body string) string {
	for _, m := range noticePattern.FindAllStringSubmatch(body, -1) {
		if text := plainText(m[1] + m[2]); text != "" {
			return text
		}
	}
	return ""
}

func plainText(markup string) string {
	text := strings.Join(strings.Fields(html.UnescapeString(tagPattern.ReplaceAllString(markup, " "))), " ")
	if r := []rune(text); len(r) > maxSays {
		text = string(r[:maxSays])
	}
	return text
}

// describe says what an answer is. Its links lose their ids and tokens, since
// the line ends up in public issues.
func describe(r reply, pg page) string {
	kind := r.contentType
	if kind == "" {
		kind = "no content type"
	}
	title := "no title"
	if m := titlePattern.FindStringSubmatch(r.body); m != nil {
		title = "title " + strconv.Quote(plainText(m[1]))
	}
	forms := "no form"
	if len(pg.forms) > 0 {
		var ops []string
		for _, f := range pg.forms {
			ops = append(ops, strconv.Quote(f.Op))
		}
		forms = "forms " + strings.Join(ops, ", ")
	}
	links := "no links"
	var shapes []string
	for _, u := range pageLinks(r.body) {
		if shape := linkShape(u); len(shapes) < maxShapes && !slices.Contains(shapes, shape) {
			shapes = append(shapes, shape)
		}
	}
	if len(shapes) > 0 {
		links = "links to " + strings.Join(shapes, ", ")
	}
	return fmt.Sprintf("status %d, %s, %s, %s, %s", r.status, kind, title, forms, links)
}

// linkShape is u up to the first part of its path that may be an id or a
// token.
func linkShape(u *url.URL) string {
	shape := u.Host
	for _, part := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if part == "" {
			break
		}
		if !plainPart.MatchString(part) {
			return shape + "/..."
		}
		shape += "/" + part
	}
	return shape
}

// pageLinks are the absolute addresses a page quotes, in markup and scripts.
func pageLinks(body string) []*url.URL {
	var out []*url.URL
	for _, m := range hrefPattern.FindAllStringSubmatch(body, -1) {
		if u, err := url.Parse(html.UnescapeString(m[1] + m[2])); err == nil {
			out = append(out, u)
		}
	}
	return out
}

// linkNaming is the address on a page whose path ends in the file's name, for
// a site whose download servers have a path the patterns do not know. The
// site's own pages name the file too, so those are passed over.
func (s *Site) linkNaming(body, name string) string {
	if name == "" {
		return ""
	}
	for _, u := range pageLinks(body) {
		if _, own := s.Normalize(u.String()); !own && sameName(path.Base(u.Path), name) {
			return u.String()
		}
	}
	return ""
}

// sameName compares file names the way the sites write them into links, with
// underscores for spaces.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.ReplaceAll(a, " ", "_"), strings.ReplaceAll(b, " ", "_"))
}
