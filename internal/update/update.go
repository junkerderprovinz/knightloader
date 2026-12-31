// Package update keeps the desktop app current from KnightLoader's GitHub
// releases. It finds a newer published release, downloads this platform's zip,
// checks it against the release's signed checksums.txt and puts the program
// inside it where the next start picks it up, leaving the running program alone.
//
// Check, the package function, only reports whether a newer release exists. It
// serves both deployments' General tab, since a container is updated the way it
// was deployed and only learns that there is something to update to.
package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// Repo is where KnightLoader's releases are published.
const Repo = "junkerderprovinz/knightloader"

// ChecksumsFile is the release file listing the SHA-256 of every other file,
// in the format sha256sum writes.
const ChecksumsFile = "checksums.txt"

// Assets names the zip of each platform desktop.yml builds, as release.yml
// publishes it without the version in its name. Both Macs take the universal
// bundle.
var Assets = map[string]string{
	"windows/amd64": "knightloader-windows-amd64.zip",
	"windows/arm64": "knightloader-windows-arm64.zip",
	"darwin/amd64":  "knightloader-macos-universal.zip",
	"darwin/arm64":  "knightloader-macos-universal.zip",
	"linux/amd64":   "knightloader-linux-amd64.zip",
	"linux/arm64":   "knightloader-linux-arm64.zip",
}

// AppImages names the AppImage of each Linux architecture, as release.yml
// publishes it without the version in its name.
var AppImages = map[string]string{
	"linux/amd64": "knightloader-linux-amd64.AppImage",
	"linux/arm64": "knightloader-linux-arm64.AppImage",
}

// Updater holds what an update needs to know about the program. API, Client
// and Path fall back to GitHub, http.DefaultClient and the running program.
type Updater struct {
	// Repo is "owner/name" on GitHub.
	Repo string
	// Version is the running version, such as "v1.3.0".
	Version string
	// Assets maps "GOOS/GOARCH" to the name of that platform's release zip.
	// A platform without an entry is never updated.
	Assets map[string]string
	// Keys are the public keys one of which must have signed a release, see
	// ReleaseKeys. Without any, Fetch refuses every release.
	Keys []string
	// UninstallKey names the entry under
	// HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall whose
	// DisplayVersion follows an update of the installed copy.
	UninstallKey string

	API    string
	Client *http.Client
	// Path is the file, or on macOS the .app bundle, that an update replaces.
	Path string
	// Dir is where Fetch downloads to. Empty means beside Path, where Swap
	// can move the program with a rename.
	Dir string
	// Progress, when set, hears how many bytes of the release file have
	// arrived, and of how many; total is -1 while unknown.
	Progress func(done, total int64)
	// Logf receives what Cleanup and Swap could not do but did not fail on.
	Logf func(format string, args ...any)

	// staged is the version Swap put in place during this run, so a later
	// Check does not fetch it again.
	staged string
}

// ForAppImage points u at the AppImage at path, the file the AppImage runtime
// names in APPIMAGE. The program runs from a read-only mount of that file, so
// an update downloads the release's AppImage and puts it in place of the file.
func (u *Updater) ForAppImage(path string) {
	u.Path = path
	u.Assets = AppImages
}

