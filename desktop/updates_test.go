package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/buildinfo"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/knightloader/internal/update"
)

// signingKey stands in for the key the releases are signed with.
var signingKey = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))

// fakeGitHub serves a latest release with files and a signed checksums.txt
// that sums lists, the way release.yml publishes one.
func fakeGitHub(t *testing.T, tag string, files map[string][]byte, sums string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/"+update.Repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		type asset struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		assets := []asset{
			{update.ChecksumsFile, srv.URL + "/download/" + update.ChecksumsFile},
			{update.SignatureFile, srv.URL + "/download/" + update.SignatureFile},
		}
		for name := range files {
			assets = append(assets, asset{name, srv.URL + "/download/" + name})
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "html_url": srv.URL, "assets": assets})
	})
	mux.HandleFunc("GET /download/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		data, ok := files[name]
		switch name {
		case update.ChecksumsFile:
			data, ok = []byte(sums), true
		case update.SignatureFile:
			message := update.SignedMessage(update.Repo, strings.TrimPrefix(tag, "v"), []byte(sums))
			data, ok = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(signingKey, message))), true
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func sumsOf(files map[string][]byte) string {
	var b strings.Builder
	for name, data := range files {
		sum := sha256.Sum256(data)
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	return b.String()
}

// testUpdater runs v1.3.0 from a program file of its own and asks srv for
// releases. For the copy installed for all users, a stand-in for the
// scheduled task records the version it puts in place in *installed.
func testUpdater(t *testing.T, srv *httptest.Server) (*updater, *string) {
	t.Helper()
	platform := runtime.GOOS + "/" + runtime.GOARCH
	prevTask, prevElevated, prevInstalled, prevStart := updateThroughTask, updateElevated, installedVersion, startUpdateTask
	t.Cleanup(func() {
		updateThroughTask, updateElevated, installedVersion, startUpdateTask = prevTask, prevElevated, prevInstalled, prevStart
	})
	installed := "1.3.0"
	installedVersion = func() string { return installed }
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		installed = "1.4.0"
		return nil
	}
	updateElevated = func(context.Context, func(update.Progress)) error {
		t.Error("asked Windows for an administrator")
		return nil
	}
	startUpdateTask = func() error {
		t.Error("started the update task")
		return nil
	}

	prog := filepath.Join(t.TempDir(), "KnightLoader.exe")
	if err := os.WriteFile(prog, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}
	up := newUpdater(t.Logf, func(string) {})
	up.u.Version = "v1.3.0"
	up.u.API = srv.URL
	up.u.Client = srv.Client()
	up.u.Keys = []string{base64.StdEncoding.EncodeToString(signingKey.Public().(ed25519.PublicKey))}
	up.u.Path = prog
	up.u.Assets = map[string]string{platform: "knightloader-test.zip"}
	return up, &installed
}

func zippedProgram(content string) []byte {
	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	w, _ := zw.Create("KnightLoader.exe")
	w.Write([]byte(content))
	zw.Close()
	return zipped.Bytes()
}

