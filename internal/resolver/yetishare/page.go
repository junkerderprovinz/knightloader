package yetishare

import (
	"html"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/hoster"
)

var (
	formPattern  = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputPattern = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	attrPattern  = regexp.MustCompile(`(?s)([\w-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	scriptBlock  = regexp.MustCompile(`(?is)<script\b.*?</script>`)

	widgetPattern = regexp.MustCompile(`<div\b[^>]*\bclass="[^"]*\b(cf-turnstile|g-recaptcha|h-captcha)\b[^"]*"[^>]*>`)
	siteKey       = regexp.MustCompile(`data-sitekey\s*=\s*["']([^"']+)["']`)
	// The script's other check, from a service that has shut down.
	solveMedia = regexp.MustCompile(`solvemedia\.com/papi/|adcopy_challenge`)
)

var widgetKinds = map[string]hoster.CaptchaKind{"cf-turnstile": hoster.Turnstile, "g-recaptcha": hoster.Recaptcha, "h-captcha": hoster.HCaptcha}

// The countdown before the continue link, in seconds.
var countdownPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\$\('\.download-timer-seconds'\)\.html\((\d+)\);`),
	regexp.MustCompile(`var\s*seconds\s*=\s*(\d+);`),
	// The data the newest themes hand their timer, as dlTimer({...}) or an
	// x-data attribute.
	regexp.MustCompile(`(?s)(?:dlTimer\(\{|x-data\s*=\s*"\s*\{)[^}]*?\b(?:seconds|cooldown)["']?\s*:\s*"?(\d+)`),
	regexp.MustCompile(`"dwait":\s*"?(\d+)`),
}

// The continue link, which the countdown writes into the page.
var continuePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\$\('\.download-timer'\)\.html\("<a href='(https?://[^<>"]*?)'`),
	regexp.MustCompile(`class='btn btn-free'[^>]*href='([^<>"']*?)'>`),
	regexp.MustCompile(`(https?://[^/\s"'<>]+/[^<>"':]*pt=[^<>"']*)["']`),
	// A page that only sends the browser on.
	regexp.MustCompile(`<script>\s*window\.location\.href\s*=\s*"(/[^"]+)";\s*</script>`),
}

// The download link written into a page.
var linkPatterns = []*regexp.Regexp{
	regexp.MustCompile(`openUrl\(\s*["']((?:https?:)?//[A-Za-z0-9.-]+\.[^/]+/[^<>"]*?[?&]download_token=[A-Za-z0-9]+[^<>"']*?)["']`),
	regexp.MustCompile(`source\s*:\s*["']((?:https?:)?//[A-Za-z0-9.-]+\.[^/]+/[^<>"]*?[?&]download_token=[A-Za-z0-9]+[^<>"']*?)["']`),
	regexp.MustCompile(`["']((?:https?:)?//[A-Za-z0-9.-]+\.[^/]+/[^<>"]*?[?&]download_token=[A-Za-z0-9]+[^<>"']*?)["']`),
}

// filesLink is a link into the script's file store, which a page holds once
// the download is handed out. A theme's own files sit under /themes.
var filesLink = regexp.MustCompile(`"(https?://[^"]+/files/[^"]+)"`)

var (
	// fileID is the number version 5 loads the file's details under.
	fileID = regexp.MustCompile(`showFileInformation\((\d+)`)
	// trigger is the button of a page that downloads straight away.
	trigger = regexp.MustCompile(`triggerFileDownload\((\d+)`)
)

// The name and the size of the file, as the themes write them. Each pattern
// has the name in group 1 or the size in group 1, and some both.
var (
	nameSizePatterns = []*regexp.Regexp{
		regexp.MustCompile(`<h2>\s*([^<>]+?)\s*<b>\s*\(([\d.,]+\s*[KMGT]?B)\)\s*</b>`),
		regexp.MustCompile(`<strong>([^<>"]*?) \((\d+(?:,\d+)?(?:\.\d+)? (?:TB|GB|MB|KB|B))\)<`),
	}
	namePatterns = []*regexp.Regexp{
		regexp.MustCompile(`"name":\s*"([^"]+)"`),
		regexp.MustCompile(`<div class\s*=\s*"[^"]*dl__name"[^>]*>\s*([^<]+?)\s*</div>`),
		regexp.MustCompile(`>\s*(?:Information about|Informação sobre|Informacja o|Nazwa pliku) "([^"]+)"\s*<`),
		regexp.MustCompile(`(?:Filename|Dateiname|Nome|Nazwa Pliku)\s*:\s*</td>\s*<td(?: class="responsiveInfoTable")?>\s*([^<>"]+?)\s*<`),
		regexp.MustCompile(`<meta\s*name\s*=\s*"description[^"]*"\s*content\s*=\s*"\s*(?:Information about|informacje o|Download file -)\s*([^<>"]+?)\s*"`),
	}
	sizePatterns = []*regexp.Regexp{
		regexp.MustCompile(`"fileSize":\s*"([\d.,]+\s*[KMGT]?B)"`),
		regexp.MustCompile(`<div class\s*=\s*"[^"]*dl__size"[^>]*>\s*([\d.,]+\s*[KMGT]?B)`),
		regexp.MustCompile(`Filesize\s*:\s*</span>\s*<span>\s*([\d.,]+\s*[KMGT]?B)\s*<`),
		regexp.MustCompile(`(?:Filesize|Dateigröße|Tamanho|Rozmiar Pliku)\s*:\s*</td>\s*<td(?:\s*class="responsiveInfoTable")?>\s*([\d.,]+\s*[KMGT]?B)\s*<`),
		regexp.MustCompile(`<i class="fas fa-hdd"></i>\s*([\d.,]+\s*[KMGT]?B)\s*<`),
	}
	sizeText = regexp.MustCompile(`([\d.,]+)\s*([KMGT]?B)`)
)