// Release is a newer release with a file for this platform.
type Release struct {
	Version string
	asset   string
	url     string
	sumsURL string
	sigURL  string
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Newer reports whether a and b are both release versions and a is the newer.
func Newer(a, b string) bool {
	va, ok := parseVersion(a)
	if !ok {
		return false
	}
	vb, ok := parseVersion(b)
	return ok && compare(va, vb) > 0
}

// Check asks GitHub for the newest published release. It returns nil when that
// release is no newer than the running version or than one already staged.
func (u *Updater) Check(ctx context.Context) (*Release, error) {
	current, ok := parseVersion(u.Version)
	if !ok {
		return nil, fmt.Errorf("running version %q is not a release version", u.Version)
	}
	if staged, ok := parseVersion(u.staged); ok {
		current = staged
	}
	name := u.Assets[runtime.GOOS+"/"+runtime.GOARCH]
	if name == "" {
		return nil, fmt.Errorf("no release file for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	gr, err := u.latest(ctx)
	if err != nil {
		return nil, err
	}
	latest, ok := releaseVersion(gr)
	if !ok || compare(latest, current) <= 0 {
		return nil, nil
	}

	rel := &Release{Version: strings.TrimPrefix(gr.TagName, "v"), asset: name}
	for _, a := range gr.Assets {
		switch a.Name {
		case name:
			rel.url = a.URL
		case ChecksumsFile:
			rel.sumsURL = a.URL
		case SignatureFile:
			rel.sigURL = a.URL
		}
	}
	if rel.url == "" {
		return nil, fmt.Errorf("release %s has no %s", gr.TagName, name)
	}
	return rel, nil
}

// Fetch downloads the release's file into Dir, or into the folder the program
// sits in, once a known key vouches for the release's checksums.txt, and
// verifies the file against that list. The download keeps the file's
// extension, so an installer can be started as it is. A folder the user cannot
// write to, as under Program Files or on a read-only mount, fails here before
// anything is downloaded.
func (u *Updater) Fetch(ctx context.Context, rel *Release) (string, error) {
	target, err := u.target()
	if err != nil {
		return "", err
	}
	dir := u.Dir
	if dir == "" {
		dir = filepath.Dir(target)
	}
	f, err := os.CreateTemp(dir, downloadPrefix(target)+"*"+filepath.Ext(rel.asset))
	if err != nil {
		return "", fmt.Errorf("cannot write to %s: %w", dir, err)
	}
	keep := false
	defer func() {
		f.Close()
		if !keep {
			os.Remove(f.Name())
		}
	}()

	if rel.sumsURL == "" {
		return "", fmt.Errorf("release %s has no %s", rel.Version, ChecksumsFile)
	}
	sums, err := u.get(ctx, rel.sumsURL, 1<<20)
	if err != nil {
		return "", err
	}
	var sig []byte
	if rel.sigURL != "" {
		if sig, err = u.get(ctx, rel.sigURL, 1<<20); err != nil {
			return "", err
		}
	}
	if err := VerifySignature(u.Keys, u.Repo, rel.Version, sums, sig); err != nil {
		return "", err
	}
	want, ok := lookupSum(sums, rel.asset)
	if !ok {
		return "", fmt.Errorf("%s of release %s lists no checksum for %s", ChecksumsFile, rel.Version, rel.asset)
	}

	resp, err := u.open(ctx, rel.url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	h := sha256.New()
	w := httpx.ProgressWriter(io.MultiWriter(f, h), resp.ContentLength, u.Progress)
	if _, err := io.Copy(w, resp.Body); err != nil {
		return "", fmt.Errorf("downloading %s: %w", rel.asset, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("%s has checksum %s, but %s says %s", rel.asset, got, ChecksumsFile, want)
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	keep = true
	return f.Name(), nil
}

// Progress is how far an update the user asked for has come, for the Updates
// card to show while it runs.
type Progress struct {
	// State is one of the Progress constants, "" before anything was asked.
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Done    int64  `json:"done,omitempty"`
	// Total is -1 while the size is unknown.
	Total int64  `json:"total,omitempty"`
	Error string `json:"error,omitempty"`
	// Code names a failure the Version card words in the reader's language.
	// Error keeps the English text for the log.
	Code string `json:"code,omitempty"`
}

// Error is a failure the Version card knows by its Code, so it can say what
// went wrong in the reader's language.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// Code returns the code of the first Error in err's chain, or "" for a
// failure the card can only call a failure.
func Code(err error) string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return ""
}

// The states of Progress. An update goes from downloading to ready, with the
// new version waiting for the next start, or to failed.
const (
	Downloading = "downloading"
	Ready       = "ready"
	Failed      = "failed"
)

// Info is what the General tab shows. Checked is false when GitHub could not
// be asked, which is not the same as Available being false.
type Info struct {
	Checked   bool   `json:"checked"`
	Available bool   `json:"available"`
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	URL       string `json:"url,omitempty"`
	// Ready is the version the desktop app has put in place for its next
	// start. The route fills it in; Check knows nothing of it.
	Ready string `json:"ready,omitempty"`
}

// Check reports whether KnightLoader has a published release newer than
// current.
func Check(ctx context.Context, current string) Info {
	u := &Updater{Repo: Repo, Version: current, Client: &http.Client{Timeout: 10 * time.Second}}
	return u.Info(ctx)
}

// Info compares the running version with the newest published release. A dev
// build has nothing to compare and is reported as checked and current without
// asking GitHub.
func (u *Updater) Info(ctx context.Context) Info {
	info := Info{Current: u.Version}
	have, ok := parseVersion(u.Version)
	if !ok {
		info.Checked = true
		return info
	}
	gr, err := u.latest(ctx)
	if err != nil {
		return info
	}
	info.Checked = true
	if latest, ok := releaseVersion(gr); ok && compare(latest, have) > 0 {
		info.Available = true
		info.Latest = gr.TagName
		info.URL = gr.HTMLURL
	}
	return info
}

func (u *Updater) latest(ctx context.Context) (githubRelease, error) {
	var gr githubRelease
	body, err := u.get(ctx, u.api()+"/repos/"+u.Repo+"/releases/latest", 1<<20)
	if err != nil {
		return gr, err
	}
	if err := json.Unmarshal(body, &gr); err != nil {
		return gr, fmt.Errorf("reading the latest release: %w", err)
	}
	return gr, nil
}

// releaseVersion is the version of gr, unless gr is flagged as a pre-release
// or tagged like one (1.4.0-rc1), which an update never goes to.
func releaseVersion(gr githubRelease) (version, bool) {
	if gr.Prerelease {
		return version{}, false
	}
	return parseVersion(gr.TagName)
}

func (u *Updater) api() string {
	if u.API != "" {
		return strings.TrimSuffix(u.API, "/")
	}
	return "https://api.github.com"
}

func (u *Updater) open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", path.Base(u.Repo)+"/"+u.Version)
	req.Header.Set("Accept", "application/vnd.github+json, application/octet-stream")
	client := u.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := u.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func (u *Updater) logf(format string, args ...any) {
	if u.Logf != nil {
		u.Logf(format, args...)
	}
}

// lookupSum finds name in the output of sha256sum, where a "*" before the name
// marks binary mode.
func lookupSum(sums []byte, name string) (string, bool) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

type version [3]int

// parseVersion reads "1.2.3" or "v1.2.3". Anything else, "dev" and a
// pre-release suffix included, is not a version an update may go to or start
// from.
func parseVersion(s string) (version, bool) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return version{}, false
	}
	var v version
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return version{}, false
		}
		v[i] = n
	}
	return v, true
}

func compare(a, b version) int {
	return slices.Compare(a[:], b[:])
}
