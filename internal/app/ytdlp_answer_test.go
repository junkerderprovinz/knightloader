package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/mediatools"
)

// moodyYtdlp puts a yt-dlp at path that does what the returned function last
// said, without its own file changing: "ok" answers --version, "wait" holds the
// answer back and "broken" fails. Every --version leaves path+".asked" behind and
// any other run path+".ran".
func moodyYtdlp(t *testing.T, path string) (set func(mood string)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stub is a shell script")
	}
	mood := filepath.Join(t.TempDir(), "mood")
	set = func(m string) {
		t.Helper()
		if err := os.WriteFile(mood+".new", []byte(m+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(mood+".new", mood); err != nil {
			t.Fatal(err)
		}
	}
	set("ok")
	script := `#!/bin/sh
if [ "$1" != --version ]; then : > '` + path + `.ran'; exit 1; fi
: > '` + path + `.asked'
while read -r mood < '` + mood + `'; do
	case $mood in
	ok) echo 2026.01.01; exit 0 ;;
	broken) exit 1 ;;
	esac
	/bin/sleep 0.05
done
exit 1
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return set
}

func startOn(t *testing.T, dir string) *App {
	t.Helper()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The one-file macOS build takes seconds to answer --version, and a start must
// not wait for it once the same file has answered.
func TestAStartDoesNotWaitForAYtdlpThatAnsweredBefore(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "yt-dlp")
	set := moodyYtdlp(t, bin)
	t.Setenv("KL_YTDLP", bin)
	dir := t.TempDir()

	first := startOn(t, dir)
	if !registeredIDs(first)["ytdlp"] {
		t.Fatal("setup: the first start did not take a yt-dlp that answers")
	}
	first.Close()

	set("wait")
	second := startOn(t, dir)
	if !registeredIDs(second)["ytdlp"] {
		t.Fatal("the second start waited for a yt-dlp that answered the first one")
	}

	set("broken")
	waitUntil(t, "a yt-dlp that no longer starts was kept", func() bool {
		return !registeredIDs(second)["ytdlp"]
	})
}

func TestAStartSwitchesToAnotherYtdlpWhenTheFetchedOneNoLongerStarts(t *testing.T) {
	dir, set, other := fetchedYtdlp(t)
	startOn(t, dir).Close()
	set("broken")
	waitForSwitch(t, startOn(t, dir), other)
}

// fetchedYtdlp is a data folder with a fetched copy and another yt-dlp to fall
// back to.
func fetchedYtdlp(t *testing.T) (dir string, set func(mood string), other string) {
	t.Helper()
	dir = t.TempDir()
	set = moodyYtdlp(t, mediatools.BinaryPath(dir))
	record := filepath.Join(mediatools.ToolsDir(dir), "ytdlp.json")
	if err := os.WriteFile(record, []byte(`{"tag":"2026.01.01","version":"2026.01.01"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	other = filepath.Join(t.TempDir(), "yt-dlp")
	moodyYtdlp(t, other)
	t.Setenv("KL_YTDLP", other)
	return dir, set, other
}

func waitForSwitch(t *testing.T, a *App, to string) {
	t.Helper()
	waitUntil(t, "yt-dlp never switched to the other copy", func() bool {
		a.rewireMu.Lock() // A rewire under way still shows the old registration.
		defer a.rewireMu.Unlock()
		id, ok := mediatools.Identify(to)
		return ok && a.ytdlpRuns.Uses(id) && registeredIDs(a)["ytdlp"]
	})
}

func TestAYtdlpOutOfUseIsNotRunOnItsEarlierAnswer(t *testing.T) {
	old := filepath.Join(t.TempDir(), "yt-dlp")
	moodyYtdlp(t, old)
	t.Setenv("KL_YTDLP", old)
	dir := t.TempDir()
	startOn(t, dir).Close()
	trusted := mediatools.LastAnswer(dir)
	if trusted == (mediatools.Binary{}) {
		t.Fatal("setup: the first start kept no answer")
	}
	if err := os.Remove(old + ".asked"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("KL_YTDLP", filepath.Join(t.TempDir(), "missing"))
	a := startOn(t, dir)
	a.recheckYtdlp(trusted)
	if _, err := os.Stat(old + ".asked"); err == nil {
		t.Error("a yt-dlp nothing points at any more was run")
	}
}

func TestABrokenYtdlpIsLeftEvenWhenItsAnswerCannotBeDeleted(t *testing.T) {
	dir, set, other := fetchedYtdlp(t)
	startOn(t, dir).Close()
	tools := mediatools.ToolsDir(dir)
	if err := os.Chmod(tools, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(tools, 0o755) })
	set("broken")
	waitForSwitch(t, startOn(t, dir), other)
}

func TestARewireNoticesAFetchedYtdlpThatBrokeSinceTheStart(t *testing.T) {
	dir, set, other := fetchedYtdlp(t)
	startOn(t, dir).Close()
	a := startOn(t, dir)
	a.recheckYtdlp(mediatools.LastAnswer(dir))
	set("broken")
	a.rewireBackends()
	if id, _ := mediatools.Identify(other); !a.ytdlpRuns.Uses(id) {
		t.Error("the rewire kept a fetched copy that no longer starts")
	}
}

func TestAYtdlpMissingAtTheStartIsRunOnceItIsBack(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "yt-dlp")
	set := moodyYtdlp(t, bin)
	t.Setenv("KL_YTDLP", bin)
	dir := t.TempDir()
	startOn(t, dir).Close()

	if err := os.Rename(bin, bin+".away"); err != nil {
		t.Fatal(err)
	}
	a := startOn(t, dir)
	set("broken")
	if err := os.Rename(bin+".away", bin); err != nil {
		t.Fatal(err)
	}
	a.rewireBackends()
	if registeredIDs(a)["ytdlp"] {
		t.Error("a yt-dlp that does not start was taken on the answer it gave before it went missing")
	}
}

func TestALateRecheckLeavesTheYtdlpThatReplacedItAlone(t *testing.T) {
	old, next := filepath.Join(t.TempDir(), "yt-dlp"), filepath.Join(t.TempDir(), "yt-dlp")
	setOld := moodyYtdlp(t, old)
	moodyYtdlp(t, next)
	t.Setenv("KL_YTDLP", old)
	dir := t.TempDir()
	a := startOn(t, dir)
	asked := func(bin string) bool { _, err := os.Stat(bin + ".asked"); return err == nil }
	forget := func(bin string) {
		if err := os.Remove(bin + ".asked"); err != nil {
			t.Fatal(err)
		}
	}

	setOld("wait")
	forget(old)
	done := make(chan struct{})
	go func() { a.recheckYtdlp(mediatools.LastAnswer(dir)); close(done) }()
	waitUntil(t, "the recheck never ran yt-dlp", func() bool { return asked(old) })

	t.Setenv("KL_YTDLP", next)
	a.rewireBackends()
	forget(next)
	setOld("broken")
	<-done
	if asked(next) {
		t.Error("the failure of a yt-dlp out of use took back the answer of the one in use")
	}
}
