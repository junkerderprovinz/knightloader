package extract

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// longestName is how many bytes a file name can have.
const longestName = 255

// volumeMarks are the endings that number one part of a set, each with the
// plain ending a name keeps once its number is lost.
var volumeMarks = []struct {
	re    *regexp.Regexp
	plain string
}{
	{rarPartN, ".rar"},
	{rarOldN, ".rar"},
	{sevenZipN, ".7z"},
	{zipSpannedN, ".zip"},
}

// KeepVolume gives name the part number that source, another name of the same
// file, still has, since link lists that cut long titles name every part of a
// set alike. A name that has a number, or is no archive of that family, comes
// back as it is.
func KeepVolume(name, source string) string {
	for _, own := range volumeMarks {
		if own.re.MatchString(name) {
			return name
		}
	}
	for _, m := range volumeMarks {
		loc := m.re.FindStringIndex(source)
		if loc == nil {
			continue
		}
		cut := len(name) - len(m.plain)
		if cut <= 0 || !strings.EqualFold(name[cut:], m.plain) {
			return name
		}
		mark := strings.ToLower(source[loc[0]:])
		// The cut can leave the dot that stood before the number.
		stem := strings.TrimRight(name[:cut], ". ")
		room := longestName - len(mark)
		if room <= 0 {
			return name
		}
		if len(stem) > room {
			for room > 0 && !utf8.RuneStart(stem[room]) {
				room--
			}
			stem = stem[:room]
		}
		if stem == "" {
			return name
		}
		return stem + mark
	}
	return name
}
