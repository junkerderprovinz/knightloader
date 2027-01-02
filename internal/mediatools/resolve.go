package mediatools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/extract"
	"github.com/junkerderprovinz/knightloader/internal/nowindow"
)

// Source names where the yt-dlp that is about to run came from. A string and
// not a bool pair, because the settings page says the word out loud: "the copy
// KnightLoader fetched", "KL_YTDLP", "found on PATH", "nowhere". Somebody
// looking at a card that says "2026.08.11" needs to know which one that is.
type Source string

const (
	// SourceManaged is the copy Install put beside the data directory.
	SourceManaged Source = "managed"
	// SourceEnv is KL_YTDLP or KL_DENO, which the container image pins to
	// /usr/bin/yt-dlp and /usr/local/bin/deno on every install (Dockerfile).
	SourceEnv Source = "env"
	// SourceBundled is a yt-dlp that sits beside the program.
	SourceBundled Source = "bundled"
	// SourcePath is a plain "yt-dlp" found on PATH.
	SourcePath Source = "path"
	// SourceNone is none of the four. The path returned alongside it is
	// still "yt-dlp", which is what the backend is handed when nothing was
	// found: its own Available turns that into "the media resolver is not
	// registered", and this package leaves that decision to it.
	SourceNone Source = "none"
)

// Tool is one external program as it stands on this machine right now.
//
// Detail is a fact about this machine in English, not a translated sentence,
// the convention every Feature.Reason in routes_features.go follows: it names
// a path, an errno or a program's own output, none of which survive being
// turned into a phrase in 42 languages.
type Tool struct {
	Found   bool   `json:"found"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	// Source says which of the places a program is looked for it came from.
	Source Source `json:"source,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// systemOnly is set while the programs come from the system alone.
var systemOnly atomic.Bool

// UseSystem has yt-dlp, ffmpeg, Deno and UnRAR come from the system while on
// is set: from PATH, or from the variable that names one outright. Copies
// beside the program stay on disk unused. It counts for the whole process,
// like the environment those lookups read.
func UseSystem(on bool) {
	systemOnly.Store(on)
	extract.UseSystemUnrar(on)
}

// SystemOnly reports whether UseSystem is in force.
func SystemOnly() bool { return systemOnly.Load() }

// probeTimeout bounds every `--version` spawn in this package.
//
// A binary that is half-written, quarantined mid-scan or sitting on a network
// mount that has gone away does not fail to start, it hangs.
// internal/resolver/ytdlp Backend.Available is called from rewireBackends,
// which runs on every account save and every sweep tick, so one hanging yt-dlp
// wedges both.
const probeTimeout = 10 * time.Second

// ResolveYtdlp answers which yt-dlp will actually be started, in the order the
// answer is decided.
//
// The managed copy outranks KL_YTDLP. The container image pins
// KL_YTDLP=/usr/bin/yt-dlp on every install, so the other precedence would
// make "fetch a newer yt-dlp" a no-op on exactly the deployment where the
// distribution package lagging behind is the problem: a 200, a new file on
// disk, a version in the record, and nothing changed about what runs. No
// managed copy exists until the button or the daily update fetches one that
// is newer than what runs, and from then on it is what runs. It
// outranks a copy beside the program for the same reason: that one sits in a
// folder such as Program Files that the program cannot write to, so a newer
// yt-dlp can only ever arrive as a managed copy.
//
// A recorded copy that does not run loses. The managed copy only wins when the
// record exists, the file exists and it answers --version with exit 0.
// Anything else falls through to the others and says so in detail.
// Windows Defender has a long history of quarantining PyInstaller-built
// yt-dlp.exe after it is installed, and an operator who deletes /data/tools by
// hand has to end up with a working yt-dlp rather than a dead path in the
// resolver table.
//
// detail is empty when the first choice won and carries the reason it did not
// otherwise. It is never a reason to refuse: this function always returns
// something to run, even if that something is the bare word "yt-dlp".
func ResolveYtdlp(dataDir string) (path string, source Source, detail string) {
	return ResolveYtdlpTrusting(dataDir, Binary{})
}

// ResolveYtdlpTrusting is ResolveYtdlp for a start, which takes the managed
// copy without running it while it is still the file trusted names.
func ResolveYtdlpTrusting(dataDir string, trusted Binary) (path string, source Source, detail string) {
	if dataDir != "" && !SystemOnly() {
		managed := BinaryPath(dataDir)
		rec, err := LoadRecord(dataDir)
		switch {
		case err != nil:
			detail = fmt.Sprintf("the record of the fetched copy (%s) could not be read: %v", recordPath(dataDir), err)
		case rec == nil:
			// Nothing was ever fetched. Not a detail: it is the ordinary case
			// on every install whose yt-dlp was never behind.
		default:
			if _, statErr := os.Stat(managed); statErr != nil {
				detail = fmt.Sprintf("a fetched copy is recorded at %s and the file is not there", managed)
			} else if id, ok := Identify(managed); ok && id == trusted {
				return managed, SourceManaged, ""
			} else if runErr := runsAtAll(managed); runErr != nil {
				detail = fmt.Sprintf("the fetched copy at %s does not start: %v", managed, runErr)
			} else {
				return managed, SourceManaged, ""
			}
		}
	}

	path, source = resolveSystemYtdlp()
	return path, source, detail
}

// FetchedCopyFails reports whether a fetched yt-dlp is recorded and on disk
// and still does not start, as the python zipapp does where there is no
// python3. A copy somebody removed is not counted.
func FetchedCopyFails(dataDir string) bool {
	if dataDir == "" {
		return false
	}
	if rec, err := LoadRecord(dataDir); err != nil || rec == nil {
		return false
	}
	managed := BinaryPath(dataDir)
	if _, err := os.Stat(managed); err != nil {
		return false
	}
	return runsAtAll(managed) != nil
}

// resolveSystemYtdlp answers ResolveYtdlp's question with the managed copy
// taken out of the running. It is what Status.Shadowed reports and what runs
// when the fetched copy is gone or does not start.
//
// KL_YTDLP is someone's explicit choice and outranks a copy beside the
// program, which in turn outranks PATH, so an old yt-dlp a package manager
// left on PATH does not replace the one put next to the program.
func resolveSystemYtdlp() (string, Source) {
	if env := os.Getenv("KL_YTDLP"); env != "" {
		return env, SourceEnv
	}
	if bundled := bundledPath(); bundled != "" && !SystemOnly() {
		if fi, err := os.Stat(bundled); err == nil && fi.Mode().IsRegular() {
			return bundled, SourceBundled
		}
	}
	if found, err := exec.LookPath("yt-dlp"); err == nil {
		return found, SourcePath
	}
	// Hand the backend the bare name and let its own Available decide.
	return "yt-dlp", SourceNone
}

// programDir is the folder the running program sits in, and a variable so the
// tests can point it at a folder of their own.
var programDir = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe)
}

// bundledPath is a yt-dlp beside the program, which in the macOS bundle is
// Contents/MacOS. Empty when the program's own path cannot be read.
func bundledPath() string {
	dir := programDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, binaryName())
}

// runsAtAll is the cheapest question worth asking about a binary: does the
// operating system start it and does it exit 0. The output is thrown away,
// because a caller that wants the version string reads it separately and this
// runs on the path every rewireBackends takes.
func runsAtAll(bin string) error {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return nowindow.CommandContext(ctx, bin, "--version").Run()
}
