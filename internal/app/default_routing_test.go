package app

// Routing as a fresh container starts: yt-dlp and no account anywhere. TorBox's public host list is fetched then too, for
// yt-dlp's sake, and it names GitHub, archive.org, Google's and Discord's file
// servers and Imgur among its file hosters.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/accounts"
	"github.com/junkerderprovinz/knightloader/internal/core"
)

// torboxFileHosters is a slice of TorBox's live type:"hoster" entries.
var torboxFileHosters = []string{
	"github.com", "googleusercontent.com", "drive.usercontent.google.com",
	"cdn.discordapp.com", "imgur.com", "archive.org", "rapidgator.net",
}

// plainFiles are files on those hosts that a plain GET fetches as they are.
var plainFiles = []string{
	"https://github.com/cli/cli/releases/download/v2.60.0/gh_2.60.0_linux_amd64.tar.gz",
	"https://archive.org/download/x/x.mp4",
	"https://lh3.googleusercontent.com/abc/photo.jpg",
	"https://cdn.discordapp.com/attachments/1/2/file.zip",
	"https://i.imgur.com/abc123.png",
}

// defaultSetupApp starts an App with yt-dlp when withYtdlp is set, no account,
// and TorBox's lists as the last good copy in host_cache.json, since a test
// never reaches TorBox.
func defaultSetupApp(t *testing.T, withYtdlp bool) *App {
	t.Helper()
	for _, svc := range accounts.Catalogue {
		if svc.Env != "" {
			t.Setenv(svc.Env, "")
		}
	}
	if withYtdlp {
		t.Setenv("KL_YTDLP", ytdlpStub(t))
	}

	dir := t.TempDir()
	stream := []string{"youtube.com", "vimeo.com"}
	cache := map[string]hostCacheEntry{
		"torbox":             {Hosts: append(append([]string(nil), torboxFileHosters...), stream...), FetchedAt: time.Now()},
		"torbox-hoster-only": {Hosts: torboxFileHosters, FetchedAt: time.Now()},
	}
	b, err := json.Marshal(cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "host_cache.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	ids := registeredIDs(a)
	if ids["ytdlp"] != withYtdlp {
		t.Fatalf("setup: yt-dlp wired = %v, want %v", ids["ytdlp"], withYtdlp)
	}
	return a
}

// ytdlpStub is a yt-dlp that answers --version, so rewireBackends wires the
// backend without the real binary.
func ytdlpStub(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ytdlp-stub")
	script := "#!/bin/sh\necho 2026.01.01\n"
	if runtime.GOOS == "windows" {
		bin += ".bat"
		script = "@echo 2026.01.01\r\n"
	}
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if exec.Command(bin, "--version").Run() != nil {
		t.Skip("the yt-dlp stub is not executable here")
	}
	return bin
}

func TestPlainFilesGoToTheDirectDownloadWithoutAnAccount(t *testing.T) {
	for _, withYtdlp := range []bool{false, true} {
		name := "without yt-dlp"
		if withYtdlp {
			name = "with yt-dlp"
		}
		t.Run(name, func(t *testing.T) {
			a := defaultSetupApp(t, withYtdlp)
			for _, u := range plainFiles {
				if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: u})); got != "direct" {
					t.Errorf("%s goes to %q, want direct", u, got)
				}
				if host := hostOf(u); a.claims.pageOnly(host) {
					t.Errorf("the direct download and the HTTP fallback leave %s alone", host)
				}
			}
			// The file hosters on the same list stay out of reach of a plain GET.
			if got := resolverIDOf(a.resolverForTaskLocked(&core.Task{URL: "https://rapidgator.net/file/0a1b2c/movie.mkv"})); got == "direct" || got == "http" {
				t.Errorf("a rapidgator.net link goes to %q, a plain GET", got)
			}
		})
	}
}

func TestAHostAWiredAccountListsIsLeftToThatAccount(t *testing.T) {
	a := defaultSetupApp(t, false)
	release := &core.Task{URL: plainFiles[0]}

	seedAccount(t, a, "torbox", "", "torbox-key")
	a.rewireBackends()
	if got := resolverIDOf(a.resolverForTaskLocked(release)); got != "torbox" {
		t.Errorf("with a TorBox account a GitHub release goes to %q, want torbox", got)
	}
	if !a.claims.pageOnly("github.com") {
		t.Error("with a TorBox account the direct download may still take github.com")
	}
	if _, err := a.SaveResolverOrder([]string{"direct", "torbox"}); err != nil {
		t.Fatal(err)
	}
	if got := resolverIDOf(a.resolverForTaskLocked(release)); got != "torbox" {
		t.Errorf("with the direct download above TorBox a GitHub release goes to %q, want torbox", got)
	}

	seedAccount(t, a, "torbox", "", "")
	slotTestHosts(t, "github.com")
	seedAccount(t, a, "alldebrid", "", "alldebrid-key")
	a.rewireBackends()
	if got := resolverIDOf(a.resolverForTaskLocked(release)); got != "alldebrid" {
		t.Errorf("with a debrid account that lists github.com a GitHub release goes to %q, want alldebrid", got)
	}
	if !a.claims.pageOnly("github.com") {
		t.Error("with a debrid account that lists github.com the direct download may still take it")
	}
}
