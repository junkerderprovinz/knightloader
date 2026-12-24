// Package uploady is Uploady on the XFileSharing client. Its free form
// counts down two minutes on the file page, and the site only lets it in
// with the token a request of the page's own script fetches when the
// countdown starts. A download answers a single request, as JDownloader's
// plugin fetches it without resume.
//
// The patterns follow the UploadyIo plugin of JDownloader (GPLv3).
package uploady

import (
	"regexp"
	"slices"

	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
)

// Site is Uploady.
var Site = &xfs.Site{
	ID:             "uploady",
	Name:           "Uploady",
	Host:           "uploady.io",
	OwnLogin:       true,
	FreeConns:      1,
	FreeOnce:       true,
	PremiumConns:   1,
	StartCountdown: "?start_countdown=1",
	Patterns: xfs.Patterns{
		Size: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="fsize"[^>]*>\s*([\d.,]+)\s*([KMGT]?B)\s*<`),
		}, xfs.Classic.Size),
		WaitText:   regexp.MustCompile(`(?i)(?:Delay between downloads must not be less than|you must wait) ((?:(?:and )?\d+ [a-z]+(?: ?, ?| |$))+)`),
		DailyLimit: regexp.MustCompile(`(?i)reached your daily bandwidth limit`),
		// The page with the link keeps an emptied second form.
		Handout: []*regexp.Regexp{
			regexp.MustCompile(`<a\b[^<>]*\bhref="(https?://[^"]+)"[^<>]*\bid="downloadbtn"`),
		},
		// Every second form carries the words in a script that rewrites the
		// alert, so only the alert itself counts.
		WrongCaptcha: regexp.MustCompile(`(?i)>\s*Wrong captcha`),
		Countdown: slices.Concat([]*regexp.Regexp{
			regexp.MustCompile(`id="free-timer"[^>]*>\s*(\d+)\s*<`),
		}, xfs.Classic.Countdown),
	},
}
