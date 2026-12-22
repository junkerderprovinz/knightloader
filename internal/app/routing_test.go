package app

import (
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torbox"
	"github.com/junkerderprovinz/knightloader/internal/resolver/ytdlp"
)

// Files go to the engine, supported hosters to TorBox, everything else to
// yt-dlp, and a hoster link nobody takes is left unmatched.
func TestRouting(t *testing.T) {
	hosts := map[string]bool{"rapidgator.net": true}

	full := resolver.NewRegistry()
	full.Register(resolver.Direct{})
	full.Register(ytdlp.Resolver{ExcludeHosts: hosts})
	full.Register(torbox.Resolver{Hosts: hosts})

	cases := []struct{ url, want string }{
		{"https://example.com/movie.mp4", "direct"},
		{"https://example.com/archive.zip", "direct"},
		{"https://rapidgator.net/file/abc123", "torbox"},
		{"https://www5.rapidgator.net/file/abc123", "torbox"}, // subdomain walks to parent
		{"https://youtube.com/watch?v=x", "ytdlp"},
		{"https://soundcloud.com/a/b", "ytdlp"},
	}
	for _, c := range cases {
		got := full.For(c.url)
		if got == nil {
			t.Errorf("%s: no resolver matched", c.url)
			continue
		}
		if got.Info().ID != c.want {
			t.Errorf("%s -> %s, want %s", c.url, got.Info().ID, c.want)
		}
	}

	// Without a TorBox key yt-dlp still excludes the hoster host, so nothing
	// takes the link.
	noKey := resolver.NewRegistry()
	noKey.Register(resolver.Direct{})
	noKey.Register(ytdlp.Resolver{ExcludeHosts: hosts})
	if got := noKey.For("https://rapidgator.net/file/abc"); got != nil {
		t.Errorf("hoster link without TorBox -> %s, want no resolver", got.Info().ID)
	}
}
