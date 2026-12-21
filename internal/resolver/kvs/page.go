package kvs

import (
	"cmp"
	"html"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// stream is one quality of a video.
type stream struct {
	url    string
	height int
	hls    bool
}

// video is what a video page offers.
type video struct {
	title   string
	streams []stream
	// embed is the site's own embed page the page shows its player in, for a
	// page without the player's settings.
	embed string
	// relay is the page's call to generate_mp4, for a video the site relays
	// from ok.ru.
	relay *relay
}

// flashvars are the settings a page hands KVS's player: the video's links by
// quality, the labels of the qualities and the licence code that scrambles
// the links. Newer players give the object a made-up name, so it is found by
// what is in it. A page can hold other objects with a video_url, such as the
// page's own address for sharing, which link to no video.
func flashvars(body string) map[string]string {
	for _, m := range objectStart.FindAllStringIndex(body, -1) {
		obj, ok := object(body, m[1]-1)
		if !ok {
			continue
		}
		for key, value := range obj {
			if streamKey.MatchString(key) && mediaLink.MatchString(value) {
				return obj
			}
		}
	}
	return nil
}

var mediaLink = regexp.MustCompile(`(?i)^function/0/|/get_file/|\.(?:mp4|m3u8)\b`)

var objectStart = regexp.MustCompile(`[=(,]\s*\{`)

// object reads the JavaScript object literal at body[i], keeping the values
// written as strings or bare words. Anything else, such as a function, is
// stepped over.
func object(body string, i int) (map[string]string, bool) {
	obj := map[string]string{}
	i++
	for {
		i = skipSpace(body, i)
		if i >= len(body) {
			return nil, false
		}
		if body[i] == '}' {
			return obj, true
		}
		var key string
		switch {
		case body[i] == '\'' || body[i] == '"':
			key, i = quoted(body, i)
		default:
			j := i
			for j < len(body) && (isWord(body[j]) || body[j] == '$') {
				j++
			}
			key, i = body[i:j], j
		}
		if key == "" {
			return nil, false
		}
		i = skipSpace(body, i)
		if i >= len(body) || body[i] != ':' {
			return nil, false
		}
		i = skipSpace(body, i+1)
		if i >= len(body) {
			return nil, false
		}
		if body[i] == '\'' || body[i] == '"' {
			// What is added to the string, such as a keyword the page
			// knows only once it runs, is left out.
			obj[key], i = quoted(body, i)
			i = skipValue(body, i)
		} else {
			j := skipValue(body, i)
			obj[key] = strings.TrimSpace(body[i:j])
			i = j
		}
		i = skipSpace(body, i)
		switch {
		case i < len(body) && body[i] == ',':
			i++
		case i < len(body) && body[i] == '}':
			return obj, true
		default:
			return nil, false
		}
	}
}

func isWord(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		switch {
		case s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r':
			i++
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return len(s)
			}
			i += end
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return len(s)
			}
			i += end + 4
		default:
			return i
		}
	}
	return i
}

// quoted reads the string literal at s[i] and returns its text and the index
// behind it.
func quoted(s string, i int) (string, int) {
	q := s[i]
	var b strings.Builder
	for i++; i < len(s); i++ {
		c := s[i]
		switch {
		case c == q:
			return b.String(), i + 1
		case c == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'u':
				if i+4 < len(s) {
					if r, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
						b.WriteRune(rune(r))
						i += 4
						continue
					}
				}
				b.WriteByte('u')
			default:
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), i
}

// skipValue steps over a value that is no string, up to the comma or brace
// that ends it, with whatever brackets and strings it holds.
func skipValue(s string, i int) int {
	depth := 0
	for i < len(s) {
		switch c := s[i]; {
		case c == '\'' || c == '"' || c == '`':
			_, i = quoted(s, i)
			continue
		case c == '{' || c == '(' || c == '[':
			depth++
		case c == '}' || c == ')' || c == ']':
			if depth == 0 {
				return i
			}
			depth--
		case c == ',' && depth == 0:
			return i
		}
		i++
	}
	return i
}

var picture = regexp.MustCompile(`\.(?:jpe?g|png|gif|webp)(?:/|\?|$)`)

var streamKey = regexp.MustCompile(`^video_(?:alt_)?url\d*$`)

// addPlayerStreams adds the qualities the player's settings offer, with their
// links put right and made absolute against page.
func (v *video) addPlayerStreams(fv map[string]string, page *url.URL) {
	for key, value := range fv {
		if !streamKey.MatchString(key) {
			continue
		}
		link := absolute(page, unscramble(value, fv["license_code"]))
		if link == "" {
			continue
		}
		h := labelHeight(fv[key+"_text"])
		if fv[key+"_fhd"] == "1" {
			h = max(h, 1080)
		}
		if fv[key+"_hd"] == "1" {
			h = max(h, 720)
		}
		v.add(link, h)
	}
}