// settled waits for an install to stop downloading and returns where it ended.
func settled(t *testing.T, up *updater) update.Progress {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		p := up.currentProgress()
		if p.State != update.Downloading {
			return p
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the install is still at %+v", up.currentProgress())
	return update.Progress{}
}

func TestInstallRefusesAReleaseSignedWithAForeignKey(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	up, _ := testUpdater(t, fakeGitHub(t, "v1.4.0", files, sumsOf(files)))
	up.u.Keys = newUpdater(t.Logf, nil).u.Keys

	if err := up.install(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Failed || got.Code != "unsigned" {
		t.Errorf("install ended at %+v, want it refused as unsigned", got)
	}
	if data, _ := os.ReadFile(up.u.Path); string(data) != "old program" {
		t.Errorf("program is %q after a refused update", data)
	}
}

func TestTheAppKnowsTheReleaseKeys(t *testing.T) {
	if got := newUpdater(t.Logf, nil).u.Keys; len(got) == 0 || !slices.Equal(got, update.ReleaseKeys) {
		t.Errorf("the updater takes the keys %q, want %q", got, update.ReleaseKeys)
	}
}

func TestInstallOfTheInstalledCopyEndsReadyForARestart(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, _ := testUpdater(t, srv)
	var announced []string
	up.announce = func(v string) { announced = append(announced, v) }

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	got := settled(t, up)
	if got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready for Restart", got)
	}
	if up.readyVersion() != "1.4.0" || len(announced) != 1 || announced[0] != "1.4.0" {
		t.Errorf("ready %q, announced %v, want 1.4.0 once", up.readyVersion(), announced)
	}
}

func TestInstallOfTheInstalledCopyShowsHowFarTheTaskHasCome(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	halfway, carryOn := make(chan struct{}), make(chan struct{})
	updateThroughTask = func(_ context.Context, progress func(update.Progress)) error {
		progress(update.Progress{State: update.Downloading, Version: "1.4.0", Done: 40, Total: 100})
		close(halfway)
		<-carryOn
		*installed = "1.4.0"
		return nil
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	<-halfway
	if p := up.currentProgress(); p.State != update.Downloading || p.Done != 40 || p.Total != 100 || p.Version != "1.4.0" {
		t.Errorf("progress halfway is %+v, want 40 of 100 bytes of 1.4.0", p)
	}
	close(carryOn)
	if got := settled(t, up); got.State != update.Ready {
		t.Fatalf("install ended at %+v", got)
	}
}

// A task that signed-in users may not start, as an older installer left it,
// takes an administrator instead.
func TestInstallOfTheInstalledCopyAsksForAnAdministratorWhenTheTaskIsClosed(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		return fmt.Errorf("%w: access denied", errTaskUnavailable)
	}
	updateElevated = func(context.Context, func(update.Progress)) error {
		*installed = "1.4.0"
		return nil
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready", got)
	}
}

func TestInstallOfTheInstalledCopySaysWhenWindowsRefused(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, _ := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		return errTaskUnavailable
	}
	updateElevated = func(context.Context, func(update.Progress)) error {
		return errRefused
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	got := settled(t, up)
	if got.State != update.Failed || got.Code != "refused" || !strings.Contains(got.Error, "permission") {
		t.Fatalf("install ended at %+v, want the refusal passed on", got)
	}
	if up.readyVersion() != "" {
		t.Errorf("%q waits for a restart after a refusal", up.readyVersion())
	}
}

func TestInstallOfTheInstalledCopySaysWhenNothingNewerWasPutInPlace(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, _ := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error { return nil }

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	got := settled(t, up)
	if got.State != update.Failed || got.Code != "nothingNewer" || got.Error != errNothingNewer.Error() {
		t.Fatalf("install ended at %+v, want %q", got, errNothingNewer)
	}
}

// The daily run of the task may have put the release in place before the
// window looked again, and Update now would then find nothing newer than
// itself.
func TestInstallOfTheInstalledCopyStartsNothingWhenTheTaskWasFirst(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	*installed = "1.4.0"
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		t.Error("started the task for a version already in place")
		return errNothingNewer
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready for Restart", got)
	}
}

// The daily run may already be under way when Update now starts the task,
// and the task then ignores the second start. When that run put the new
// version in place, Update now has nothing left to do.
func TestInstallOfTheInstalledCopyTakesWhatADailyRunPutInPlace(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		*installed = "1.4.0"
		return errTaskEnded
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready", got)
	}
}

func TestInstallOfTheInstalledCopySaysWhenTheTaskEndedWithoutAWord(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, _ := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error { return errTaskEnded }

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Failed || got.Code != "taskEnded" || got.Error != errTaskEnded.Error() {
		t.Fatalf("install ended at %+v, want %q", got, errTaskEnded)
	}
}

func TestInstallOfTheInstalledCopyEndsReadyWhenTheTaskWonTheRaceWithAnAdministrator(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error { return errTaskUnavailable }
	updateElevated = func(context.Context, func(update.Progress)) error {
		*installed = "1.4.0"
		return errNothingNewer
	}

	if err := up.install(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready for Restart", got)
	}
}