// The messages the script shows instead of a file or a download, in English
// and the languages JDownloader knows them in. They are matched on the
// page's text without its scripts, since the scripts carry the translations
// of every message the script has.
var (
	goneText = regexp.MustCompile(`(?i)File (?:not found|has been removed|has expired)|error_file_has_(?:been_removed|expired)|no longer available|Archivo se ha eliminado|Fichier introuvable|Nie znaleziono pliku|Plik zosta. usuni|Dosya (?:bulunamad|kald)|>\s*Status\s*:?\s*</[^>]*>\s*<[^>]*>\s*(?:Deleted|Usuni.to|Usuni.ty|Silindi)\s*</`)
	// premiumText is a file kept from this visitor: for premium accounts,
	// for members, or for its owner alone.
	premiumText = regexp.MustCompile(`(?i)You must register for a premium account to download files of this size|error_you_must_(?:register_for_a_premium_account_for_filesize|be_a_x_user_to_download_this_file)|You must be a (?:premium|registered) (?:user|member)|can only be downloaded by the initial uploader|(?:File is not publicly available|error_file_is_not_publicly_shared|Plik nie jest publicznie)|You (?:need|have) to be a (?:registered user|member) to download|You are now required to login in order to download|Ten plik jest za du.y do pobrania dla darmowego u.ytkownika`)
	waitText    = regexp.MustCompile(`(?i)(?:You must wait|Você deve esperar)[^<.]*`)
	limitText   = regexp.MustCompile(`(?i)You have reached the (?:maximum permitted downloads|maximum permitted download filesize|maximum daily download limit|maximum band ?width|daily download limit|download limit)|error_you_have_reached_the_(?:download_limit|maximum_daily|maximum_band|maximum_permitted|max_permitted)`)
	busyText    = regexp.MustCompile(`(?i)You have reached the maximum concurrent downloads|Too many concurrent download requests|Osi.gni.to maksymaln. liczb. jednoczesnych pobra`)
	downText    = regexp.MustCompile(`(?i)down for maintenance|class="maintenanceContent"`)
	passwordBox = regexp.MustCompile(`name="(?:filePassword|folderPassword)"`)
)

var (
	hoursText   = regexp.MustCompile(`(?i)(\d+)\s*hours?`)
	minutesText = regexp.MustCompile(`(?i)(\d+)\s*minutes?`)
	secondsText = regexp.MustCompile(`(?i)(\d+)\s*(?:seconds?|segundos)`)
)

// form is one of a page's forms as it would go in.
type form struct {
	action string
	fields url.Values
	inner  string
	// password is the name of the form's password field, "" for none. A
	// sign-in form may hide a second, unnamed one to catch bots.
	password string
}

func readForm(tag, inner string) *form {
	f := &form{action: html.UnescapeString(attrs(tag)["action"]), fields: url.Values{}, inner: inner}
	for _, in := range inputPattern.FindAllStringSubmatch(inner, -1) {
		a := attrs(in[1])
		name := a["name"]
		kind := strings.ToLower(a["type"])
		if name == "" || kind == "submit" || kind == "image" || kind == "button" {
			continue
		}
		if (kind == "checkbox" || kind == "radio") && !strings.Contains(strings.ToLower(in[1]), "checked") {
			continue
		}
		if kind == "password" && f.password == "" {
			f.password = name
		}
		f.fields.Set(name, html.UnescapeString(a["value"]))
	}
	return f
}

func forms(body string) []*form {
	var out []*form
	for _, m := range formPattern.FindAllStringSubmatch(body, -1) {
		out = append(out, readForm(m[1], m[2]))
	}
	return out
}