// add keeps link as a quality of the video when it is the video itself rather
// than a preview or an advert's.
func (v *video) add(link string, height int) {
	lower := strings.ToLower(link)
	hls := strings.Contains(lower, ".m3u8")
	if !hls && !strings.Contains(lower, "/get_file/") && !strings.Contains(lower, ".mp4") {
		return
	}
	if strings.Contains(lower, "_preview") || strings.Contains(lower, "_trailer") || strings.Contains(lower, "preview.mp4") || picture.MatchString(lower) {
		return
	}
	if slices.ContainsFunc(v.streams, func(s stream) bool { return s.url == link }) {
		return
	}
	if height == 0 {
		height = urlHeight(link)
	}
	v.streams = append(v.streams, stream{url: link, height: height, hls: hls})
}

// best puts the qualities in the order they are tried: the highest first, and
// a quality of unknown height behind the known ones.
func (v *video) best() {
	slices.SortStableFunc(v.streams, func(a, b stream) int { return cmp.Compare(b.height, a.height) })
}

func absolute(page *url.URL, link string) string {
	if !strings.HasPrefix(link, "http") && !strings.HasPrefix(link, "/") {
		return ""
	}
	u, err := page.Parse(html.UnescapeString(link))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

var (
	labelPixels = regexp.MustCompile(`^(\d{3,4})p?\b`)
	urlPixels   = regexp.MustCompile(`(?i)[_-](\d{3,4})p?\.mp4`)
	urlLabel    = regexp.MustCompile(`(?i)_(sd|hd|hq|fhd|lq)\.mp4`)
)

// labelHeight is the height a quality's label stands for, 0 for one it does
// not say.
func labelHeight(label string) int {
	label = strings.TrimSpace(label)
	if m := labelPixels.FindStringSubmatch(label); m != nil {
		h, _ := strconv.Atoi(m[1])
		return h
	}
	switch strings.ToUpper(label) {
	case "4K", "UHD":
		return 2160
	case "2K":
		return 1440
	case "FHD", "FULL HD":
		return 1080
	case "HD", "HQ", "HIGH":
		return 720
	case "SD":
		return 480
	case "LQ", "LOW", "STANDARD":
		return 360
	}
	return 0
}

func urlHeight(link string) int {
	if m := urlPixels.FindStringSubmatch(link); m != nil {
		h, _ := strconv.Atoi(m[1])
		return h
	}
	if m := urlLabel.FindStringSubmatch(link); m != nil {
		return labelHeight(m[1])
	}
	return 0
}

// unscramble puts right a link the page scrambled with its licence code, one
// that starts with function/0/, as KVS's player does before it plays it. The
// first 32 characters of the hash in the link's path are swapped around by a
// key the licence code gives. Any other link comes back as it is.
func unscramble(link, licence string) string {
	const prefix, hashLen = "function/0/", 32
	if !strings.HasPrefix(link, prefix) {
		return link
	}
	link = link[len(prefix):]
	key := licenceKey(licence)
	parts := strings.Split(link, "/")
	if len(parts) < 6 || len(parts[5]) < hashLen || len(key) < hashLen {
		return ""
	}
	hash := []byte(parts[5][:hashLen])
	for k := hashLen - 1; k >= 0; k-- {
		l := k
		for _, d := range key[k:] {
			l += d
		}
		l %= hashLen
		hash[k], hash[l] = hash[l], hash[k]
	}
	parts[5] = string(hash) + parts[5][hashLen:]
	return strings.Join(parts, "/")
}

// licenceKey is the row of digits the player swaps a link's hash by.
func licenceKey(licence string) []int {
	licence = strings.ReplaceAll(licence, "$", "")
	digits := make([]int, len(licence))
	for i, c := range licence {
		if c < '0' || c > '9' {
			return nil
		}
		digits[i] = int(c - '0')
	}
	if len(digits) < 2 {
		return nil
	}
	ones := strings.ReplaceAll(licence, "0", "1")
	half := len(ones) / 2
	front, err1 := strconv.Atoi(ones[:half+1])
	back, err2 := strconv.Atoi(ones[half:])
	if err1 != nil || err2 != nil {
		return nil
	}
	diff := strconv.Itoa(4 * abs(front-back))
	var key []int
	for i := 0; i < len(diff) && i <= half; i++ {
		for o := range 4 {
			if i+o >= len(digits) {
				return key
			}
			key = append(key, (digits[i+o]+int(diff[i]-'0'))%10)
		}
	}
	return key
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

var (
	sourceTag   = regexp.MustCompile(`(?is)<source\b[^>]*>`)
	tagSrc      = regexp.MustCompile(`(?i)\bsrc\s*=\s*["']([^"']+)["']`)
	tagType     = regexp.MustCompile(`(?i)\btype\s*=\s*["']video/`)
	tagLabel    = regexp.MustCompile(`(?i)\b(?:title|label|size|res)\s*=\s*["']([^"']+)["']`)
	getFileLink = regexp.MustCompile(`(?:https?://[\w.-]+(?::\d+)?)?/get_file/[^"'<>\s]+`)
	selfEmbed   = regexp.MustCompile(`(?i)<iframe[^>]+src\s*=\s*["']((?:https?:)?//[^"']+/embed/\d+/?)["']`)
)

// addPageStreams takes the qualities from the page's own video tag and links,
// for a player that does without settings.
func (v *video) addPageStreams(body string, page *url.URL) {
	for _, tag := range sourceTag.FindAllString(body, -1) {
		src := tagSrc.FindStringSubmatch(tag)
		if src == nil || !tagType.MatchString(tag) {
			continue
		}
		h := 0
		if m := tagLabel.FindStringSubmatch(tag); m != nil {
			h = labelHeight(m[1])
		}
		if link := absolute(page, src[1]); link != "" {
			v.add(link, h)
		}
	}
	if len(v.streams) > 0 {
		return
	}
	for _, m := range getFileLink.FindAllString(body, -1) {
		if link := absolute(page, m); link != "" {
			v.add(link, 0)
		}
	}
}

// readVideo reads what a video page at page offers.
func readVideo(body string, page *url.URL) video {
	v := video{title: title(body, page), relay: relayCall(body)}
	if fv := flashvars(body); fv != nil {
		if t := strings.TrimSpace(fv["video_title"]); t != "" {
			v.title = t
		}
		v.addPlayerStreams(fv, page)
	} else {
		v.addPageStreams(body, page)
	}
	if len(v.streams) == 0 {
		if m := selfEmbed.FindStringSubmatch(body); m != nil {
			if u, err := page.Parse(m[1]); err == nil && u.Hostname() == page.Hostname() && u.Path != page.Path {
				v.embed = u.String()
			}
		}
	}
	v.best()
	return v
}

var (
	ogTitle    = regexp.MustCompile(`(?is)<meta[^>]+property\s*=\s*["']og:title["'][^>]+content\s*=\s*["']([^"']+)["']`)
	h1Title    = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	htmlTitle  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	embedTitle = regexp.MustCompile(`(?i)\s*[/-]\s*Embed\s*(?:Player|Video)\s*$`)
	tags       = regexp.MustCompile(`<[^>]*>`)
)

// title is the video's title as the page gives it: its Open Graph title, its
// heading or the page's title, and the last part of its address otherwise.
func title(body string, page *url.URL) string {
	for _, re := range []*regexp.Regexp{ogTitle, h1Title, htmlTitle} {
		if m := re.FindStringSubmatch(body); m != nil {
			t := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(m[1], ""))), " ")
			if t = embedTitle.ReplaceAllString(t, ""); t != "" {
				return t
			}
		}
	}
	slug := path.Base(strings.TrimSuffix(page.Path, "/"))
	if slug == "." || slug == "/" {
		return ""
	}
	return strings.ReplaceAll(strings.TrimSuffix(slug, ".html"), "-", " ")
}