// updateNow runs in the scheduled task or as an administrator, a process that
// may write to the folder of the copy installed for all users. It leaves the window a record of how
// far it has come and how it ended.
func TestUpdateNowPutsTheReleaseInPlaceAndRecordsHowItEnded(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)
	record := filepath.Join(t.TempDir(), progressFile)
	var seen []update.Progress
	prevWrite := writeProgress
	t.Cleanup(func() { writeProgress = prevWrite })
	writeProgress = func(path string, p update.Progress) error {
		seen = append(seen, p)
		return prevWrite(path, p)
	}

	if err := up.updateNow(context.Background(), record); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(up.u.Path); string(data) != "new program" {
		t.Errorf("program is %q after the update", data)
	}
	if len(seen) < 2 || seen[0].State != update.Downloading {
		t.Fatalf("recorded %+v, want downloading first", seen)
	}
	got, err := readProgress(record)
	if err != nil || got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("the record says %+v (%v), want 1.4.0 ready", got, err)
	}
}

func TestUpdateNowRecordsWhyItPutNothingInPlace(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	sums := sumsOf(map[string][]byte{"knightloader-test.zip": []byte("something else")})
	srv := fakeGitHub(t, "v1.4.0", files, sums)
	up, _ := testUpdater(t, srv)
	record := filepath.Join(t.TempDir(), progressFile)

	if err := up.updateNow(context.Background(), record); err == nil {
		t.Fatal("updateNow put a file in place that failed its checksum")
	}
	if data, _ := os.ReadFile(up.u.Path); string(data) != "old program" {
		t.Errorf("program is %q after a failed update", data)
	}
	got, err := readProgress(record)
	if err != nil || got.State != update.Failed || !strings.Contains(got.Error, "checksum") {
		t.Fatalf("the record says %+v (%v), want a failure that names the checksum", got, err)
	}
}

func TestUpdateNowRecordsTheCodeOfWhyItPutNothingInPlace(t *testing.T) {
	srv := fakeGitHub(t, "v1.3.0", nil, "")
	up, _ := testUpdater(t, srv)
	record := filepath.Join(t.TempDir(), progressFile)

	if err := up.updateNow(context.Background(), record); !errors.Is(err, errNothingNewer) {
		t.Fatalf("updateNow = %v, want errNothingNewer", err)
	}
	got, err := readProgress(record)
	if err != nil || got.State != update.Failed || got.Code != "nothingNewer" {
		t.Fatalf("the record says %+v (%v), want nothingNewer", got, err)
	}
}

func TestInstallOfAPortableCopyPutsTheNewVersionInPlace(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)
	updateThroughTask = func(context.Context, func(update.Progress)) error {
		t.Error("a portable copy started the update task")
		return nil
	}

	if err := up.install(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	got := settled(t, up)
	if got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("install ended at %+v, want 1.4.0 ready for the next start", got)
	}
	if data, _ := os.ReadFile(up.u.Path); string(data) != "new program" {
		t.Errorf("program is %q after the update", data)
	}
}

func TestInstallWaitsForAnUpdateUnderWay(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, _ := testUpdater(t, srv)
	up.busy.Store(true)

	err := up.install(context.Background(), true)
	if !errors.Is(err, errUpdating) || update.Code(err) != "busy" {
		t.Fatalf("install during another update = %v, want errUpdating with its code", err)
	}
}

// The program inside an AppImage runs from a mount that is gone once it quits,
// so the update replaces the AppImage file with the release's AppImage.
func TestAnAppImageUpdatesItsOwnFile(t *testing.T) {
	const image = "/home/jane doe/Apps/KnightLoader.AppImage"
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", image)
	t.Setenv("APPDIR", filepath.Dir(exe))
	up := newUpdater(t.Logf, func(string) {})
	if up.u.Path != image {
		t.Errorf("the update replaces %q, want the AppImage", up.u.Path)
	}
	if got := up.u.Assets["linux/amd64"]; got != "knightloader-linux-amd64.AppImage" {
		t.Errorf("the update downloads %q on linux/amd64, want the AppImage", got)
	}
}

