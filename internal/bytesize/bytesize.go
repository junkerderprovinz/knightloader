// Package bytesize writes a byte count for a person the way GlimStone's
// formatFileSize writes it on an English page, in steps of 1024, so a size in a
// log line or a notification reads as it does in the web UI.
package bytesize

import (
	"math"
	"strconv"
	"strings"
)

// Steps of 1024, for limits and conversions that must agree with Text.
const (
	KB int64 = 1 << 10
	MB int64 = 1 << 20
	GB int64 = 1 << 30
)

var units = [...]string{"byte", "KB", "MB", "GB", "TB"}

// Text is n in the largest unit that keeps it at one or more: a decimal below
// a hundred, none from there on or for whole bytes.
func Text(n int64) string {
	v := float64(max(n, 0))
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	// Halves round up, as Intl.NumberFormat rounds them; FormatFloat alone
	// would round 94.25 to the even 94.2.
	if i == 0 || v >= 100 {
		v = math.Round(v)
	} else {
		v = math.Round(v*10) / 10
	}
	return grouped(strconv.FormatFloat(v, 'f', -1, 64)) + " " + units[i]
}

// grouped puts a comma between thousands of a whole number, as English writes
// 1,023.
func grouped(s string) string {
	if strings.Contains(s, ".") || len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}
