package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/junkerderprovinz/pommelporter"

	"github.com/junkerderprovinz/knightloader/internal/checksum"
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
	var ids []string
	for _, c := range components(t.TempDir()) {
		if c.Target == "" || c.Fetch == nil || c.Name["en"] == "" {
			t.Errorf("%s is missing its target, its fetch or its name", c.ID)
		}
		ids = append(ids, c.ID)
	}
	if fmt.Sprint(ids) != "[yt-dlp ffmpeg deno java jdownloader]" {
		t.Fatalf("components %v", ids)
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