// A program started from a terminal inside another AppImage inherits that
// AppImage's variables and must leave its file alone.
func TestAProgramStartedFromAnotherAppImageUpdatesItself(t *testing.T) {
	t.Setenv("APPIMAGE", "/home/jane/Applications/Editor.AppImage")
	t.Setenv("APPDIR", t.TempDir())
	up := newUpdater(t.Logf, func(string) {})
	if up.u.Path != "" {
		t.Errorf("the update replaces %q, want this program", up.u.Path)
	}
	if got := up.u.Assets["linux/amd64"]; got != "knightloader-linux-amd64.zip" {
		t.Errorf("the update downloads %q on linux/amd64, want the zip", got)
	}
}

// A version the daily check put in place outranks an Update now that failed
// earlier, so the card offers Restart.
func TestAnUpdateInPlaceReplacesAnEarlierFailure(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)
	up.setProgress(update.Progress{State: update.Failed, Error: "dial tcp: no route to host"})

	up.once(context.Background())
	if got := up.currentProgress(); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("the card shows %+v, want 1.4.0 ready for Restart", got)
	}
}

func TestAVersionTheTaskPutInPlaceReplacesAnEarlierFailure(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	prevEvery, prevVersion := followEvery, buildinfo.Version
	t.Cleanup(func() { followEvery, buildinfo.Version = prevEvery, prevVersion })
	followEvery, buildinfo.Version = time.Millisecond, "v1.3.0"
	up.setProgress(update.Progress{State: update.Failed, Error: "permission to run it was refused"})
	*installed = "1.4.0"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	up.follow(ctx)
	if got := up.currentProgress(); got.State != update.Ready || got.Version != "1.4.0" {
		t.Fatalf("the card shows %+v, want 1.4.0 ready for Restart", got)
	}
}

// The window polls the record while the task writes it, and Windows
// refuses to rename over a file another process holds open.
func TestTheProgressRecordIsWrittenWhileTheWindowReadsIt(t *testing.T) {
	record := filepath.Join(t.TempDir(), progressFile)
	if err := writeProgress(record, update.Progress{State: update.Downloading}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(record)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		f.Close()
	}()

	if err := writeProgress(record, update.Progress{State: update.Ready, Version: "1.4.0"}); err != nil {
		t.Fatalf("writing the record while it is read: %v", err)
	}
	if got, err := readProgress(record); err != nil || got.State != update.Ready {
		t.Fatalf("the record says %+v (%v), want ready", got, err)
	}
}

func TestUpdateNowSucceedsWhenOnlyTheLastRecordCouldNotBeWritten(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)
	prevWrite := writeProgress
	t.Cleanup(func() { writeProgress = prevWrite })
	writeProgress = func(path string, p update.Progress) error {
		if p.State == update.Ready {
			return errors.New("access is denied")
		}
		return prevWrite(path, p)
	}

	if err := up.updateNow(context.Background(), filepath.Join(t.TempDir(), progressFile)); err != nil {
		t.Fatalf("updateNow = %v after the new version was put in place", err)
	}
	if data, _ := os.ReadFile(up.u.Path); string(data) != "new program" {
		t.Errorf("program is %q after the update", data)
	}
}

