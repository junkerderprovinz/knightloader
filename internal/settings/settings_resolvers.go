package settings

import (
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

// Per-resolver configuration. yt-dlp is the only resolver with anything to
// configure here: Direct and HTTPFallback take no options, the debrid and
// TorBox backends are credential and API clients that internal/accounts owns.
// A resolver that grows a per-instance knob gets a field here the way Ytdlp did, rather than a
// second settings page for one field.

func sanitizeResolvers(n Settings) Settings {
	n.Ytdlp = n.Ytdlp.Sanitize()
	// The default for every video stops at 360p; a smaller picture is a pick
	// for one download.
	if r, ok := ytdlp.ResCap(n.Ytdlp.Quality); ok && r < 360 {
		n.Ytdlp.Quality = ytdlp.Quality360p
	}
	presets := make(map[string]ytdlp.HosterPreset, len(n.YtdlpPresets))
	for host, p := range n.YtdlpPresets {
		host = strings.TrimSpace(strings.ToLower(host))
		if host == "" {
			continue
		}
		presets[host] = p.Sanitize()
	}
	n.YtdlpPresets = presets
	n.ResolverOrder = withoutRetired(cleanIDList(n.ResolverOrder))
	return n
}

// retiredResolver is the id of a backend earlier versions shipped and this one
// does not. Left in an order or a host rule it would rank a service that never
// answers.
const retiredResolver = "jd"

func withoutRetired(ids []string) []string {
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == retiredResolver })
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// cleanIDList keeps a list of ids such as ResolverOrder or ModulesOff
// well-formed: trimmed, lower-cased, no blank, no repeat, and nil rather than
// an empty slice so an empty list reads the same on disk however it got there.
//
// A repeat is what breaks the order rather than merely looking untidy:
// dispatch walks it as "try these in turn", and a duplicate id hands the same
// resolver two ranks, so which one a stable sort used would depend on where the
// duplicate sat. Unknown ids are left alone, see ResolverOrder in settings.go
// for why this package does not decide which resolver ids exist.
func cleanIDList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, id := range in {
		id = strings.TrimSpace(strings.ToLower(id))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