// fileName is the name the video is saved under.
func fileName(title string) string {
	if title == "" {
		return ""
	}
	return strings.NewReplacer("/", " ", "\\", " ").Replace(title) + ".mp4"
}

var (
	gonePattern = regexp.MustCompile(`(?i)>\s*(?:Sorry, this video was deleted per copyright owner request|Video has been removed due to a violation of the Terms and Conditions|Deleted by the owner request|This video has been removed|Video removed due to DMCA|Video is not found|DMCA Takedown, This video was deleted per|This video no longer exists|The video has been deleted)|location\.href\s*=\s*'/404\.php'`)
	notFoundURL = regexp.MustCompile(`(?i)^/(?:4(?:04|10)\.php.*)?$`)
)

// privateTexts are what a page says in place of a private video.
var privateTexts = []string{
	"This video is a private video uploaded by",
	"Only active members can watch private videos",
	"This is a private video. You must be",
	"You are not allowed to watch this video",
	"Das ist ein privates Video des Benutzers",
	"Zugang zu den privaten Videos haben nur registrierte Benutzer",
	"Es el video privado del usuario",
	"Este video privado e de usuario",
	"Seulement les utilisateurs enregistrés du site peuvent avoir",
	"Questo è il video personale dell'utente",
	"Cette vidéo est privée d'utilisateur",
	"Это личное видео пользователя",
	"Только зарегистрированные пользователи сайта могут иметь доступ к личным видео",
}

// private is what the page says about a private video in its place, "" for a
// page that shows its video.
func private(body string) string {
	for _, t := range privateTexts {
		i := strings.Index(body, t)
		if i < 0 {
			continue
		}
		end := strings.IndexByte(body[i:], '<')
		if end < 0 {
			end = len(body) - i
		}
		return strings.Join(strings.Fields(html.UnescapeString(body[i:i+end])), " ")
	}
	return ""
}