// Settings asks whether a release is out while the daily check may be putting
// one in place.
func TestTheVersionCardCanAskDuringAnUpdate(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)

	done := make(chan struct{})
	go func() {
		defer close(done)
		up.once(context.Background())
	}()
	for {
		if info := up.check(context.Background()); !info.Available || info.Latest != "v1.4.0" {
			t.Errorf("the card heard %+v, want v1.4.0 available", info)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

// The scheduled task runs in a session of its own, where Explorer does not
// hear that the program changed, so the window tells it.
func TestTheWindowTellsTheShellAboutAVersionTheTaskPutInPlace(t *testing.T) {
	srv := fakeGitHub(t, "v1.4.0", nil, "")
	up, installed := testUpdater(t, srv)
	prevEvery, prevVersion, prevIcon := followEvery, buildinfo.Version, update.IconChanged
	t.Cleanup(func() { followEvery, buildinfo.Version, update.IconChanged = prevEvery, prevVersion, prevIcon })
	followEvery, buildinfo.Version = time.Millisecond, "v1.3.0"
	var told []string
	update.IconChanged = func(path string) { told = append(told, path) }
	*installed = "1.4.0"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	up.follow(ctx)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if len(told) != 1 || told[0] != exe {
		t.Errorf("the shell was told about %q, want the program %q", told, exe)
	}
}

func TestUpdateNowRestartsIntoTheNewVersion(t *testing.T) {
	files := map[string][]byte{"knightloader-test.zip": zippedProgram("new program")}
	srv := fakeGitHub(t, "v1.4.0", files, sumsOf(files))
	up, _ := testUpdater(t, srv)
	restarted := make(chan string, 1)
	up.restart = func() bool {
		restarted <- up.readyVersion()
		return true
	}

	if err := up.install(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	select {
	case v := <-restarted:
		if v != "1.4.0" {
			t.Errorf("restarted with %q waiting, want 1.4.0", v)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no restart after the install ended at %+v", up.currentProgress())
	}
}

func TestUpdateNowDoesNotRestartWhenNothingWasPutInPlace(t *testing.T) {
	srv := fakeGitHub(t, "v1.3.0", nil, "")
	up, _ := testUpdater(t, srv)
	up.restart = func() bool {
		t.Error("restarted without a new version")
		return true
	}

	if err := up.install(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if got := settled(t, up); got.State != update.Failed {
		t.Fatalf("install ended at %+v, want a failure", got)
	}
}

// quickTaskWatch speeds up followTask and returns where the record goes, a
// start time by the clock of the disk that holds it, which may be a file
// server's, and a context that ends a test that would otherwise wait forever.
func quickTaskWatch(t *testing.T) (string, time.Time, context.Context) {
	t.Helper()
	prevPoll, prevGrace := taskPoll, taskGrace
	t.Cleanup(func() { taskPoll, taskGrace = prevPoll, prevGrace })
	taskPoll, taskGrace = 5*time.Millisecond, 100*time.Millisecond

	dir := t.TempDir()
	mark := filepath.Join(dir, "started")
	if err := os.WriteFile(mark, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(mark)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return filepath.Join(dir, progressFile), info.ModTime(), ctx
}

func TestFollowingTheTaskPassesOnItsRecordUntilTheNewVersionIsInPlace(t *testing.T) {
	record, started, ctx := quickTaskWatch(t)
	go func() {
		time.Sleep(20 * time.Millisecond)
		writeProgress(record, update.Progress{State: update.Downloading, Version: "1.4.0", Done: 1, Total: 2})
		time.Sleep(50 * time.Millisecond)
		writeProgress(record, update.Progress{State: update.Ready, Version: "1.4.0"})
	}()

	var seen []update.Progress
	err := followTask(ctx, record, started, func(p update.Progress) { seen = append(seen, p) }, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || seen[0].State != update.Downloading || seen[0].Done != 1 {
		t.Errorf("passed on %+v, want the download first", seen)
	}
}

func TestFollowingTheTaskPassesOnWhyItFailed(t *testing.T) {
	record, started, ctx := quickTaskWatch(t)
	writeProgress(record, update.Progress{State: update.Failed, Error: "not updating to v1.4.0: checksum mismatch"})

	err := followTask(ctx, record, started, func(update.Progress) {}, func() bool { return true })
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("followTask = %v, want the task's reason", err)
	}
}

func TestFollowingTheTaskKeepsTheCodeOfWhyItFailed(t *testing.T) {
	record, started, ctx := quickTaskWatch(t)
	writeProgress(record, update.Progress{State: update.Failed, Error: errNothingNewer.Error(), Code: "nothingNewer"})

	err := followTask(ctx, record, started, func(update.Progress) {}, func() bool { return true })
	if update.Code(err) != "nothingNewer" || err.Error() != errNothingNewer.Error() {
		t.Fatalf("followTask = %v (%q), want the task's reason with its code", err, update.Code(err))
	}
}

func TestFollowingTheTaskEndsWhenTheTaskEndsWithoutARecord(t *testing.T) {
	record, _, ctx := quickTaskWatch(t)
	// What an earlier run left says nothing about this one.
	writeProgress(record, update.Progress{State: update.Ready, Version: "1.3.0"})
	earlier := time.Now().Add(-time.Hour)
	os.Chtimes(record, earlier, earlier)
	polls := 0
	running := func() bool {
		polls++
		return polls < 5
	}

	err := followTask(ctx, record, time.Now(), func(update.Progress) {}, running)
	if !errors.Is(err, errTaskEnded) {
		t.Fatalf("followTask = %v, want errTaskEnded", err)
	}
}

func TestFollowingTheTaskEndsWhenTheTaskEndsHalfway(t *testing.T) {
	record, started, ctx := quickTaskWatch(t)
	writeProgress(record, update.Progress{State: update.Downloading, Version: "1.4.0", Done: 1, Total: 2})
	polls := 0
	running := func() bool {
		polls++
		return polls < 5
	}

	err := followTask(ctx, record, started, func(update.Progress) {}, running)
	if !errors.Is(err, errTaskEnded) {
		t.Fatalf("followTask = %v, want errTaskEnded", err)
	}
}

func TestATaskThatNeverStartsIsGivenUpOn(t *testing.T) {
	record, _, ctx := quickTaskWatch(t)
	start := time.Now()

	err := followTask(ctx, record, start, func(update.Progress) {}, func() bool { return false })
	if !errors.Is(err, errTaskEnded) {
		t.Fatalf("followTask = %v, want errTaskEnded", err)
	}
	if took := time.Since(start); took < taskGrace {
		t.Errorf("gave up after %v, before the task had %v to start", took, taskGrace)
	}
}

// The scheduled task runs as the system and reads only the switch file, where
// Update now leaves its request. A request counts once, and only while fresh.
func TestTheTaskHonoursAnUpdateRequestOnce(t *testing.T) {
	now := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	tests := []struct {
		name      string
		requested time.Duration
		recorded  time.Duration
		want      bool
	}{
		{name: "fresh and not yet handled", requested: -time.Second, want: true},
		{name: "already handled", requested: -time.Minute, recorded: -30 * time.Second},
		{name: "handled before by an earlier run", requested: -time.Second, recorded: -time.Hour, want: true},
		{name: "too old to have come from a click", requested: -time.Hour},
		{name: "from the future", requested: time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			switchFile := filepath.Join(dir, machineSettingsFile)
			record := filepath.Join(dir, progressFile)
			if err := settings.RequestUpdate(switchFile, now.Add(tt.requested)); err != nil {
				t.Fatal(err)
			}
			if tt.recorded != 0 {
				writeProgress(record, update.Progress{State: update.Ready})
				os.Chtimes(record, now.Add(tt.recorded), now.Add(tt.recorded))
			}
			if got := requested(switchFile, record, now); got != tt.want {
				t.Errorf("requested = %v, want %v", got, tt.want)
			}
		})
	}
	if requested(filepath.Join(t.TempDir(), machineSettingsFile), "", now) {
		t.Error("a switch file without a request asks for an update")
	}
}

// Only the scheduled task may remove the program an update replaced in
// Program Files, so the new version asks it to once the old one is gone.
func TestTheInstalledCopyHasTheTaskRemoveTheProgramItReplaced(t *testing.T) {
	srv := fakeGitHub(t, "v1.3.0", nil, "")
	// A replaced program that still ran when the next update came stepped
	// aside under a name of its own.
	for _, old := range []string{".old", ".old-QX3TZ7"} {
		t.Run(old, func(t *testing.T) {
			up, _ := testUpdater(t, srv)
			os.WriteFile(up.u.Path+old, []byte("replaced program"), 0o755)
			started := 0
			startUpdateTask = func() error {
				started++
				return nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			up.follow(ctx)
			if started != 1 {
				t.Errorf("started the task %d times, want once", started)
			}
		})
	}
}

func TestTheInstalledCopyLeavesTheTaskAloneWithNothingLeftOver(t *testing.T) {
	srv := fakeGitHub(t, "v1.3.0", nil, "")
	up, _ := testUpdater(t, srv)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	up.follow(ctx)
}
