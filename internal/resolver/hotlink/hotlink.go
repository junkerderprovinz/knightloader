// Package hotlink is Hotlink.cc on the XFileSharing client. Its file page
// holds the second form straight away under an op of its own, download_orig,
// with a countdown of a minute. Videos are kept for premium accounts and wait
// for a premium login or a debrid service. Now and then a script checks a
// visitor before the page, which the client passes the way the script does.
//
// The page patterns and the check follow JDownloader's HotlinkCc plugin
// (GPLv3). There is no own login.
package hotlink

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Hotlink.cc. A free download uses one connection and cannot resume.
var Site = &xfs.Site{
	ID:        "hotlink",
	Name:      "Hotlink.cc",
	Host:      "hotlink.cc",
	FreeConns: 1,
	FreeOnce:  true,
	// The second form is read as the script's own, and goes in under the
	// site's op.
	Rewrite: func(page string) string { return ownOp.ReplaceAllString(page, `${1}download2"`) },
	Adjust: func(f *xfs.Form, _ string) {
		if f.Fields.Get("op") == "download2" && f.Fields.Has("hash") {
			f.Fields.Set("op", "download_orig")
		}
	},
	Challenge: challenge,
	Patterns: xfs.Patterns{
		Name: []*regexp.Regexp{
			regexp.MustCompile(`class="glyphicon glyphicon-(?:download|play-circle)"[^>]*></i>\s*([^<>"]+?)\s*<`),
		},
		Size: []*regexp.Regexp{
			regexp.MustCompile(`Filesize <b>([\d.,]+)\s*([KMGT]?B)</b>`),
			regexp.MustCompile(`class="mf-q-m">[^<]*<b>([\d.,]+)\s*([KMGT]?B)</b>`),
		},
		PremiumOnly: regexp.MustCompile(`This video(?: file)? is available for viewing and downloading(?:<br>|\s)*only for [pP]remium users`),
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`class="seconds[^"]*"><b>(\d+)</b>`),
		},
		Link: slices.Concat(xfs.Classic.Link, []*regexp.Regexp{
			regexp.MustCompile(`href="(https?://r\d+\.hotlink\.cc/[a-z0-9]{40,}/[^"]+)"`),
		}),
	},
}

var (
	ownOp       = regexp.MustCompile(`(name="op" value=")download_orig"`)
	reloadPause = regexp.MustCompile(`, 1 \* (\d{4})\);`)
)

// challenge passes the script check: the page reloads itself once the
// session carries a hash worked out from the seed the site set, and the
// user agent.
func challenge(page string, cookies map[string]string) (map[string]string, time.Duration, bool) {
	if !strings.Contains(page, "window.location.reload") {
		return nil, 0, false
	}
	seed, _, _ := strings.Cut(cookies["__js_p_"], ",")
	n, err := strconv.ParseInt(seed, 10, 32)
	if err != nil {
		return nil, 0, false
	}
	wait := time.Second
	if m := reloadPause.FindStringSubmatch(page); m != nil {
		ms, _ := strconv.Atoi(m[1])
		wait = time.Duration(ms) * time.Millisecond
	}
	return map[string]string{
		"__jhash_": strconv.Itoa(int(jhash(int32(n)))),
		"__jua_":   url.QueryEscape(httpx.UserAgent()),
	}, wait, true
}

// jhash is the script's hash of seed, in the 32-bit arithmetic it is written
// for.
func jhash(seed int32) int32 {
	h, k := int32(123456789), int32(0)
	for i := int32(0); i < 1677696; i++ {
		h = ((h + seed) ^ (h + h%3 + h%17 + seed) ^ i) % 16776960
		if h%117 == 0 {
			k = (k + 1) % 1111
		}
	}
	return k
}
