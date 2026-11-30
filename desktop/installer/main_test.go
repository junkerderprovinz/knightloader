package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/junkerderprovinz/pommelporter"

	"github.com/junkerderprovinz/knightloader/internal/checksum"
	"github.com/junkerderprovinz/knightloader/internal/desktopdata"
	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

func TestTheCauseOfAFailedFetchReachesTheWindow(t *testing.T) {
	refused := fmt.Errorf("ghrelease: github answered %w", &httpx.StatusError{Status: "404 Not Found"})
	tampered := fmt.Errorf("downloading: %w", &checksum.MismatchError{Msg: "the archive does not match"})
	other := errors.New("the archive holds no bin/ffmpeg")

	if err := marked(refused); !errors.As(err, new(*pommelporter.ServerError)) || err.Error() != refused.Error() {
		t.Errorf("a refusal came out as %T %q", err, err)
	}
	if err := marked(tampered); !errors.As(err, new(*pommelporter.ChecksumError)) || err.Error() != tampered.Error() {
		t.Errorf("a checksum mismatch came out as %T %q", err, err)
	}
	if err := marked(other); err != other {
		t.Errorf("another error came out as %T %q", err, err)
	}
	if marked(nil) != nil {
		t.Error("a fetch that worked came out as an error")
	}
}

func TestTheInstallerFetchesEveryComponent(t *testing.T) {
	dir := t.TempDir()
	var want, got []string
	for _, c := range desktopdata.Components(dir) {
		want = append(want, c.ID+" "+c.Target)
	}
	for _, c := range components(dir) {
		if c.Fetch == nil || c.Name["en"] == "" {
			t.Errorf("%s is missing its fetch or its name", c.ID)
		}
		got = append(got, c.ID+" "+c.Target)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the installer fetches %v, want what the app looks for: %v", got, want)
	}
}

func TestAnInstallLetsSignedInUsersStartTheUpdateTask(t *testing.T) {
	prev := allowSignedIn
	t.Cleanup(func() { allowSignedIn = prev })
	var opened []string
	allowSignedIn = func(task string) (bool, error) {
		opened = append(opened, task)
		return true, nil
	}

	openUpdateTask([]string{`C:\Users\jane\Downloads\knightloader-setup.exe`, "/S"})
	if fmt.Sprint(opened) != "[KnightLoader Update]" {
		t.Errorf("an install opened %v, want the update task", opened)
	}
	opened = nil
	openUpdateTask([]string{`C:\Program Files\KnightLoader\uninstall.exe`, "--uninstall"})
	if len(opened) > 0 {
		t.Errorf("an uninstall opened %v", opened)
	}
}
