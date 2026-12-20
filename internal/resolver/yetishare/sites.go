package yetishare

import (
	"net/url"
	"regexp"
	"slices"
)

// Sites are the hosters KnightLoader downloads from with this package. The
// premium connections follow what JDownloader's plugin allows each one.
var Sites = []*Site{
	{ID: "megaup", Name: "MegaUp", Host: "megaup.net", Link: megaUpLink},
	{ID: "asdocs", Name: "ASDocs", Host: "asdocs.net"},
	{ID: "loadedfiles", Name: "LoadedFiles", Host: "loadedfiles.net"},
	{ID: "megadb", Name: "MegaDB", Host: "megadb.net", OwnReferer: true},
	{ID: "shareplace", Name: "SharePlace", Host: "shareplace.org", PremiumConns: 10},
}

var (
	megaUpCall  = regexp.MustCompile(`Create URL\s*DeObfuscate_String_and_Create_Form_With_Mhoa_URL\(\s*'([^']*)'\s*,\s*'([^']*)'`)
	megaUpLinks = []*regexp.Regexp{
		regexp.MustCompile(`"btn btn-default" href="(https?://[^"]+)`),
		regexp.MustCompile(`btn btn--?primary. href=.(https?://[^"']+)`),
	}
)

// megaUpLink rebuilds the link MegaUp's page puts together in its script
// from pieces of two strings, each read backwards.
func megaUpLink(page string) string {
	if m := megaUpCall.FindStringSubmatch(page); m != nil {
		d1, d2 := m[1], m[2]
		// The script slices at fractions, which JavaScript rounds down.
		q := float64(len(d1)) / 4
		id := reverse(d1[:int(q)]) + reverse(d1[int(q*2):int(q*3)])
		if len(d2) > 3 {
			id += reverse(d2[3 : (len(d2)+3)/2])
		}
		return "https://download.megaup.net/?idurl=" + url.QueryEscape(id)
	}
	if m := first(megaUpLinks, page); m != nil {
		return m[1]
	}
	return ""
}

func reverse(s string) string {
	b := []byte(s)
	slices.Reverse(b)
	return string(b)
}
