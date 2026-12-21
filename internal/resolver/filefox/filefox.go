// Package filefox is FileFox on the XFileSharing client. Its file page holds
// the second form straight away, with an hCaptcha drawn in reCAPTCHA's class
// whose answer the page's script posts to /ddl before the countdown of a few
// minutes starts. Most files are kept for premium accounts and wait for a
// premium login or a debrid service.
//
// The page patterns follow JDownloader's FilefoxCc plugin (GPLv3). There is no
// own login.
package filefox

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is FileFox. A free download uses one connection.
var Site = &xfs.Site{
	ID:          "filefox",
	Name:        "FileFox",
	Host:        "filefox.cc",
	FreeConns:   1,
	CaptchaPost: "/ddl",
	Patterns: xfs.Patterns{
		Name: []*regexp.Regexp{regexp.MustCompile(`<p>([^<>"]+)</p>\s*<p class="file-size"`)},
		Size: []*regexp.Regexp{regexp.MustCompile(`(?i)class="file-size">\s*([\d.,]+)\s*([KMGT]?B)\s*<`)},
		Gone: regexp.MustCompile(`>\s*File could not be found due to expiration or removal`),
		Countdown: []*regexp.Regexp{
			regexp.MustCompile(`class="time-remain"[^>]*>\s*(\d+)\s*<`),
		},
		Link: slices.Concat(xfs.Classic.Link, []*regexp.Regexp{
			regexp.MustCompile(`class="btn btn-default"\s*href="(https?://[^"]+)"`),
		}),
	},
}