// continueForm is the form that takes the download on: the one that goes to
// a continue link, else the one the script marks as submitted.
func continueForm(body string) *form {
	all := forms(body)
	for _, f := range all {
		if strings.Contains(f.action, "pt=") {
			return f
		}
	}
	for _, f := range all {
		if f.fields.Has("submitted") {
			return f
		}
	}
	return nil
}

// captchaOf is the check the page asks for with its form, nil for none.
func captchaOf(body, pageURL string) *hoster.Captcha {
	m := widgetPattern.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	key := siteKey.FindStringSubmatch(m[0])
	if key == nil {
		return nil
	}
	return &hoster.Captcha{Kind: widgetKinds[m[1]], SiteKey: key[1], PageURL: pageURL}
}

// answer puts a captcha's answer where the widget would.
func answer(fields url.Values, kind hoster.CaptchaKind, token string) {
	switch kind {
	case hoster.Turnstile:
		fields.Set("cf-turnstile-response", token)
		fields.Set("g-recaptcha-response", token)
	case hoster.HCaptcha:
		fields.Set("h-captcha-response", token)
		fields.Set("g-recaptcha-response", token)
	default:
		fields.Set("g-recaptcha-response", token)
	}
	// The script's own captcha field, left over beside the widget.
	if fields.Has("capcode") {
		fields.Set("capcode", "false")
	}
}

// countdown is how long the page wants before its continue link works.
func countdown(body string) time.Duration {
	if m := first(countdownPatterns, body); m != nil {
		n, _ := strconv.Atoi(m[1])
		return time.Duration(n) * time.Second
	}
	return 0
}

// continueLink is the link the page goes on with, "" for none.
func continueLink(body string) string {
	m := first(continuePatterns, body)
	if m == nil {
		return ""
	}
	link := html.UnescapeString(m[1])
	// Some sites hand the download over through a page of their own that
	// carries the download link as its url parameter.
	if u, err := url.Parse(link); err == nil {
		if inner := u.Query().Get("url"); strings.Contains(inner, "download_token") {
			return inner
		}
	}
	return link
}

// downloadLink is the download link the page holds, "" for none.
func downloadLink(body string) string {
	if m := first(linkPatterns, body); m != nil {
		link := html.UnescapeString(m[1])
		if strings.HasPrefix(link, "//") {
			link = "https:" + link
		}
		return link
	}
	for _, m := range filesLink.FindAllStringSubmatch(body, -1) {
		if !strings.Contains(m[1], "/themes/") {
			return html.UnescapeString(m[1])
		}
	}
	return ""
}

// isDownload reports whether link points at the script's file store rather
// than at a page.
func isDownload(link string) bool {
	return strings.Contains(link, "download_token=") || strings.Contains(link, "/files/")
}

// nameAndSize reads the file's name and size off a page.
func nameAndSize(body string) (string, int64) {
	var name, size string
	if m := first(nameSizePatterns, body); m != nil {
		name, size = m[1], m[2]
	}
	if m := first(namePatterns, body); name == "" && m != nil {
		name = m[1]
	}
	if m := first(sizePatterns, body); size == "" && m != nil {
		size = m[1]
	}
	var n int64
	if m := sizeText.FindStringSubmatch(size); m != nil {
		n = ParseSize(m[1], m[2])
	}
	return strings.TrimSpace(html.UnescapeString(name)), n
}

// visible is a page's text without its scripts.
func visible(body string) string { return scriptBlock.ReplaceAllString(body, "") }

// parseWait reads a wait written out in words, such as "You must wait 10
// minutes 30 seconds between downloads".
func parseWait(s string) time.Duration {
	var d time.Duration
	for _, unit := range []struct {
		p *regexp.Regexp
		d time.Duration
	}{{hoursText, time.Hour}, {minutesText, time.Minute}, {secondsText, time.Second}} {
		if m := unit.p.FindStringSubmatch(s); m != nil {
			n, _ := strconv.Atoi(m[1])
			d += time.Duration(n) * unit.d
		}
	}
	return d
}

// ParseSize reads a size as the script writes it, in binary units.
func ParseSize(figure, unit string) int64 {
	v, err := strconv.ParseFloat(strings.ReplaceAll(figure, ",", ""), 64)
	if err != nil {
		return 0
	}
	shift := max(strings.IndexByte("BKMGT", strings.ToUpper(unit)[0]), 0)
	return int64(math.Round(v * math.Pow(1024, float64(shift))))
}

// attrs reads the attributes of one tag, names lower-cased.
func attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrPattern.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(m[1])] = m[2] + m[3] + m[4]
	}
	return out
}

func first(list []*regexp.Regexp, body string) []string {
	for _, p := range list {
		if m := p.FindStringSubmatch(body); m != nil {
			return m
		}
	}
	return nil
}
